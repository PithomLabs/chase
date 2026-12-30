package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// ResendAdapterVersion/LocalAdapterVersion are declared in types.go.

// customerEmailTransport is the Core-side read-only transport to
// the Notification Worker for legacy reconcile lookups (implemented
// by NotificationClient). No customer-send operation exists in
// v0.1.0 (D8).
type customerEmailTransport interface {
	RetrieveCustomerEmail(ctx context.Context, tenantID, providerMessageID string) (EmailDeliveryResponse, error)
}

// LocalEmailAdapter is the in-process/local-mode adapter. It speaks
// the legacy Gmail wire shape to the framework connection (the
// golden fake Gmail server) so local tests keep their observable
// behavior. It is a development fake, never a live provider path.
type LocalEmailAdapter struct{}

func NewLocalEmailAdapter() *LocalEmailAdapter { return &LocalEmailAdapter{} }

func (a *LocalEmailAdapter) Guarantees() AdapterGuarantees {
	return AdapterGuarantees{
		Provider:               "local",
		Version:                LocalAdapterVersion,
		IdempotencyRetention:   0,
		ReconcileByProviderID:  false,
		ReconcileByMessageID:   true,
		SupportsCustomHeaders:  true,
		SupportsMessageIDInput: true,
		ClassificationDoc:      "local fake mirrors legacy gmail status mapping (400/401/403/404/429 -> not_applied, else unknown)",
	}
}

func (a *LocalEmailAdapter) Send(ctx any, conn sdk.Connection, req EmailDeliveryRequest, effectID string) (EmailDeliveryResponse, error) {
	if conn == nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "connection_required"}, fmt.Errorf("local adapter: connection required")
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(req.To))
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "invalid_recipient"}, err
	}
	msgID := strings.TrimSpace(req.MessageID)
	if msgID == "" {
		msgID = fmt.Sprintf("chase-%s@chase.local", effectID)
	}
	var raw bytes.Buffer
	raw.WriteString("To: " + addr.Address + "\r\n")
	raw.WriteString("Subject: " + sanitizeHeader(req.Subject) + "\r\n")
	raw.WriteString("Message-ID: <" + sanitizeHeader(strings.Trim(msgID, "<>")) + ">\r\n")
	if req.InReplyTo != "" {
		raw.WriteString("In-Reply-To: " + sanitizeHeader(req.InReplyTo) + "\r\n")
	}
	if req.References != "" {
		raw.WriteString("References: " + sanitizeHeader(req.References) + "\r\n")
	}
	raw.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
	raw.WriteString(req.TextBody)
	body, err := json.Marshal(map[string]string{
		"raw": base64.RawURLEncoding.EncodeToString(raw.Bytes()),
	})
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "encode_failed"}, err
	}
	resp, err := conn.Do(cctx, sdk.ProviderRequest{
		Method: "POST", Path: "/gmail/v1/users/me/messages/send",
		Header: map[string]string{"Content-Type": "application/json"},
		Body:   body,
	})
	if err != nil {
		outcome := EmailUnknown
		if ClassifyProviderError(err) == sdk.OutcomeNotApplied {
			outcome = EmailNotApplied
		}
		return EmailDeliveryResponse{Outcome: outcome, Provider: "local", Diagnostic: "transport_error"}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		outcome := EmailUnknown
		if ClassifyProviderError(&ProviderHTTPError{Op: "local.send", Status: resp.StatusCode}) == sdk.OutcomeNotApplied {
			outcome = EmailNotApplied
		}
		return EmailDeliveryResponse{Outcome: outcome, Provider: "local", Diagnostic: fmt.Sprintf("http_%d", resp.StatusCode)}, nil
	}
	var wire struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
	}
	if err := json.Unmarshal(resp.Body, &wire); err != nil || wire.ID == "" || wire.ThreadID == "" {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "malformed_success"}, nil
	}
	return EmailDeliveryResponse{
		Outcome: EmailApplied, Provider: "local",
		ProviderMessageID: wire.ID, ProviderThreadID: wire.ThreadID,
		MessageID: msgID,
	}, nil
}

func (a *LocalEmailAdapter) Reconcile(ctx any, conn sdk.Connection, ref ReconcileRef) (EmailDeliveryResponse, error) {
	if conn == nil || strings.TrimSpace(ref.MessageID) == "" {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "reconcile_requires_message_id"}, ErrReconcileInconclusive
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	resp, err := conn.Do(cctx, sdk.ProviderRequest{
		Method: "GET", Path: "/gmail/v1/users/me/messages",
		Query: map[string]string{"q": "rfc822msgid:" + ref.MessageID},
	})
	if err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "transport_error"}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: fmt.Sprintf("http_%d", resp.StatusCode)}, nil
	}
	var found struct {
		Messages []struct {
			ID       string `json:"id"`
			ThreadID string `json:"threadId"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(resp.Body, &found); err != nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "malformed_reconcile"}, nil
	}
	if len(found.Messages) == 1 && found.Messages[0].ID != "" && found.Messages[0].ThreadID != "" {
		return EmailDeliveryResponse{
			Outcome: EmailApplied, Provider: "local",
			ProviderMessageID: found.Messages[0].ID,
			ProviderThreadID:  found.Messages[0].ThreadID,
			MessageID:         ref.MessageID, Reconciled: true,
		}, nil
	}
	// Zero results may be eventual consistency; never assume absence.
	return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "local", Diagnostic: "reconcile_not_found"}, ErrReconcileInconclusive
}
