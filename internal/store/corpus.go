package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pithomlabs/chase/internal/domain"
)

// Gmail mailbox roles stored on chase_gmail_connections.mailbox_role.
const (
	GmailRoleReceiver   = "receiver"
	GmailRoleClient     = "client"
	GmailRoleDistractor = "distractor"
	GmailRoleAP         = "ap"
)

func scanGmailConnection(row interface{ Scan(...any) error }) (domain.GmailConnection, error) {
	var c domain.GmailConnection
	err := row.Scan(&c.TenantID, &c.MailboxRole, &c.OwnerEmail, &c.MailboxEmail, &c.GoogleSub,
		&c.Status, &c.KeyVersion, &c.TokenVersion, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.GmailConnection{Status: "disconnected"}, ErrNotFound
	}
	return c, err
}

const gmailConnectionCols = `tenant_id, mailbox_role, owner_email, mailbox_email, google_sub, status, key_version, token_version, updated_at`

// GetGmailConnectionByRole returns the connection row for one mailbox
// role ('receiver' or a corpus sender role) within a tenant.
func GetGmailConnectionByRole(ctx context.Context, q Queryer, tenantID, role string) (domain.GmailConnection, error) {
	return scanGmailConnection(q.QueryRow(ctx,
		`SELECT `+gmailConnectionCols+` FROM chase_gmail_connections WHERE tenant_id = $1 AND mailbox_role = $2`,
		tenantID, role))
}

// UpsertGmailConnectionByRole inserts or rotates the vaulted refresh
// token for one mailbox role, binding the verified mailbox identity.
func UpsertGmailConnectionByRole(ctx context.Context, e Execer, tenantID, role, ownerEmail, mailboxEmail, googleSub, encryptedToken, keyVersion string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_connections
(tenant_id, mailbox_role, owner_email, mailbox_email, google_sub, encrypted_refresh_token, key_version, status, token_version, updated_at, revoked_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'connected', 1, now(), NULL)
ON CONFLICT (tenant_id, mailbox_role) DO UPDATE SET
  owner_email = EXCLUDED.owner_email,
  mailbox_email = EXCLUDED.mailbox_email,
  google_sub = EXCLUDED.google_sub,
  encrypted_refresh_token = EXCLUDED.encrypted_refresh_token,
  key_version = EXCLUDED.key_version,
  status = 'connected',
  token_version = chase_gmail_connections.token_version + 1,
  updated_at = now(),
  revoked_at = NULL`, tenantID, role, ownerEmail, mailboxEmail, googleSub, encryptedToken, keyVersion)
	return err
}

// GetGmailRefreshCiphertextForRole returns the vaulted refresh token
// ciphertext for one mailbox role.
func GetGmailRefreshCiphertextForRole(ctx context.Context, q Queryer, tenantID, role string) (ciphertext, keyVersion string, err error) {
	err = q.QueryRow(ctx,
		`SELECT encrypted_refresh_token, key_version FROM chase_gmail_connections WHERE tenant_id = $1 AND mailbox_role = $2`,
		tenantID, role).Scan(&ciphertext, &keyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return ciphertext, keyVersion, err
}

// ErrScenarioRevisionConflict is returned when content for an existing
// (scenario_id, scenario_revision) differs from the recorded digest.
// The author must create a new scenario revision; existing rows are
// never rewritten.
var ErrScenarioRevisionConflict = errors.New("store: scenario revision content conflict")

// CorpusSendSeed is one manifest row to persist for a delivery run.
type CorpusSendSeed struct {
	ScenarioID       string
	ScenarioRevision int
	Seq              int
	SenderRole       string
	SenderEmail      string
	Recipient        string
	Subject          string
	ThreadGroup      string
	EffectID         string
	MessageIDHeader  string
}

// CorpusSend is one durable per-message delivery attempt row.
type CorpusSend struct {
	TenantID          string
	ManifestHash      string
	ScenarioID        *string
	ScenarioRevision  *int
	Generation        int
	Seq               int
	SenderRole        string
	SenderEmail       string
	Recipient         string
	Subject           string
	ThreadGroup       string
	EffectID          string
	MessageIDHeader   string
	Status            string // pending | applied | not_applied | unknown
	ProviderMessageID string
	ProviderThreadID  string
	Detail            string
	AttemptCount      int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// EnsureCorpusRun inserts pending rows for a delivery generation
// without disturbing rows that already exist (resume-safe).
func EnsureCorpusRun(ctx context.Context, e DB, tenantID, manifestHash string, generation int, seeds []CorpusSendSeed) error {
	for _, s := range seeds {
		if s.ScenarioID == "" || s.ScenarioRevision < 1 {
			return errors.New("store: corpus send seed must carry complete scenario identity (scenario_id + revision)")
		}
	}
	if len(seeds) > 0 {
		first := seeds[0]
		var existing string
		err := e.QueryRow(ctx, `SELECT manifest_hash FROM chase_corpus_sends
WHERE tenant_id = $1 AND scenario_id = $2 AND scenario_revision = $3 LIMIT 1`,
			tenantID, first.ScenarioID, first.ScenarioRevision).Scan(&existing)
		if err == nil && existing != manifestHash {
			return fmt.Errorf("%w: %s revision %d already recorded with digest %s, refusing digest %s; create a new scenario revision",
				ErrScenarioRevisionConflict, first.ScenarioID, first.ScenarioRevision, existing, manifestHash)
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	for _, s := range seeds {
		if _, err := e.Exec(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'pending')
ON CONFLICT (tenant_id, effect_id) DO NOTHING`,
			tenantID, manifestHash, s.ScenarioID, s.ScenarioRevision, generation, s.Seq, s.SenderRole, s.SenderEmail,
			s.Recipient, s.Subject, s.ThreadGroup, s.EffectID, s.MessageIDHeader); err != nil {
			return err
		}
	}
	return nil
}

// LatestCorpusGeneration returns the highest delivery generation stored
// for a manifest hash, if any.
func LatestCorpusGeneration(ctx context.Context, q Queryer, tenantID, manifestHash string) (int, bool, error) {
	var gen *int
	err := q.QueryRow(ctx,
		`SELECT max(generation) FROM chase_corpus_sends WHERE tenant_id = $1 AND manifest_hash = $2`,
		tenantID, manifestHash).Scan(&gen)
	if err != nil || gen == nil {
		return 0, false, err
	}
	return *gen, true, nil
}

// ListCorpusSends returns one generation's rows in manifest order.
func ListCorpusSends(ctx context.Context, q Queryer, tenantID, manifestHash string, generation int) ([]CorpusSend, error) {
	rows, err := q.Query(ctx, `
SELECT tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient,
       subject, thread_group, effect_id, message_id_header, status,
       provider_message_id, provider_thread_id, detail, attempt_count, created_at, updated_at
FROM chase_corpus_sends
WHERE tenant_id = $1 AND manifest_hash = $2 AND generation = $3
ORDER BY seq`, tenantID, manifestHash, generation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CorpusSend
	for rows.Next() {
		var r CorpusSend
		if err := rows.Scan(&r.TenantID, &r.ManifestHash, &r.ScenarioID, &r.ScenarioRevision, &r.Generation, &r.Seq, &r.SenderRole,
			&r.SenderEmail, &r.Recipient, &r.Subject, &r.ThreadGroup, &r.EffectID, &r.MessageIDHeader,
			&r.Status, &r.ProviderMessageID, &r.ProviderThreadID, &r.Detail, &r.AttemptCount,
			&r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkCorpusSendByEffect records one send outcome and increments the
// attempt counter. Called from the send capability's outcome recorders.
func MarkCorpusSendByEffect(ctx context.Context, e Execer, tenantID, effectID, status, providerMessageID, providerThreadID, detail string) error {
	_, err := e.Exec(ctx, `
UPDATE chase_corpus_sends
SET status = $3,
    provider_message_id = CASE WHEN $4 <> '' THEN $4 ELSE provider_message_id END,
    provider_thread_id = CASE WHEN $5 <> '' THEN $5 ELSE provider_thread_id END,
    detail = $6,
    attempt_count = attempt_count + 1,
    updated_at = now()
WHERE tenant_id = $1 AND effect_id = $2`, tenantID, effectID, status, providerMessageID, providerThreadID, detail)
	return err
}
