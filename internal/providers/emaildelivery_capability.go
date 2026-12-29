package providers

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"
)

// EmailDeliveryCapability adapts a vendor EmailAdapter to the Studio
// mutating-effect capability contract. It owns validation, outcome
// recording (durable business state before framework completion),
// idempotency-retention enforcement, and outcome classification.
// Adapters owned by the capability never see credentials beyond
// their own execution boundary.
type EmailDeliveryCapability struct {
	ID      string
	Adapter EmailAdapter
	// UnknownRecorder durably marks the approved send action UNKNOWN
	// with the framework EffectID. Never receives token material.
	UnknownRecorder func(ctx context.Context, req EmailDeliveryRequest, detail, effectID string) error
	// NotAppliedRecorder durably marks a definite not-applied outcome.
	NotAppliedRecorder func(ctx context.Context, req EmailDeliveryRequest, detail, effectID string) error
	// AppliedAttemptRecorder durably records provider-reported success
	// (with provider IDs) before the Flow receipt transaction runs.
	AppliedAttemptRecorder func(ctx context.Context, req EmailDeliveryRequest, resp EmailDeliveryResponse, effectID string) error
	// FirstAttemptAt returns the durable first-attempt time for an
	// action, used to enforce provider idempotency retention.
	// Storage errors must be returned as errors (fail closed),
	// distinct from a genuine no-row "not exists".
	FirstAttemptAt func(ctx context.Context, tenantID, actionID string) (time.Time, bool, error)
	// RecordInitiated durably anchors the first-attempt timestamp
	// BEFORE the first provider dispatch. Required for adapters
	// with finite idempotency retention.
	RecordInitiated func(ctx context.Context, req EmailDeliveryRequest, effectID string) error
	// ProviderIDFor returns the durable provider message ID recorded
	// for an action (applied-attempt evidence), for reconciliation.
	ProviderIDFor func(ctx context.Context, tenantID, actionID string) (string, error)
	Clock         func() time.Time
	// Log, when set, receives safe structured outcome diagnostics
	// (class + identifiers, never bodies or credentials).
	Log func(msg string, args ...any)
}

func NewEmailDeliveryCapability(adapter EmailAdapter) *EmailDeliveryCapability {
	return &EmailDeliveryCapability{ID: CapabilityEmailDelivery, Adapter: adapter}
}

func (c *EmailDeliveryCapability) Ref() sdk.CapabilityRef {
	id := c.ID
	if id == "" {
		id = CapabilityEmailDelivery
	}
	return sdk.CapabilityRef{ID: id}
}

func (c *EmailDeliveryCapability) logf(msg string, args ...any) {
	if c.Log != nil {
		c.Log(msg, args...)
	}
}

func (c *EmailDeliveryCapability) now() time.Time {
	if c.Clock != nil {
		return c.Clock().UTC()
	}
	return time.Now().UTC()
}

func (c *EmailDeliveryCapability) Call(ctx any, conn sdk.Connection, req EmailDeliveryRequest, id sdk.EffectID) (EmailDeliveryResponse, error) {
	if conn == nil {
		return EmailDeliveryResponse{}, fmt.Errorf("emaildelivery: connection required")
	}
	if c.Adapter == nil {
		return EmailDeliveryResponse{}, fmt.Errorf("emaildelivery: adapter not configured")
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	effectID := string(id)
	if err := validateEmailDeliveryRequest(req); err != nil {
		return EmailDeliveryResponse{}, err
	}
	// Retention boundary (fail closed): after the provider's
	// idempotency window the same key may be treated as a
	// brand-new send, so dispatch is refused and the outcome stays
	// UNKNOWN. The first-attempt anchor is written durably BEFORE
	// the first dispatch; lookup/anchor failures never fall
	// through to the provider.
	if ret := c.Adapter.Guarantees().IdempotencyRetention; ret > 0 {
		refuse := func(diagnostic, detail string) (EmailDeliveryResponse, error) {
			if recErr := c.recordUnknown(cctx, req, detail, effectID); recErr != nil {
				return EmailDeliveryResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", ErrEmailOutcomeUnknown, recErr)
			}
			c.logf("emaildelivery.retention_refused", "action_id", req.ActionID, "provider", req.Provider, "diagnostic", diagnostic)
			return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: req.Provider, Diagnostic: diagnostic, EffectID: effectID}, ErrEmailOutcomeUnknown
		}
		if req.ActionID == "" || c.FirstAttemptAt == nil || c.RecordInitiated == nil {
			return refuse("retention_anchor_unavailable", "finite-retention adapter has no usable first-attempt anchor mechanism; not dispatched")
		}
		first, exists, ferr := c.FirstAttemptAt(cctx, req.TenantID, req.ActionID)
		if ferr != nil {
			return refuse("retention_lookup_failed", "first-attempt lookup failed; not dispatched: "+ferr.Error())
		}
		if exists && c.now().Sub(first) >= ret {
			return refuse("idempotency_retention_expired", "provider idempotency retention expired before retry; not resent")
		}
		if !exists {
			if err := c.RecordInitiated(cctx, req, effectID); err != nil {
				return refuse("retention_anchor_failed", "pre-dispatch retention anchor write failed; not dispatched: "+err.Error())
			}
		}
	}
	resp, aerr := c.Adapter.Send(ctx, conn, req, effectID)
	resp.Provider = firstNonEmpty(resp.Provider, req.Provider)
	resp.EffectID = effectID
	switch resp.Outcome {
	case EmailApplied:
		if strings.TrimSpace(resp.ProviderMessageID) == "" {
			detail := "provider reported success without a message id"
			if recErr := c.recordUnknown(cctx, req, detail, effectID); recErr != nil {
				return EmailDeliveryResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", ErrEmailOutcomeUnknown, recErr)
			}
			return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: resp.Provider, Diagnostic: "malformed_success"}, ErrEmailOutcomeUnknown
		}
		if err := c.recordApplied(cctx, req, resp, effectID); err != nil {
			return EmailDeliveryResponse{}, fmt.Errorf("emaildelivery: persist provider attempt: %w", err)
		}
		c.logf("emaildelivery.applied", "action_id", req.ActionID, "provider", resp.Provider, "provider_message_id", resp.ProviderMessageID)
		return resp, nil
	case EmailNotApplied:
		detail := firstNonEmpty(resp.Diagnostic, "provider rejected the send before application")
		if recErr := c.recordNotApplied(cctx, req, detail, effectID); recErr != nil {
			return EmailDeliveryResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", ErrEmailOutcomeNotApplied, recErr)
		}
		c.logf("emaildelivery.not_applied", "action_id", req.ActionID, "provider", resp.Provider, "diagnostic", resp.Diagnostic)
		return resp, ErrEmailOutcomeNotApplied
	default:
		detail := firstNonEmpty(resp.Diagnostic, "provider outcome ambiguous")
		if aerr != nil {
			detail = detail + ": " + aerr.Error()
		}
		if recErr := c.recordUnknown(cctx, req, detail, effectID); recErr != nil {
			return EmailDeliveryResponse{}, fmt.Errorf("%w; outcome persistence failed: %v", ErrEmailOutcomeUnknown, recErr)
		}
		c.logf("emaildelivery.unknown", "action_id", req.ActionID, "provider", resp.Provider, "diagnostic", resp.Diagnostic)
		return resp, ErrEmailOutcomeUnknown
	}
}

func (c *EmailDeliveryCapability) Reconcile(ctx any, conn sdk.Connection, req EmailDeliveryRequest, id sdk.EffectID) (EmailDeliveryResponse, sdk.Outcome, error) {
	if conn == nil || c.Adapter == nil {
		return EmailDeliveryResponse{}, sdk.OutcomeUnknown, fmt.Errorf("emaildelivery: reconcile requires connection and adapter")
	}
	cctx, ok := ctx.(context.Context)
	if !ok || cctx == nil {
		cctx = context.Background()
	}
	effectID := string(id)
	providerID := ""
	if c.ProviderIDFor != nil && req.ActionID != "" {
		pid, ferr := c.ProviderIDFor(cctx, req.TenantID, req.ActionID)
		if ferr != nil {
			// Storage failure is not a missing provider ID: stay
			// UNKNOWN, distinguishable, and never trigger adapter
			// reconciliation on an assumed absence.
			return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: req.Provider, Diagnostic: "provider_id_lookup_failed", EffectID: effectID},
				sdk.OutcomeUnknown, fmt.Errorf("%w: %v", ErrReconcileInconclusive, ferr)
		}
		providerID = pid
	}
	ref := ReconcileRef{
		TenantID: req.TenantID, ActionID: req.ActionID, EffectID: effectID,
		Provider: req.Provider, ProviderMessageID: providerID,
		MessageID: req.MessageID, IdempotencyKey: req.IdempotencyKey,
	}
	resp, aerr := c.Adapter.Reconcile(ctx, conn, ref)
	resp.Provider = firstNonEmpty(resp.Provider, req.Provider)
	resp.EffectID = effectID
	switch resp.Outcome {
	case EmailApplied:
		if strings.TrimSpace(resp.ProviderMessageID) == "" {
			return EmailDeliveryResponse{Outcome: EmailUnknown, Provider: resp.Provider}, sdk.OutcomeUnknown, ErrReconcileInconclusive
		}
		resp.Reconciled = true
		if err := c.recordApplied(cctx, req, resp, effectID); err != nil {
			return EmailDeliveryResponse{}, sdk.OutcomeUnknown, fmt.Errorf("emaildelivery: persist reconciled attempt: %w", err)
		}
		return resp, sdk.OutcomeApplied, nil
	case EmailNotApplied:
		return resp, sdk.OutcomeNotApplied, nil
	default:
		if aerr != nil {
			return resp, sdk.OutcomeUnknown, fmt.Errorf("%w: %v", ErrReconcileInconclusive, aerr)
		}
		return resp, sdk.OutcomeUnknown, ErrReconcileInconclusive
	}
}

func (c *EmailDeliveryCapability) Classify(err error) sdk.Outcome {
	return ClassifyEmailOutcome(err)
}

func (c *EmailDeliveryCapability) recordUnknown(ctx context.Context, req EmailDeliveryRequest, detail, effectID string) error {
	if c.UnknownRecorder != nil {
		return c.UnknownRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func (c *EmailDeliveryCapability) recordNotApplied(ctx context.Context, req EmailDeliveryRequest, detail, effectID string) error {
	if c.NotAppliedRecorder != nil {
		return c.NotAppliedRecorder(ctx, req, detail, effectID)
	}
	return nil
}

func (c *EmailDeliveryCapability) recordApplied(ctx context.Context, req EmailDeliveryRequest, resp EmailDeliveryResponse, effectID string) error {
	if c.AppliedAttemptRecorder != nil {
		return c.AppliedAttemptRecorder(ctx, req, resp, effectID)
	}
	return nil
}

func validateEmailDeliveryRequest(req EmailDeliveryRequest) error {
	if strings.TrimSpace(req.Subject) == "" || strings.TrimSpace(req.TextBody) == "" {
		return fmt.Errorf("emaildelivery: recipient, subject, and body required")
	}
	if err := validateHeaderField("recipient", req.To); err != nil {
		return err
	}
	if err := validateHeaderField("subject", req.Subject); err != nil {
		return err
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(req.To))
	if err != nil || addr.Address != strings.TrimSpace(req.To) {
		return fmt.Errorf("emaildelivery: recipient is not a valid mailbox")
	}
	for _, cc := range append(append([]string{}, req.Cc...), req.Bcc...) {
		a, err := mail.ParseAddress(strings.TrimSpace(cc))
		if err != nil || a.Address != strings.TrimSpace(cc) {
			return fmt.Errorf("emaildelivery: cc/bcc recipient is not a valid mailbox")
		}
	}
	if req.MessageID != "" {
		if err := validateHeaderField("message_id", strings.Trim(req.MessageID, "<>")); err != nil {
			return err
		}
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
