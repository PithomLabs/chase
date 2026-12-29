package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// CorpusFixtureScope is the dedicated authorization scope for demo
// corpus fixture generation. The fixture sender is never an
// EmailDelivery adapter and never reachable from the customer-send
// workflow or approval path.
const CorpusFixtureScope = "chase.corpus.fixture"

// CorpusFixtureSender generates synthetic correspondence for the
// demo corpus using Owner-controlled Gmail accounts. It is a
// fixture-generation transport retained in Core (same OAuth custody
// as legacy reconciliation), explicitly identified by scope and
// audited by its corpus outcome recorders. It must never send
// customer-facing email.
type CorpusFixtureSender struct {
	Scope string
	// AccessToken returns a short-lived OAuth token for the sender
	// role account. Never stored or logged.
	AccessToken func(ctx context.Context, tenantID string) (string, error)
	Transport   *GmailTransport
	// UnknownRecorder/NotAppliedRecorder/AppliedRecorder persist the
	// corpus delivery-row outcome for each attempt.
	UnknownRecorder    func(ctx context.Context, req GmailSendRequest, detail, effectID string) error
	NotAppliedRecorder func(ctx context.Context, req GmailSendRequest, detail, effectID string) error
	AppliedRecorder    func(ctx context.Context, req GmailSendRequest, resp GmailSendResponse) error
}

func (s *CorpusFixtureSender) requireScope() error {
	if s == nil || s.Scope != CorpusFixtureScope {
		return fmt.Errorf("corpus fixture sender: dedicated scope %q required", CorpusFixtureScope)
	}
	return nil
}

func (s *CorpusFixtureSender) recordUnknown(ctx context.Context, req GmailSendRequest, detail, effectID string) error {
	if s.UnknownRecorder != nil {
		return s.UnknownRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func (s *CorpusFixtureSender) recordNotApplied(ctx context.Context, req GmailSendRequest, detail, effectID string) error {
	if s.NotAppliedRecorder != nil {
		return s.NotAppliedRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func (s *CorpusFixtureSender) Send(ctx context.Context, req GmailSendRequest, effectID string) (GmailSendResponse, error) {
	if err := s.requireScope(); err != nil {
		return GmailSendResponse{}, err
	}
	cctx := ctx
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
		msgID = fmt.Sprintf("chase-%s@chase.local", effectID)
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
	headers, err := gmailAuthHeaders(cctx, s.AccessToken, req.TenantID)
	if err != nil {
		if recErr := s.recordNotApplied(cctx, req, err.Error(), effectID); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
		}
		return GmailSendResponse{}, err
	}
	headers["Content-Type"] = "application/json"
	var resp sdk.ProviderResponse
	if s.Transport != nil {
		resp, err = s.Transport.do(cctx, http.MethodPost, "/gmail/v1/users/me/messages/send", "", headers, body)
	} else {
		err = fmt.Errorf("corpus fixture sender: transport unavailable")
	}
	if err != nil {
		switch ClassifyProviderError(err) {
		case sdk.OutcomeUnknown:
			if recErr := s.recordUnknown(cctx, req, "Gmail transport error after send attempt", effectID); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
			}
		case sdk.OutcomeNotApplied:
			if recErr := s.recordNotApplied(cctx, req, "Gmail send was rejected before application: "+err.Error(), effectID); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", err, recErr)
			}
		}
		return GmailSendResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		pe := &ProviderHTTPError{Op: "gmail.send", Status: resp.StatusCode, Body: truncateBody(resp.Body)}
		switch ClassifyProviderError(pe) {
		case sdk.OutcomeUnknown:
			if recErr := s.recordUnknown(cctx, req, fmt.Sprintf("Gmail send returned HTTP %d", resp.StatusCode), effectID); recErr != nil {
				return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", pe, recErr)
			}
		case sdk.OutcomeNotApplied:
			if recErr := s.recordNotApplied(cctx, req, fmt.Sprintf("Gmail send was rejected (HTTP %d); not applied", resp.StatusCode), effectID); recErr != nil {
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
		if recErr := s.recordUnknown(cctx, req, "Gmail send response was malformed", effectID); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", orig, recErr)
		}
		return GmailSendResponse{}, orig
	}
	if wire.ID == "" || wire.ThreadID == "" {
		orig := fmt.Errorf("gmail: send response lacked message id or thread id")
		if recErr := s.recordUnknown(cctx, req, "Gmail send response lacked message or thread id", effectID); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", orig, recErr)
		}
		return GmailSendResponse{}, orig
	}
	out := GmailSendResponse{
		ProviderMessageID: wire.ID,
		ThreadID:          wire.ThreadID,
		Status:            "applied",
		EffectID:          effectID,
	}
	if s.AppliedRecorder != nil {
		if recErr := s.AppliedRecorder(cctx, req, out); recErr != nil {
			return GmailSendResponse{}, fmt.Errorf("gmail: persist provider attempt: %w", recErr)
		}
	}
	return out, nil
}

func (s *CorpusFixtureSender) Reconcile(ctx context.Context, req GmailSendRequest, effectID string) (GmailSendResponse, sdk.Outcome, error) {
	if err := s.requireScope(); err != nil {
		return GmailSendResponse{}, sdk.OutcomeUnknown, err
	}
	if req.MessageID == "" {
		return GmailSendResponse{}, sdk.OutcomeUnknown,
			fmt.Errorf("corpus fixture: reconcile requires Message-ID evidence")
	}
	cctx := ctx
	headers, err := gmailAuthHeaders(cctx, s.AccessToken, req.TenantID)
	if err != nil {
		return GmailSendResponse{}, sdk.OutcomeUnknown, err
	}
	var resp sdk.ProviderResponse
	if s.Transport != nil {
		resp, err = s.Transport.do(cctx, http.MethodGet, "/gmail/v1/users/me/messages",
			"q="+url.QueryEscape("rfc822msgid:"+req.MessageID), headers, nil)
	} else {
		err = fmt.Errorf("corpus fixture sender: transport unavailable")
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
			EffectID:          effectID,
			Reconciled:        true,
		}
		if s.AppliedRecorder != nil {
			if recErr := s.AppliedRecorder(cctx, req, out); recErr != nil {
				return GmailSendResponse{}, sdk.OutcomeUnknown, fmt.Errorf("gmail: persist reconciled attempt: %w", recErr)
			}
		}
		return out, sdk.OutcomeApplied, nil
	}
	// Zero results may be eventual consistency; never assume NotApplied.
	return GmailSendResponse{}, sdk.OutcomeUnknown, nil
}
