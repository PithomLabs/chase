package host

import (
	"context"
	"time"

	"github.com/pithomlabs/chase/internal/store"
)

// deliveryFirstAttemptAt returns the durable first-attempt time for
// an action (any recorded outcome), for idempotency-retention
// enforcement in the EmailDelivery capability.
func (h *Host) deliveryFirstAttemptAt(ctx context.Context, tenantID, actionID string) (time.Time, bool, error) {
	var first time.Time
	err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		return db.QueryRow(ctx, `SELECT created_at FROM chase_gmail_send_attempts
WHERE tenant_id = $1 AND action_id = $2`, tenantID, actionID).Scan(&first)
	})
	if err != nil {
		return time.Time{}, false, nil
	}
	return first, true, nil
}

// deliveryProviderIDFor returns the durable provider message ID for
// an action from its latest recorded attempt or the action row.
func (h *Host) deliveryProviderIDFor(ctx context.Context, tenantID, actionID string) (string, error) {
	var providerID string
	err := store.InTenantReadTx(ctx, h.Pool, tenantID, func(db store.DB) error {
		err := db.QueryRow(ctx, `SELECT provider_message_id FROM chase_gmail_send_attempts
WHERE tenant_id = $1 AND action_id = $2 AND provider_message_id <> ''
ORDER BY created_at DESC LIMIT 1`, tenantID, actionID).Scan(&providerID)
		if err == nil && providerID != "" {
			return nil
		}
		return db.QueryRow(ctx, `SELECT provider_ref FROM chase_external_actions
WHERE tenant_id = $1 AND id = $2`, tenantID, actionID).Scan(&providerID)
	})
	if err != nil {
		return "", nil
	}
	return providerID, nil
}
