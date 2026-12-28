package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// GmailSendCapability implements sdk.Capability for one approved Gmail send.
// In Option A Core injects a short-lived OAuth access token through the
// bounded AccessToken callback; tokens are never stored here or logged.
type GmailSendCapability struct {
	ID string
	// UnknownRecorder durably marks an approved send action UNKNOWN when a
	// provider error leaves application state ambiguous. It receives the
	// framework EffectID and never receives token material.
	UnknownRecorder func(ctx context.Context, req GmailSendRequest, detail, effectID string) error
	// NotAppliedRecorder durably marks a definite not-applied provider
	// rejection (e.g. HTTP 400/401/403/404) without claiming UNKNOWN.
	NotAppliedRecorder func(ctx context.Context, req GmailSendRequest, detail, effectID string) error
	// AppliedAttemptRecorder durably records that the provider reported a
	// complete success so a later framework failure cannot leave the action
	// silently pending without reconciliation evidence.
	AppliedAttemptRecorder func(ctx context.Context, req GmailSendRequest, resp GmailSendResponse) error
	// AccessToken returns a short-lived Core-owned Gmail OAuth access token.
	AccessToken func(ctx context.Context, tenantID string) (string, error)
	// Transport is the bounded Core-owned Option A transport. The framework
	// fx.Conn deliberately rejects caller-supplied Authorization headers, so
	// Option A stays inside this one isolated adapter (pinned origin, no
	// redirects, bounded time/body) rather than modifying Miniapp Studio.
	Transport *GmailTransport
}

// GmailTransport is the bounded Core-owned Gmail HTTP transport used by the
// approved send Effect when Option A is enabled. It never logs or stores the
// access token and never follows redirects.
type GmailTransport struct {
	BaseURL string
	Client  *http.Client
}

func NewGmailTransport(baseURL string, client *http.Client) *GmailTransport {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return &GmailTransport{BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), Client: client}
}

func (t *GmailTransport) do(ctx context.Context, method, path, query string, headers map[string]string, body []byte) (sdk.ProviderResponse, error) {
	if t == nil || t.BaseURL == "" {
		return sdk.ProviderResponse{}, fmt.Errorf("gmail transport unavailable")
	}
	base, err := url.Parse(t.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return sdk.ProviderResponse{}, fmt.Errorf("gmail transport origin invalid")
	}
	host := strings.ToLower(strings.Trim(base.Hostname(), "[]"))
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if base.Scheme == "http" && !loopback {
		return sdk.ProviderResponse{}, fmt.Errorf("gmail transport requires HTTPS outside loopback")
	}
	if !loopback && host != "gmail.googleapis.com" {
		return sdk.ProviderResponse{}, fmt.Errorf("gmail transport origin is not the approved Google Gmail endpoint")
	}
	if strings.Contains(path, "..") || strings.Contains(path, "://") {
		return sdk.ProviderResponse{}, fmt.Errorf("gmail transport path rejected")
	}
	u := *base
	u.Path = strings.TrimRight(base.Path, "/") + path
	if query != "" {
		u.RawQuery = query
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return sdk.ProviderResponse{}, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	pinned := *client
	pinned.CheckRedirect = func(*http.Request, []*http.Request) error {
		return fmt.Errorf("gmail transport redirects rejected")
	}
	resp, err := pinned.Do(req)
	if err != nil {
		return sdk.ProviderResponse{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return sdk.ProviderResponse{}, err
	}
	return sdk.ProviderResponse{StatusCode: resp.StatusCode, Body: raw, Header: map[string]string{}}, nil
}

func NewGmailSendCapability() *GmailSendCapability {
	return &GmailSendCapability{ID: CapabilityGmailSend}
}

func (c *GmailSendCapability) Ref() sdk.CapabilityRef {
	id := c.ID
	if id == "" {
		id = CapabilityGmailSend
	}
	return sdk.CapabilityRef{ID: id}
}

func (c *GmailSendCapability) Call(ctx any, conn sdk.Connection, req GmailSendRequest, id sdk.EffectID) (GmailSendResponse, error) {
	if conn == nil {
		return GmailSendResponse{}, fmt.Errorf("gmail: connection required")
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.Body) == "" {
		return GmailSendResponse{}, fmt.Errorf("gmail: recipient, subject, and body required")
	}
	if err := validateHeaderField("recipient", req.Recipient); err != nil {
		return GmailSendResponse{}, err
	}
	if err := validateHeaderField("subject", req.Subject); err != nil {
		return GmailSendResponse{}, err
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(req.Recipient))
	if err != nil || addr.Address != strings.TrimSpace(req.Recipient) {
		return GmailSendResponse{}, fmt.Errorf("gmail: recipient is not a valid mailbox")
	}
	msgID := req.MessageID
	if msgID == "" {
		msgID = fmt.Sprintf("chase-%s@chase.local", id)
	}
	if err := validateHeaderField("message_id", msgID); err != nil {
		return GmailSendResponse{}, err
	}
	if req.InReplyTo != "" {
		if err := validateHeaderField("in_reply_to", req.InReplyTo); err != nil {
			return GmailSendResponse{}, err
		}
	}
	if req.References != "" {
		if err := validateHeaderField("references", req.References); err != nil {
			return GmailSendResponse{}, err
		}
	}
	var raw bytes.Buffer
	raw.WriteString("To: " + addr.Address + "\r\n")
	raw.WriteString("Subject: " + sanitizeHeader(req.Subject) + "\r\n")
	raw.WriteString("Message-ID: <" + sanitizeHeader(msgID) + ">\r\n")
	if req.InReplyTo != "" {
		raw.WriteString("In-Reply-To: " + sanitizeHeader(req.InReplyTo) + "\r\n")
	}
	if req.References != "" {
		raw.WriteString("References: " + sanitizeHeader(req.References) + "\r\n")
	}
	raw.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	raw.WriteString(req.Body)
	wireBody := map[string]string{
		"raw": base64.RawURLEncoding.EncodeToString(raw.Bytes()),
	}
	if req.ThreadID != "" {
		wireBody["threadId"] = req.ThreadID
	}
	body, err := json.Marshal(wireBody)
	if err != nil {
		return GmailSendResponse{}, err
	}
	headers, err := c.authHeaders(cctx, req.TenantID)
	if err != nil {
		if recErr := c.recordNotApplied(cctx, req, err.Error(), string(id)); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
		}
		return GmailSendResponse{}, err
	}
	headers["Content-Type"] = "application/json"
	var resp sdk.ProviderResponse
	if c.Transport != nil {
		resp, err = c.Transport.do(cctx, http.MethodPost, "/gmail/v1/users/me/messages/send", "", headers, body)
	} else {
		resp, err = conn.Do(cctx, sdk.ProviderRequest{
			Method: "POST", Path: "/gmail/v1/users/me/messages/send",
			Header: headers,
			Body:   body,
		})
	}
	if err != nil {
		switch c.Classify(err) {
		case sdk.OutcomeUnknown:
			if recErr := c.recordUnknown(cctx, req, "Gmail transport error after send attempt", string(id)); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
			}
		case sdk.OutcomeNotApplied:
			if recErr := c.recordNotApplied(cctx, req, "Gmail send was rejected before application: "+err.Error(), string(id)); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
			}
		}
		return GmailSendResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		pe := &ProviderHTTPError{Op: "gmail.send", Status: resp.StatusCode, Body: truncateBody(resp.Body)}
		switch c.Classify(pe) {
		case sdk.OutcomeUnknown:
			if recErr := c.recordUnknown(cctx, req, fmt.Sprintf("Gmail send returned HTTP %d", resp.StatusCode), string(id)); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", pe, recErr)
			}
		case sdk.OutcomeNotApplied:
			if recErr := c.recordNotApplied(cctx, req, fmt.Sprintf("Gmail send was rejected (HTTP %d); not applied", resp.StatusCode), string(id)); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", pe, recErr)
			}
		}
		return GmailSendResponse{}, pe
	}
	var wire struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
	}
	if err := json.Unmarshal(resp.Body, &wire); err != nil {
		orig := fmt.Errorf("gmail: decode send response: %w", err)
		if recErr := c.recordUnknown(cctx, req, "Gmail send response was malformed", string(id)); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", orig, recErr)
		}
		return GmailSendResponse{}, orig
	}
	if wire.ID == "" || wire.ThreadID == "" {
		orig := fmt.Errorf("gmail: send response lacked message id or thread id")
		if recErr := c.recordUnknown(cctx, req, "Gmail send response lacked message or thread id", string(id)); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", orig, recErr)
		}
		return GmailSendResponse{}, orig
	}
	out := GmailSendResponse{
		ProviderMessageID: wire.ID,
		ThreadID:          wire.ThreadID,
		Status:            "applied",
		EffectID:          string(id),
	}
	if c.AppliedAttemptRecorder != nil {
		if recErr := c.AppliedAttemptRecorder(cctx, req, out); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("gmail: persist provider attempt: %w", recErr)
		}
	}
	return out, nil
}

func (c *GmailSendCapability) Reconcile(ctx any, conn sdk.Connection, req GmailSendRequest, id sdk.EffectID) (GmailSendResponse, sdk.Outcome, error) {
	if conn == nil || req.MessageID == "" {
		return GmailSendResponse{}, sdk.OutcomeUnknown,
			fmt.Errorf("gmail: reconcile requires Message-ID evidence")
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	headers, err := c.authHeaders(cctx, req.TenantID)
	if err != nil {
		return GmailSendResponse{}, sdk.OutcomeUnknown, err
	}
	var resp sdk.ProviderResponse
	if c.Transport != nil {
		resp, err = c.Transport.do(cctx, http.MethodGet, "/gmail/v1/users/me/messages",
			"q="+url.QueryEscape("rfc822msgid:"+req.MessageID), headers, nil)
	} else {
		resp, err = conn.Do(cctx, sdk.ProviderRequest{
			Method: "GET", Path: "/gmail/v1/users/me/messages",
			Header: headers,
			Query:  map[string]string{"q": "rfc822msgid:" + req.MessageID},
		})
	}
	if err != nil {
		return GmailSendResponse{}, sdk.OutcomeUnknown, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GmailSendResponse{}, sdk.OutcomeUnknown,
			&ProviderHTTPError{Op: "gmail.reconcile", Status: resp.StatusCode, Body: truncateBody(resp.Body)}
	}
	var found struct {
		Messages []struct {
			ID       string `json:"id"`
			ThreadID string `json:"threadId"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(resp.Body, &found); err != nil {
		return GmailSendResponse{}, sdk.OutcomeUnknown, err
	}
	if len(found.Messages) == 1 {
		if found.Messages[0].ID == "" || found.Messages[0].ThreadID == "" {
			return GmailSendResponse{}, sdk.OutcomeUnknown, fmt.Errorf("gmail: reconcile response missing message or thread id")
		}
		out := GmailSendResponse{
			ProviderMessageID: found.Messages[0].ID,
			ThreadID:          found.Messages[0].ThreadID,
			Status:            "applied",
			EffectID:          string(id),
			Reconciled:        true,
		}
		if c.AppliedAttemptRecorder != nil {
			if recErr := c.AppliedAttemptRecorder(cctx, req, out); recErr != nil {
				return GmailSendResponse{}, sdk.OutcomeUnknown, fmt.Errorf("gmail: persist reconciled attempt: %w", recErr)
			}
		}
		return out, sdk.OutcomeApplied, nil
	}
	// Zero results may be eventual consistency; never assume NotApplied.
	return GmailSendResponse{}, sdk.OutcomeUnknown, nil
}

func (c *GmailSendCapability) Classify(err error) sdk.Outcome {
	return ClassifyProviderError(err)
}

func (c *GmailSendCapability) authHeaders(ctx context.Context, tenantID string) (map[string]string, error) {
	headers := map[string]string{}
	if c.AccessToken == nil {
		return headers, nil
	}
	token, err := c.AccessToken(ctx, tenantID)
	if err != nil {
		return nil, &ProviderAuthError{Op: "gmail", Detail: err.Error()}
	}
	if strings.TrimSpace(token) == "" {
		return nil, &ProviderAuthError{Op: "gmail", Detail: "access token was empty"}
	}
	headers["Authorization"] = "Bearer " + token
	return headers, nil
}

func (c *GmailSendCapability) recordUnknown(ctx context.Context, req GmailSendRequest, detail, effectID string) error {
	if c.UnknownRecorder != nil {
		return c.UnknownRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func (c *GmailSendCapability) recordNotApplied(ctx context.Context, req GmailSendRequest, detail, effectID string) error {
	if c.NotAppliedRecorder != nil {
		return c.NotAppliedRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func validateHeaderField(name, value string) error {
	if value == "" {
		return fmt.Errorf("gmail: %s required", name)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("gmail: %s contains control characters", name)
		}
	}
	return nil
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func truncateBody(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 512 {
		return s[:512]
	}
	return s
}

// --- Gmail reading ---

type GmailMessage struct {
	ID         string    `json:"id"`
	ThreadID   string    `json:"threadId"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Subject    string    `json:"subject"`
	Snippet    string    `json:"snippet"`
	Body       string    `json:"body"`
	ReceivedAt time.Time `json:"received_at"`
}

type GmailReader interface {
	ListRecent(ctx context.Context, query string, max int) ([]GmailMessage, error)
	Get(ctx context.Context, id string) (GmailMessage, error)
}

// HTTPGmailReader reads Gmail with Core-owned OAuth access tokens. It is used
// only inside CHASE Core's provider extension; token material never enters
// Role 2a, workers, logs, or browser code.
type HTTPGmailReader struct {
	BaseURL string
	Client  *http.Client
	Token   func(context.Context) (string, error)
}

func (g *HTTPGmailReader) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: defaultHTTPTimeout()}
}

func (g *HTTPGmailReader) do(ctx context.Context, method, path string, query string) ([]byte, error) {
	if g.Token == nil {
		return nil, fmt.Errorf("gmail reader: no token provider")
	}
	tok, err := g.Token(ctx)
	if err != nil {
		return nil, err
	}
	base := strings.TrimRight(g.BaseURL, "/")
	if base == "" {
		base = "https://gmail.googleapis.com"
	}
	url := base + path
	if query != "" {
		url += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	resp, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &ProviderHTTPError{Op: "gmail.read", Status: resp.StatusCode, Body: truncateBody(raw)}
	}
	return raw, nil
}

func (g *HTTPGmailReader) ListRecent(ctx context.Context, query string, max int) ([]GmailMessage, error) {
	if max <= 0 || max > 100 {
		max = 25
	}
	q := "maxResults=" + fmt.Sprint(max)
	if query != "" {
		q += "&q=" + urlQueryEscape(query)
	}
	raw, err := g.do(ctx, http.MethodGet, "/gmail/v1/users/me/messages", q)
	if err != nil {
		return nil, err
	}
	var list struct {
		Messages []struct {
			ID       string `json:"id"`
			ThreadID string `json:"threadId"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]GmailMessage, 0, len(list.Messages))
	for _, m := range list.Messages {
		msg, err := g.Get(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		if msg.ThreadID == "" {
			msg.ThreadID = m.ThreadID
		}
		out = append(out, msg)
	}
	return out, nil
}

func (g *HTTPGmailReader) Get(ctx context.Context, id string) (GmailMessage, error) {
	raw, err := g.do(ctx, http.MethodGet, "/gmail/v1/users/me/messages/"+urlPathEscape(id), "format=full")
	if err != nil {
		return GmailMessage{}, err
	}
	var doc struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
		Snippet  string `json:"snippet"`
		Payload  struct {
			Headers []struct{ Name, Value string } `json:"headers"`
			Body    struct {
				Data string `json:"data"`
			} `json:"body"`
			Parts []struct {
				MimeType string `json:"mimeType"`
				Body     struct {
					Data string `json:"data"`
				} `json:"body"`
			} `json:"parts"`
		} `json:"payload"`
		InternalDate string `json:"internalDate"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return GmailMessage{}, err
	}
	out := GmailMessage{ID: doc.ID, ThreadID: doc.ThreadID, Snippet: doc.Snippet}
	for _, h := range doc.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			out.From = h.Value
		case "to":
			out.To = h.Value
		case "subject":
			out.Subject = h.Value
		}
	}
	if doc.Payload.Body.Data != "" {
		out.Body = decodeGmailBody(doc.Payload.Body.Data)
	} else {
		for _, p := range doc.Payload.Parts {
			if p.MimeType == "text/plain" && p.Body.Data != "" {
				out.Body = decodeGmailBody(p.Body.Data)
				break
			}
		}
	}
	if doc.InternalDate != "" {
		var ms int64
		_, _ = fmt.Sscan(doc.InternalDate, &ms)
		if ms > 0 {
			out.ReceivedAt = time.UnixMilli(ms).UTC()
		}
	}
	if out.ReceivedAt.IsZero() {
		out.ReceivedAt = time.Now().UTC()
	}
	return out, nil
}

func decodeGmailBody(s string) string {
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	if raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "=")); err == nil {
		return string(raw)
	}
	if raw, err := base64.URLEncoding.DecodeString(s); err == nil {
		return string(raw)
	}
	return s
}

func urlQueryEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), " ", "+"), "\"", "%22")
}

func urlPathEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "/", "%2F"), " ", "%20")
}

// LocalGmailReader is an explicitly local fixture reader for deterministic tests.
type LocalGmailReader struct {
	mu       sync.Mutex
	messages []GmailMessage
}

func NewLocalGmailReader() *LocalGmailReader { return &LocalGmailReader{} }

func (g *LocalGmailReader) Add(m GmailMessage) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.messages = append(g.messages, m)
}

func (g *LocalGmailReader) ListRecent(_ context.Context, query string, max int) ([]GmailMessage, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]GmailMessage, 0, len(g.messages))
	for _, m := range g.messages {
		if query == "" || strings.Contains(strings.ToLower(m.Subject+" "+m.Body+" "+m.Snippet), strings.ToLower(query)) {
			out = append(out, m)
		}
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out, nil
}

func (g *LocalGmailReader) Get(_ context.Context, id string) (GmailMessage, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.messages {
		if m.ID == id {
			return m, nil
		}
	}
	return GmailMessage{}, errors.New("local gmail: message not found")
}
