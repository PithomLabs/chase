package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// GmailSendAttempt is durable evidence that the Gmail provider call was
// reached. It lets the recovery sweep detect a framework post-call failure
// that would otherwise leave the external action silently pending.
type GmailSendAttempt struct {
	TenantID          string
	ActionID          string
	EffectID          string
	Outcome           string
	ProviderMessageID string
	ThreadID          string
	Detail            string
	UpdatedAt         time.Time
}

func UpsertGmailSendAttempt(ctx context.Context, e Execer, a GmailSendAttempt) error {
	if a.TenantID == "" || a.ActionID == "" || a.EffectID == "" || a.Outcome == "" {
		return errors.New("store: complete Gmail send attempt required")
	}
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_send_attempts
(tenant_id, action_id, effect_id, outcome, provider_message_id, thread_id, detail, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,now())
ON CONFLICT (tenant_id, action_id) DO UPDATE SET
  effect_id = EXCLUDED.effect_id,
  outcome = EXCLUDED.outcome,
  provider_message_id = CASE WHEN EXCLUDED.provider_message_id <> '' THEN EXCLUDED.provider_message_id ELSE chase_gmail_send_attempts.provider_message_id END,
  thread_id = CASE WHEN EXCLUDED.thread_id <> '' THEN EXCLUDED.thread_id ELSE chase_gmail_send_attempts.thread_id END,
  detail = EXCLUDED.detail,
  updated_at = now()`,
		a.TenantID, a.ActionID, a.EffectID, a.Outcome, a.ProviderMessageID, a.ThreadID, a.Detail)
	return err
}

func GetGmailSendAttempt(ctx context.Context, q Queryer, tenantID, actionID string) (*GmailSendAttempt, error) {
	var a GmailSendAttempt
	err := q.QueryRow(ctx, `
SELECT tenant_id, action_id, effect_id, outcome, provider_message_id, thread_id, detail, updated_at
FROM chase_gmail_send_attempts WHERE tenant_id = $1 AND action_id = $2`, tenantID, actionID).Scan(
		&a.TenantID, &a.ActionID, &a.EffectID, &a.Outcome, &a.ProviderMessageID, &a.ThreadID, &a.Detail, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}
