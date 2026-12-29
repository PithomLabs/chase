package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// GmailThreadBinding is a trusted, audited mapping from a Gmail thread to one
// CHASE client/invoice case. Unmapped threads are intentionally absent.
type GmailThreadBinding struct {
	TenantID      string
	ThreadID      string
	ClientID      string
	InvoiceID     string
	BindingSource string
	ConfirmedBy   string
	ConfirmedAt   *time.Time
}

func GetGmailThreadBinding(ctx context.Context, q Queryer, tenantID, threadID string) (*GmailThreadBinding, error) {
	var b GmailThreadBinding
	var confirmed *time.Time
	err := q.QueryRow(ctx, `
SELECT tenant_id, thread_id, client_id, invoice_id, binding_source, confirmed_by, confirmed_at
FROM chase_gmail_thread_bindings
WHERE tenant_id = $1 AND thread_id = $2`, tenantID, threadID).Scan(
		&b.TenantID, &b.ThreadID, &b.ClientID, &b.InvoiceID,
		&b.BindingSource, &b.ConfirmedBy, &confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.ConfirmedAt = confirmed
	return &b, nil
}

// GmailThreadMessageCount reports whether a thread has stored messages in the
// tenant. It is used to validate trusted thread-binding actions.
func GmailThreadMessageCount(ctx context.Context, q Queryer, tenantID, threadID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM chase_gmail_messages
WHERE tenant_id = $1 AND thread_id = $2`, tenantID, threadID).Scan(&n)
	return n, err
}

// UnboundGmailThread is a stored thread that has not been linked to a case.
// Its messages are excluded from case context until a trusted Owner/config
// binding is recorded.
type UnboundGmailThread struct {
	ThreadID     string
	Subject      string
	From         string
	Snippet      string
	ReceivedAt   time.Time
	MessageCount int
}

// ListUnboundGmailThreads returns recent threads with no trusted case binding
// for the one-time Owner confirmation UI. Ambiguous threads stay excluded from
// Role 2a context and the case dashboard until confirmed.
func ListUnboundGmailThreads(ctx context.Context, q Queryer, tenantID string, limit int) ([]UnboundGmailThread, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := q.Query(ctx, `
WITH grouped AS (
  SELECT *,
    CASE WHEN logical_thread_id <> '' THEN 'logical:' || logical_thread_id
         ELSE 'provider:' || thread_id END AS gkey
  FROM chase_gmail_messages
  WHERE tenant_id = $1 AND (client_id = '' OR invoice_id = '')
), unbound AS (
  SELECT DISTINCT ON (gkey) gkey, thread_id, subject, from_addr, snippet, received_at
  FROM grouped g
  WHERE NOT EXISTS (
      SELECT 1 FROM chase_gmail_thread_bindings b
      WHERE b.tenant_id = $1 AND b.thread_id = g.thread_id
    )
    AND NOT EXISTS (
      SELECT 1 FROM chase_gmail_thread_bindings b
      JOIN chase_gmail_messages bm
        ON bm.tenant_id = $1 AND bm.thread_id = b.thread_id
      WHERE b.tenant_id = $1 AND g.logical_thread_id <> ''
        AND bm.logical_thread_id = g.logical_thread_id
    )
  ORDER BY gkey, received_at DESC
), counts AS (
  SELECT gkey, count(*) AS n FROM grouped GROUP BY gkey
)
SELECT u.thread_id, u.subject, u.from_addr, u.snippet, u.received_at, c.n
FROM unbound u JOIN counts c ON c.gkey = u.gkey
ORDER BY u.received_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UnboundGmailThread
	for rows.Next() {
		var t UnboundGmailThread
		if err := rows.Scan(&t.ThreadID, &t.Subject, &t.From, &t.Snippet, &t.ReceivedAt, &t.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// BindGmailThread creates or updates a trusted binding and associates all
// currently stored messages in that thread with the case.
func BindGmailThread(ctx context.Context, e Execer, b GmailThreadBinding) error {
	if b.TenantID == "" || b.ThreadID == "" || b.ClientID == "" || b.InvoiceID == "" {
		return errors.New("store: complete Gmail thread binding required")
	}
	if b.BindingSource == "" {
		b.BindingSource = "config"
	}
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_thread_bindings
(tenant_id, thread_id, client_id, invoice_id, binding_source, confirmed_by, confirmed_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,now())
ON CONFLICT (tenant_id, thread_id) DO UPDATE SET
  client_id = EXCLUDED.client_id,
  invoice_id = EXCLUDED.invoice_id,
  binding_source = EXCLUDED.binding_source,
  confirmed_by = EXCLUDED.confirmed_by,
  confirmed_at = EXCLUDED.confirmed_at,
  updated_at = now()`,
		b.TenantID, b.ThreadID, b.ClientID, b.InvoiceID, b.BindingSource,
		b.ConfirmedBy, b.ConfirmedAt)
	if err != nil {
		return err
	}
	_, err = e.Exec(ctx, `
UPDATE chase_gmail_messages
SET client_id = $1, invoice_id = $2
WHERE tenant_id = $3 AND thread_id = $4`,
		b.ClientID, b.InvoiceID, b.TenantID, b.ThreadID)
	return err
}
