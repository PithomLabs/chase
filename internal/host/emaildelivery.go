package host

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// deliveryFirstAttemptAt returns the durable first-attempt time for
// an action (any recorded outcome), for idempotency-retention
// enforcement in the EmailDelivery capability. A genuine no-row is
// "not exists"; every other storage failure propagates so the
// capability fails closed instead of dispatching.
func (h *Host) deliveryFirstAttemptAt(ctx context.Context, tenantID, actionID string) (time.Time, bool, error) {
	var first time.Time
	err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return db.QueryRow(ctx, `SELECT created_at FROM chase_gmail_send_attempts
WHERE tenant_id = $1 AND action_id = $2`, tenantID, actionID).Scan(&first)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return first, true, nil
}

// recordDeliveryInitiated durably anchors the first-attempt time
// before the first provider dispatch (see
// store.InsertSendAttemptInitiated).
func (h *Host) recordDeliveryInitiated(ctx context.Context, req providers.EmailDeliveryRequest, effectID string) error {
	actionID := req.ActionID
	if actionID == "" {
		actionID = "act_" + req.ProposalID
	}
	return store.InTenantTx(ctx, h.Pool, req.TenantID, func(db store.DB) error {
		return store.InsertSendAttemptInitiated(ctx, db, req.TenantID, actionID, effectID)
	})
}

// deliveryProviderIDFor returns the durable provider message ID for
// an action from its latest recorded attempt or the action row.
// Genuine no-rows (no recorded ID anywhere) return ("", nil);
// storage failures propagate so callers can distinguish an outage
// from a genuinely missing provider ID.
func (h *Host) deliveryProviderIDFor(ctx context.Context, tenantID, actionID string) (string, error) {
	var providerID string
	err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		err := db.QueryRow(ctx, `SELECT provider_message_id FROM chase_gmail_send_attempts
WHERE tenant_id = $1 AND action_id = $2 AND provider_message_id <> ''
ORDER BY created_at DESC LIMIT 1`, tenantID, actionID).Scan(&providerID)
		if err == nil && providerID != "" {
			return nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = db.QueryRow(ctx, `SELECT provider_ref FROM chase_external_actions
WHERE tenant_id = $1 AND id = $2`, tenantID, actionID).Scan(&providerID)
		if errors.Is(err, pgx.ErrNoRows) {
			providerID = ""
			return nil
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return providerID, nil
}
