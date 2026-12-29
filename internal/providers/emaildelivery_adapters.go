package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// ResendAdapterVersion/LocalAdapterVersion are declared in types.go.

// customerEmailTransport is the Core-side transport to the
// Notification Worker customer-send operation (implemented by
// NotificationClient). The Resend credential itself never leaves
// the worker.
type customerEmailTransport interface {
	SendCustomerEmail(ctx context.Context, req EmailDeliveryRequest) (EmailDeliveryResponse, error)
	RetrieveCustomerEmail(ctx context.Context, tenantID, providerMessageID string) (EmailDeliveryResponse, error)
}

// ResendEmailAdapter executes sends through the Notification Worker.
// It declares Resend's actual guarantees, including the 24-hour
// idempotency retention window: after it expires the provider may
// treat a reused key as a new send, so CHASE must not retry then
// (enforced by the capability before dispatch).
type ResendEmailAdapter struct {
	Client customerEmailTransport
}

func NewResendEmailAdapter(client customerEmailTransport) *ResendEmailAdapter {
	return &ResendEmailAdapter{Client: client}
}

func (a *ResendEmailAdapter) Guarantees() AdapterGuarantees {
	return AdapterGuarantees{
		Provider:              "resend",
		Version:               ResendAdapterVersion,
		IdempotencyRetention:  24 * time.Hour,
		ReconcileByProviderID: true,
		ReconcileByMessageID:  false,
		SupportsCustomHeaders: true,
		// Resend generates its own Message-ID; a caller-supplied
		// header is best-effort only and never guaranteed.
		SupportsMessageIDInput: false,
		ClassificationDoc:      "resend: 400/401/403/404/422/429 known rejections -> not_applied; 409 (concurrent or key-reuse) and 5xx/unclassified -> unknown",
	}
}

func (a *ResendEmailAdapter) Send(ctx any, _ sdk.Connection, req EmailDeliveryRequest, _ string) (EmailDeliveryResponse, error) {
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	if a.Client == nil {
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "worker_transport_unavailable"}, fmt.Errorf("resend adapter: notification client unavailable")
	}
	resp, err := a.Client.SendCustomerEmail(cctx, req)
	if resp.Provider == "" {
		resp.Provider = "resend"
	}
	if err != nil {
		if resp.Outcome == "" {
			resp.Outcome = EmailUnknown
		}
		if resp.Diagnostic == "" {
			resp.Diagnostic = "worker_transport_error"
		}
		return resp, err
	}
	return resp, nil
}

func (a *ResendEmailAdapter) Reconcile(ctx any, _ sdk.Connection, ref ReconcileRef) (EmailDeliveryResponse, error) {
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	if a.Client == nil || strings.TrimSpace(ref.ProviderMessageID) == "" {
		// Without a provider ID Resend offers no authoritative
		// lookup by idempotency key or Message-ID: inconclusive.
		return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: "resend", Diagnostic: "reconcile_unsupported_without_provider_id"}, ErrReconcileInconclusive
	}
	resp, err := a.Client.RetrieveCustomerEmail(cctx, ref.TenantID, ref.ProviderMessageID)
	if resp.Provider == "" {
		resp.Provider = "resend"
	}
	return resp, err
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
