package app

import (
	"time"

	sdk "github.com/PithomLabs/miniapp-studio/sdk"

	"github.com/pithomlabs/chase/internal/providers"
)

// EmailDeliveryDeclaration declares the provider-neutral delivery
// capability retained for legacy reconciliation and local-mode
// tests. There is no customer-send execution in v0.1.0 (D8):
// approvals are prepared for Owner inspection only.
func EmailDeliveryDeclaration(mode string) sdk.CapabilityDeclaration {
	idem := sdk.ProviderIdempotency{
		Mode:      sdk.NoProviderIdempotency,
		Retention: sdk.IdempotencyRetention{Kind: sdk.RetentionNotApplicable},
	}
	_ = mode // customer-send modes were removed in v0.1.0 (D8); declaration is mode-independent now.
	return sdk.CapabilityDeclaration{
		Name:         providers.CapabilityEmailDelivery,
		Kind:         sdk.CapabilityMutatingEffect,
		RequestType:  sdk.SchemaID("chase.providers.EmailDeliveryRequest"),
		ResponseType: sdk.SchemaID("chase.providers.EmailDeliveryResponse"),
		Limits: sdk.Limits{
			Scope:          "chase.email.send",
			MaxConcurrency: sdk.CountLimit{State: sdk.LimitFinite, Value: 1},
			Rate:           sdk.RateLimit{State: sdk.LimitFinite, Requests: 10, PerNanos: int64(time.Minute)},
		},
		Idempotency: idem,
	}
}
