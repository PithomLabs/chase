package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// CorpusLogicalForGmailMessage resolves the authoritative logical
// corpus thread (thread_group, seq) for a provider message ID from
// corpus delivery records. Only applied delivery records count;
// absence means no logical association (never inferred heuristically).
func CorpusLogicalForGmailMessage(ctx context.Context, q Queryer, tenantID, providerMessageID string) (string, int, bool) {
	var group string
	var seq int
	err := q.QueryRow(ctx, `
SELECT thread_group, seq FROM chase_corpus_sends
WHERE tenant_id = $1 AND provider_message_id = $2 AND status = 'applied' AND thread_group <> ''
ORDER BY generation DESC LIMIT 1`, tenantID, providerMessageID).Scan(&group, &seq)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, false
	}
	if err != nil {
		return "", 0, false
	}
	return group, seq, true
}

// RecordGmailSyncFailure upserts a per-message fetch failure so the
// message stays retry-eligible on the next sync (no watermark loss).
func RecordGmailSyncFailure(ctx context.Context, e Execer, tenantID, gmailID, errorClass string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_sync_failures (tenant_id, gmail_id, error_class, attempts, last_failed_at)
VALUES ($1, $2, $3, 1, now())
ON CONFLICT (tenant_id, gmail_id) DO UPDATE SET
  error_class = EXCLUDED.error_class,
  attempts = chase_gmail_sync_failures.attempts + 1,
  last_failed_at = now()`, tenantID, gmailID, errorClass)
	return err
}

// ClearGmailSyncFailure removes a failure record after a successful
// fetch/persist of that message.
func ClearGmailSyncFailure(ctx context.Context, e Execer, tenantID, gmailID string) error {
	_, err := e.Exec(ctx, `DELETE FROM chase_gmail_sync_failures WHERE tenant_id = $1 AND gmail_id = $2`, tenantID, gmailID)
	return err
}

// ListGmailSyncFailureIDs returns message IDs with recorded fetch
// failures, oldest first, for retry at the start of the next sync.
func ListGmailSyncFailureIDs(ctx context.Context, q Queryer, tenantID string, limit int) ([]string, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.Query(ctx, `
SELECT gmail_id FROM chase_gmail_sync_failures
WHERE tenant_id = $1 ORDER BY last_failed_at LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
