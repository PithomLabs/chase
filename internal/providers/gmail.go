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
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// GmailTransport is the bounded Core-owned Gmail HTTP transport used
// by the legacy Gmail reconciliation interface and the corpus
// fixture sender. It never logs or stores the access token and
// never follows redirects.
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

// LegacyGmailReconciler resolves pre-existing Gmail send effects
// (historical sends made before EmailDelivery) by searching the
// sender mailbox for the RFC Message-ID. It is read-only: it cannot
// send. It is NOT an EmailDelivery adapter. Zero search results are
// inconclusive (eventual consistency), never proof of non-send.
type LegacyGmailReconciler struct {
	// AccessToken returns a short-lived Core-owned Gmail OAuth token.
	AccessToken func(ctx context.Context, tenantID string) (string, error)
	Transport   *GmailTransport
}

func (r *LegacyGmailReconciler) SearchByMessageID(ctx context.Context, tenantID, messageID string) (providerRef, threadID string, found bool, err error) {
	if r == nil || r.Transport == nil {
		return "", "", false, fmt.Errorf("legacy gmail reconciler: transport unavailable")
	}
	if strings.TrimSpace(messageID) == "" {
		return "", "", false, fmt.Errorf("legacy gmail reconciler: message-id required")
	}
	headers, err := gmailAuthHeaders(ctx, r.AccessToken, tenantID)
	if err != nil {
		return "", "", false, err
	}
	return gmailSearchByMessageID(ctx, r.Transport, headers, messageID)
}

// gmailSearchByMessageID runs the documented rfc822msgid: search and
// returns the single matching message's Gmail IDs when present.
func gmailSearchByMessageID(ctx context.Context, transport *GmailTransport, headers map[string]string, messageID string) (providerRef, threadID string, found bool, err error) {
	bare := strings.Trim(strings.TrimSpace(messageID), "<>")
	if bare == "" {
		return "", "", false, fmt.Errorf("legacy gmail reconciler: message-id required")
	}
	hits, err := gmailListMessages(ctx, transport, headers, "rfc822msgid:<"+bare+">")
	if err != nil {
		return "", "", false, err
	}
	if len(hits) == 1 && hits[0].ID != "" && hits[0].ThreadID != "" {
		return hits[0].ID, hits[0].ThreadID, true, nil
	}
	if len(hits) > 1 {
		return "", "", false, fmt.Errorf("legacy gmail reconciler: ambiguous message-id search (%d hits)", len(hits))
	}
	return "", "", false, nil
}

type gmailMessageRef struct {
	ID       string `json:"id"`
	ThreadID string `json:"threadId"`
}

// gmailListMessages paginates a Gmail list query to completion.
// Uniqueness judgments are only sound over the full result set,
// so hitting the page cap without exhausting nextPageToken is an
// inconclusive error, never a partial result.
func gmailListMessages(ctx context.Context, transport *GmailTransport, headers map[string]string, query string) ([]gmailMessageRef, error) {
	const maxPages = 20
	var out []gmailMessageRef
	pageToken := ""
	for page := 0; page < maxPages; page++ {
		q := "q=" + url.QueryEscape(query) + "&maxResults=100"
		if pageToken != "" {
			q += "&pageToken=" + url.QueryEscape(pageToken)
		}
		resp, err := transport.do(ctx, http.MethodGet, "/gmail/v1/users/me/messages", q, headers, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, &ProviderHTTPError{Op: "gmail.reconcile", Status: resp.StatusCode, Body: truncateBody(resp.Body)}
		}
		var parsed struct {
			Messages      []gmailMessageRef `json:"messages"`
			NextPageToken string            `json:"nextPageToken"`
		}
		if err := json.Unmarshal(resp.Body, &parsed); err != nil {
			return nil, err
		}
		out = append(out, parsed.Messages...)
		pageToken = parsed.NextPageToken
		if pageToken == "" {
			return out, nil
		}
	}
	return nil, fmt.Errorf("legacy gmail reconciler: message search exceeded %d pages without exhausting results (inconclusive)", maxPages)
}

// SearchSentByRecipientSubject is the fallback legacy evidence
// search for sends whose Message-ID Gmail rewrote (Gmail assigns
// its own Message-ID on send, so rfc822msgid searches for the
// caller-supplied ID miss forever). It paginates the Sent search
// to completion and verifies each candidate's recipient, subject,
// and normalized plain-text body against the recorded send. Only
// exactly one verified match counts as found; zero matches are
// inconclusive and multiple verified matches are ambiguous —
// callers must leave the outcome UNKNOWN in both cases.
func (r *LegacyGmailReconciler) SearchSentByRecipientSubject(ctx context.Context, tenantID, recipient, subject, body string) (providerRef, threadID string, found bool, diag string, err error) {
	if r == nil || r.Transport == nil {
		return "", "", false, "", fmt.Errorf("legacy gmail reconciler: transport unavailable")
	}
	recipient = strings.TrimSpace(recipient)
	subject = strings.TrimSpace(subject)
	if recipient == "" || subject == "" || strings.TrimSpace(body) == "" {
		return "", "", false, "", fmt.Errorf("legacy gmail reconciler: recipient, subject, and recorded body are all required for sent-search evidence")
	}
	headers, herr := gmailAuthHeaders(ctx, r.AccessToken, tenantID)
	if herr != nil {
		return "", "", false, "", herr
	}
	// Recipient-only query: embedding the full subject breaks
	// Gmail query parsing (e.g. "Re:" colons). The query only
	// needs a candidate superset — exact subject/body
	// verification on fetched messages does the evidence work.
	candidates, err := gmailListMessages(ctx, r.Transport, headers, "in:sent to:"+recipient)
	if err != nil {
		return "", "", false, "", err
	}
	wantSubject := repairMojibake(subject)
	wantBody := normalizeMailBody(body)
	var verified []gmailMessageRef
	var reasons []string
	for _, c := range candidates {
		msg, ferr := gmailFetchMessage(ctx, r.Transport, headers, c.ID)
		if ferr != nil {
			return "", "", false, "", ferr
		}
		switch {
		case !strings.EqualFold(mailboxAddress(msg.To), recipient):
			reasons = append(reasons, c.ID+":recipient-mismatch")
		case repairMojibake(strings.TrimSpace(msg.Subject)) != wantSubject:
			reasons = append(reasons, c.ID+":subject-mismatch")
		case normalizeMailBody(msg.Body) != wantBody:
			reasons = append(reasons, c.ID+":body-mismatch")
		default:
			verified = append(verified, gmailMessageRef{ID: msg.ID, ThreadID: msg.ThreadID})
		}
	}
	// diag carries counts and reason codes only — never bodies,
	// subjects, or other message content.
	diag = fmt.Sprintf("candidates=%d verified=%d rejected=%s", len(candidates), len(verified), strings.Join(reasons, ","))
	if len(verified) == 1 && verified[0].ID != "" && verified[0].ThreadID != "" {
		return verified[0].ID, verified[0].ThreadID, true, diag, nil
	}
	if len(verified) > 1 {
		return "", "", false, diag, fmt.Errorf("legacy gmail reconciler: ambiguous sent-search evidence (%d body-verified matches)", len(verified))
	}
	return "", "", false, diag, nil
}

func normalizeMailBody(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(repairMojibake(s))
}

// repairMojibake undoes the classic UTF-8-as-Windows-1252 mojibake
// Gmail produces for raw UTF-8 subject headers it decoded as
// Latin-1 bytes (em dash U+2014 comes back as "â€”"). The string
// is re-encoded as cp1252 bytes and decoded as UTF-8; the repair
// is accepted only when every rune maps, the bytes are valid
// UTF-8, and the result differs — otherwise the input is returned
// unchanged (correct UTF-8 and plain ASCII pass through intact).
func repairMojibake(s string) string {
	b, ok := encodeCP1252(s)
	if !ok || !utf8.Valid(b) {
		return s
	}
	if r := string(b); r != s {
		return r
	}
	return s
}

var cp1252Special = map[rune]byte{
	0x20AC: 0x80, 0x201A: 0x82, 0x0192: 0x83, 0x201E: 0x84, 0x2026: 0x85,
	0x2020: 0x86, 0x2021: 0x87, 0x02C6: 0x88, 0x2030: 0x89, 0x0160: 0x8A,
	0x2039: 0x8B, 0x0152: 0x8C, 0x017D: 0x8E, 0x2018: 0x91, 0x2019: 0x92,
	0x201C: 0x93, 0x201D: 0x94, 0x2022: 0x95, 0x2013: 0x96, 0x2014: 0x97,
	0x02DC: 0x98, 0x2122: 0x99, 0x0161: 0x9A, 0x203A: 0x9B, 0x0153: 0x9C,
	0x017E: 0x9E, 0x0178: 0x9F,
}

func encodeCP1252(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x100:
			out = append(out, byte(r))
		case cp1252Special[r] != 0:
			out = append(out, cp1252Special[r])
		default:
			return nil, false
		}
	}
	return out, true
}

// mailboxAddress extracts the addr-spec from a To header value
// ("Name <a@b>" or bare "a@b").
func mailboxAddress(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, "<"); i >= 0 {
		if j := strings.Index(v[i:], ">"); j >= 0 {
			return strings.TrimSpace(v[i+1 : i+j])
		}
	}
	if i := strings.Index(v, ","); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

type gmailFetchedMessage struct {
	ID       string
	ThreadID string
	To       string
	Subject  string
	Body     string
}

func gmailFetchMessage(ctx context.Context, transport *GmailTransport, headers map[string]string, id string) (gmailFetchedMessage, error) {
	resp, err := transport.do(ctx, http.MethodGet, "/gmail/v1/users/me/messages/"+url.PathEscape(id), "format=full", headers, nil)
	if err != nil {
		return gmailFetchedMessage{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gmailFetchedMessage{}, &ProviderHTTPError{Op: "gmail.reconcile", Status: resp.StatusCode, Body: truncateBody(resp.Body)}
	}
	var doc struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
		Payload  struct {
			Headers []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
			Body struct {
				Data string `json:"data"`
			} `json:"body"`
			Parts []gmailPart `json:"parts"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(resp.Body, &doc); err != nil {
		return gmailFetchedMessage{}, err
	}
	out := gmailFetchedMessage{ID: doc.ID, ThreadID: doc.ThreadID}
	for _, h := range doc.Payload.Headers {
		switch {
		case strings.EqualFold(h.Name, "To"):
			out.To = h.Value
		case strings.EqualFold(h.Name, "Subject"):
			out.Subject = h.Value
		}
	}
	out.Body = decodeGmailPart(doc.Payload.Body.Data)
	if out.Body == "" {
		for _, p := range doc.Payload.Parts {
			if b := firstTextPlain(p); b != "" {
				out.Body = b
				break
			}
		}
	}
	return out, nil
}

type gmailPart struct {
	MimeType string `json:"mimeType"`
	Body     struct {
		Data string `json:"data"`
	} `json:"body"`
	Parts []gmailPart `json:"parts"`
}

func firstTextPlain(p gmailPart) string {
	if strings.EqualFold(p.MimeType, "text/plain") {
		if b := decodeGmailPart(p.Body.Data); b != "" {
			return b
		}
	}
	for _, sub := range p.Parts {
		if b := firstTextPlain(sub); b != "" {
			return b
		}
	}
	return ""
}

func decodeGmailPart(data string) string {
	data = strings.TrimSpace(data)
	if data == "" {
		return ""
	}
	if raw, err := base64.RawURLEncoding.DecodeString(data); err == nil {
		return string(raw)
	}
	if raw, err := base64.URLEncoding.DecodeString(data); err == nil {
		return string(raw)
	}
	return ""
}

func gmailAuthHeaders(ctx context.Context, accessToken func(context.Context, string) (string, error), tenantID string) (map[string]string, error) {
	headers := map[string]string{}
	if accessToken == nil {
		return headers, nil
	}
	token, err := accessToken(ctx, tenantID)
	if err != nil {
		return nil, &ProviderAuthError{Op: "gmail", Detail: err.Error()}
	}
	if strings.TrimSpace(token) == "" {
		return nil, &ProviderAuthError{Op: "gmail", Detail: "access token was empty"}
	}
	headers["Authorization"] = "Bearer " + token
	return headers, nil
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
	ID       string `json:"id"`
	ThreadID string `json:"threadId"`
	From     string `json:"from"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Snippet  string `json:"snippet"`
	Body     string `json:"body"`
	// RFC822MessageID is the RFC Message-ID header value (distinct
	// from the Gmail thread ID).
	RFC822MessageID string    `json:"rfc822_message_id,omitempty"`
	ReceivedAt      time.Time `json:"received_at"`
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

// GmailFetchFailure records one message whose individual fetch
// failed during a listing sync. The message stays retry-eligible:
// callers record it and retry by ID on the next sync.
type GmailFetchFailure struct {
	ID    string
	Class string
}

func classifyGmailFetchError(err error) string {
	var pe *ProviderHTTPError
	if errors.As(err, &pe) {
		return fmt.Sprintf("http_%d", pe.Status)
	}
	return classifyTransportError(err)
}

// ListRecentDetailed paginates the Gmail message list to completion
// (up to maxTotal) and fetches each message. Individual fetch
// failures are collected (never aborting the batch) and returned
// for caller-side retry recording.
func (g *HTTPGmailReader) ListRecentDetailed(ctx context.Context, query string, maxTotal int) ([]GmailMessage, []GmailFetchFailure, error) {
	if maxTotal <= 0 {
		maxTotal = 100
	}
	if maxTotal > 500 {
		maxTotal = 500
	}
	var out []GmailMessage
	var failed []GmailFetchFailure
	pageToken := ""
	for len(out)+len(failed) < maxTotal {
		q := "maxResults=100"
		if pageToken != "" {
			q += "&pageToken=" + urlQueryEscape(pageToken)
		}
		if query != "" {
			q += "&q=" + urlQueryEscape(query)
		}
		raw, err := g.do(ctx, http.MethodGet, "/gmail/v1/users/me/messages", q)
		if err != nil {
			return out, failed, err
		}
		var list struct {
			Messages []struct {
				ID       string `json:"id"`
				ThreadID string `json:"threadId"`
			} `json:"messages"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return out, failed, err
		}
		for _, m := range list.Messages {
			if len(out)+len(failed) >= maxTotal {
				break
			}
			msg, gerr := g.Get(ctx, m.ID)
			if gerr != nil {
				failed = append(failed, GmailFetchFailure{ID: m.ID, Class: classifyGmailFetchError(gerr)})
				continue
			}
			if msg.ThreadID == "" {
				msg.ThreadID = m.ThreadID
			}
			out = append(out, msg)
		}
		if list.NextPageToken == "" {
			break
		}
		pageToken = list.NextPageToken
	}
	return out, failed, nil
}

func (g *HTTPGmailReader) ListRecent(ctx context.Context, query string, max int) ([]GmailMessage, error) {
	msgs, _, err := g.ListRecentDetailed(ctx, query, max)
	return msgs, err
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
		case "message-id":
			out.RFC822MessageID = strings.TrimSpace(h.Value)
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
