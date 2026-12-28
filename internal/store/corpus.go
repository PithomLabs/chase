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

// ErrCorpusDeliveryConflict is returned when an existing delivery row
// for the same effect_id carries different delivery semantics than
// the seed being ensured (scenario identity, generation, or seq).
// Resume is refused rather than silently reusing the row.
var ErrCorpusDeliveryConflict = errors.New("store: corpus delivery conflict")

// CorpusSendSeed is one manifest row to persist for a delivery run.
// Scenario identity is deliberately absent: it is supplied once per
// run as a domain.ScenarioIdentity and stamped from that single
// source, so per-message seeds cannot disagree about it.
type CorpusSendSeed struct {
	Seq             int
	SenderRole      string
	SenderEmail     string
	Recipient       string
	Subject         string
	ThreadGroup     string
	EffectID        string
	MessageIDHeader string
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

// EnsureCorpusRun registers the scenario revision (if new) and
// inserts pending rows for a delivery generation without disturbing
// rows that already exist (resume-safe). The registry primary key is
// the serialization point: concurrent callers with the same identity
// converge on one registration, and a caller whose digest or
// algorithm differs from the registered revision is rejected with
// ErrScenarioRevisionConflict. Each seed insert is compared against
// any existing row for its effect_id; mismatched delivery semantics
// yield ErrCorpusDeliveryConflict.
func EnsureCorpusRun(ctx context.Context, e DB, tenantID string, identity domain.ScenarioIdentity, generation int, seeds []CorpusSendSeed) error {
	if err := identity.Validate(); err != nil {
		return err
	}
	var registeredDigest, registeredAlgorithm string
	err := e.QueryRow(ctx, `
INSERT INTO chase_scenario_revisions
(tenant_id, scenario_id, scenario_revision, content_digest, digest_algorithm)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (tenant_id, scenario_id, scenario_revision) DO NOTHING
RETURNING content_digest, digest_algorithm`,
		tenantID, identity.ScenarioID, identity.Revision, identity.ContentDigest, identity.DigestAlgorithm).
		Scan(&registeredDigest, &registeredAlgorithm)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		// This call won registration; the returned row is our own.
		registeredDigest, registeredAlgorithm = identity.ContentDigest, identity.DigestAlgorithm
	} else {
		err = e.QueryRow(ctx, `SELECT content_digest, digest_algorithm FROM chase_scenario_revisions
WHERE tenant_id = $1 AND scenario_id = $2 AND scenario_revision = $3`,
			tenantID, identity.ScenarioID, identity.Revision).Scan(&registeredDigest, &registeredAlgorithm)
		if err != nil {
			return err
		}
	}
	if registeredDigest != identity.ContentDigest || registeredAlgorithm != identity.DigestAlgorithm {
		return fmt.Errorf("%w: %s revision %d registered with digest %s/%s, refusing %s/%s; create a new scenario revision",
			ErrScenarioRevisionConflict, identity.ScenarioID, identity.Revision,
			registeredDigest, registeredAlgorithm, identity.ContentDigest, identity.DigestAlgorithm)
	}
	for _, sd := range seeds {
		var effectID string
		err := e.QueryRow(ctx, `
INSERT INTO chase_corpus_sends
(tenant_id, manifest_hash, scenario_id, scenario_revision, generation, seq, sender_role, sender_email, recipient, subject, thread_group, effect_id, message_id_header, status)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'pending')
ON CONFLICT (tenant_id, effect_id) DO NOTHING
RETURNING effect_id`,
			tenantID, identity.ContentDigest, identity.ScenarioID, identity.Revision, generation, sd.Seq, sd.SenderRole, sd.SenderEmail,
			sd.Recipient, sd.Subject, sd.ThreadGroup, sd.EffectID, sd.MessageIDHeader).Scan(&effectID)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var gotDigest string
		var gotScenarioID, gotThreadGroup *string
		var gotRevision, gotGeneration *int
		var gotSeqVal int
		if err := e.QueryRow(ctx, `SELECT manifest_hash, scenario_id, scenario_revision, generation, seq, thread_group
FROM chase_corpus_sends WHERE tenant_id = $1 AND effect_id = $2`,
			tenantID, sd.EffectID).Scan(&gotDigest, &gotScenarioID, &gotRevision, &gotGeneration, &gotSeqVal, &gotThreadGroup); err != nil {
			return err
		}
		if gin(gotRevision) != identity.Revision || gn(gotScenarioID) != identity.ScenarioID ||
			gotDigest != identity.ContentDigest || gotGeneration == nil || *gotGeneration != generation ||
			gotSeqVal != sd.Seq || gn(gotThreadGroup) != sd.ThreadGroup {
			return fmt.Errorf("%w: effect %s already recorded (scenario %s/%v digest %s generation %v seq %d thread %s), refusing (scenario %s/%d digest %s generation %d seq %d thread %s)",
				ErrCorpusDeliveryConflict, sd.EffectID,
				gn(gotScenarioID), gotRevision, gotDigest, gotGeneration, gotSeqVal, gn(gotThreadGroup),
				identity.ScenarioID, identity.Revision, identity.ContentDigest, generation, sd.Seq, sd.ThreadGroup)
		}
	}
	return nil
}

func gin(v *int) int {
	if v == nil {
		return -1
	}
	return *v
}

func gn(v *string) string {
	if v == nil {
		return ""
	}
	return *v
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
ORDER BY seq, effect_id`, tenantID, manifestHash, generation)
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
