package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pithomlabs/chase/internal/domain"
)

var ErrNotFound = errors.New("store: not found")
var ErrNoQueuedRun = errors.New("store: no queued agent run")

func GetTenant(ctx context.Context, q Queryer, tenantID string) (domain.Tenant, error) {
	var t domain.Tenant
	err := q.QueryRow(ctx, `
SELECT id, name, owner_email, box_root_id, pinecone_namespace
FROM chase_tenants WHERE id = $1`, tenantID).Scan(
		&t.ID, &t.Name, &t.OwnerEmail, &t.BoxRootID, &t.PineconeNS)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tenant{}, ErrNotFound
	}
	return t, err
}

func GetClient(ctx context.Context, q Queryer, tenantID, clientID string) (domain.Client, error) {
	var c domain.Client
	err := q.QueryRow(ctx, `
SELECT id, tenant_id, name, contact_email
FROM chase_clients WHERE tenant_id = $1 AND id = $2`, tenantID, clientID).Scan(
		&c.ID, &c.TenantID, &c.Name, &c.ContactEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Client{}, ErrNotFound
	}
	return c, err
}

// Membership is one authorized tenant member.
type Membership struct {
	TenantID  string
	Principal string
	Role      string
	GoogleSub string
}

func GetMembership(ctx context.Context, q Queryer, tenantID, principal string) (Membership, error) {
	var m Membership
	err := q.QueryRow(ctx, `
SELECT tenant_id, principal, role, google_sub
FROM chase_memberships WHERE tenant_id = $1 AND principal = $2`, tenantID, principal).Scan(
		&m.TenantID, &m.Principal, &m.Role, &m.GoogleSub)
	if errors.Is(err, pgx.ErrNoRows) {
		return Membership{}, ErrNotFound
	}
	return m, err
}

// BindMembershipGoogleSub stores a verified Google subject only when the
// pre-provisioned membership has no subject yet (or it already matches).
func BindMembershipGoogleSub(ctx context.Context, e Execer, tenantID, principal, sub string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_memberships SET google_sub = $1, updated_at = now()
WHERE tenant_id = $2 AND principal = $3 AND (google_sub = '' OR google_sub = $1)`,
		sub, tenantID, principal)
}

func GetInvoice(ctx context.Context, q Queryer, tenantID, invoiceID string) (domain.Invoice, error) {
	var inv domain.Invoice
	err := q.QueryRow(ctx, `
SELECT id, tenant_id, client_id, number, amount_minor, currency, due_date,
       payment_state, collection_state, pause_reason, revision
FROM chase_invoices WHERE tenant_id = $1 AND id = $2`, tenantID, invoiceID).Scan(
		&inv.ID, &inv.TenantID, &inv.ClientID, &inv.Number, &inv.AmountMinor,
		&inv.Currency, &inv.DueDate, &inv.PaymentState, &inv.CollectionState,
		&inv.PauseReason, &inv.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Invoice{}, ErrNotFound
	}
	return inv, err
}

func PrimaryInvoice(ctx context.Context, q Queryer, tenantID string) (domain.Invoice, error) {
	var id string
	err := q.QueryRow(ctx, `SELECT id FROM chase_invoices WHERE tenant_id = $1 ORDER BY created_at, id LIMIT 1`, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Invoice{}, ErrNotFound
	}
	if err != nil {
		return domain.Invoice{}, err
	}
	return GetInvoice(ctx, q, tenantID, id)
}

func UpdateInvoiceCollectionState(ctx context.Context, e Execer, tenantID, invoiceID, state string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_invoices SET collection_state = $1, revision = revision + 1
WHERE tenant_id = $2 AND id = $3`, state, tenantID, invoiceID)
}

func PauseInvoice(ctx context.Context, e Execer, tenantID, invoiceID, reason string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_invoices SET collection_state = 'paused', pause_reason = $1, revision = revision + 1
WHERE tenant_id = $2 AND id = $3`, reason, tenantID, invoiceID)
}

func ListDocuments(ctx context.Context, q Queryer, tenantID, clientID string) ([]domain.Document, error) {
	rows, err := q.Query(ctx, `
SELECT id, tenant_id, client_id, relationship, box_folder_id, box_file_id,
       box_version_id, content_hash, verified, page_count
FROM chase_documents WHERE tenant_id = $1 AND client_id = $2 ORDER BY id`, tenantID, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Document
	for rows.Next() {
		var d domain.Document
		if err := rows.Scan(&d.ID, &d.TenantID, &d.ClientID, &d.Relationship,
			&d.BoxFolderID, &d.BoxFileID, &d.BoxVersionID, &d.ContentHash,
			&d.Verified, &d.PageCount); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func DocumentMap(docs []domain.Document) map[string]domain.Document {
	out := make(map[string]domain.Document, len(docs))
	for _, d := range docs {
		out[d.ID] = d
	}
	return out
}

func ListGoverningSOWs(ctx context.Context, q Queryer, tenantID, clientID string) ([]domain.GoverningSOW, error) {
	rows, err := q.Query(ctx, `
SELECT id, tenant_id, client_id, document_id, box_file_id, box_version_id,
       effective_from, effective_to, active, verified
FROM chase_governing_sows WHERE tenant_id = $1 AND client_id = $2 ORDER BY id`, tenantID, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.GoverningSOW
	for rows.Next() {
		var s domain.GoverningSOW
		var to *time.Time
		if err := rows.Scan(&s.ID, &s.TenantID, &s.ClientID, &s.DocumentID,
			&s.BoxFileID, &s.BoxVersionID, &s.EffectiveFrom, &to,
			&s.Active, &s.Verified); err != nil {
			return nil, err
		}
		if to != nil {
			s.EffectiveTo = *to
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func GetGmailConnection(ctx context.Context, q Queryer, tenantID string) (domain.GmailConnection, error) {
	return GetGmailConnectionByRole(ctx, q, tenantID, GmailRoleReceiver)
}

func UpsertGmailConnection(ctx context.Context, e Execer, tenantID, ownerEmail, encryptedToken, keyVersion, status string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_connections
(tenant_id, mailbox_role, owner_email, encrypted_refresh_token, key_version, status, token_version, updated_at)
VALUES ($1, 'receiver', $2, $3, $4, $5, 1, now())
ON CONFLICT (tenant_id, mailbox_role) DO UPDATE SET
  owner_email = EXCLUDED.owner_email,
  encrypted_refresh_token = EXCLUDED.encrypted_refresh_token,
  key_version = EXCLUDED.key_version,
  status = EXCLUDED.status,
  token_version = chase_gmail_connections.token_version + 1,
  updated_at = now()`, tenantID, ownerEmail, encryptedToken, keyVersion, status)
	return err
}

func GetGmailRefreshCiphertext(ctx context.Context, q Queryer, tenantID string) (ciphertext, keyVersion string, err error) {
	err = q.QueryRow(ctx, `
SELECT encrypted_refresh_token, key_version FROM chase_gmail_connections WHERE tenant_id = $1 AND mailbox_role = 'receiver'`, tenantID).Scan(&ciphertext, &keyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return ciphertext, keyVersion, err
}

type GmailMessageFull struct {
	domain.GmailMessageRef
	BodyText  string
	ClientID  string
	InvoiceID string
}

func InsertGmailMessage(ctx context.Context, e Execer, tenantID string, m GmailMessageFull) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_gmail_messages
(tenant_id, id, thread_id, from_addr, to_addr, subject, snippet, body_text, received_at, client_id, invoice_id, rfc822_message_id, logical_thread_id, corpus_seq)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
ON CONFLICT (tenant_id, id) DO UPDATE SET
  client_id = CASE WHEN EXCLUDED.client_id <> '' THEN EXCLUDED.client_id ELSE chase_gmail_messages.client_id END,
  invoice_id = CASE WHEN EXCLUDED.invoice_id <> '' THEN EXCLUDED.invoice_id ELSE chase_gmail_messages.invoice_id END,
  rfc822_message_id = CASE WHEN EXCLUDED.rfc822_message_id <> '' THEN EXCLUDED.rfc822_message_id ELSE chase_gmail_messages.rfc822_message_id END,
  logical_thread_id = CASE WHEN EXCLUDED.logical_thread_id <> '' THEN EXCLUDED.logical_thread_id ELSE chase_gmail_messages.logical_thread_id END,
  corpus_seq = CASE WHEN EXCLUDED.corpus_seq <> 0 THEN EXCLUDED.corpus_seq ELSE chase_gmail_messages.corpus_seq END`,
		tenantID, m.ID, m.ThreadID, m.From, m.To, m.Subject, m.Snippet, m.BodyText,
		m.ReceivedAt, m.ClientID, m.InvoiceID, m.RFC822MessageID, m.LogicalThreadID, m.CorpusSeq)
	return err
}

func ListGmailMessagesForCase(ctx context.Context, q Queryer, tenantID, clientID, invoiceID string, limit int) ([]GmailMessageFull, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := q.Query(ctx, `
SELECT id, thread_id, from_addr, to_addr, subject, snippet, body_text, received_at, rfc822_message_id, logical_thread_id, corpus_seq
FROM chase_gmail_messages
WHERE tenant_id = $1 AND (
  (client_id = $2 AND (invoice_id = $3 OR invoice_id = ''))
  OR (logical_thread_id <> '' AND EXISTS (
    SELECT 1 FROM chase_gmail_messages b
    WHERE b.tenant_id = $1 AND b.client_id = $2 AND b.invoice_id = $3
      AND b.logical_thread_id = chase_gmail_messages.logical_thread_id)))
ORDER BY received_at DESC LIMIT $4`, tenantID, clientID, invoiceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GmailMessageFull
	for rows.Next() {
		var m GmailMessageFull
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.From, &m.To, &m.Subject, &m.Snippet,
			&m.BodyText, &m.ReceivedAt, &m.RFC822MessageID, &m.LogicalThreadID, &m.CorpusSeq); err != nil {
			return nil, err
		}
		m.ClientID, m.InvoiceID = clientID, invoiceID
		out = append(out, m)
	}
	return out, rows.Err()
}

func ListGmailMessages(ctx context.Context, q Queryer, tenantID string, limit int) ([]GmailMessageFull, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := q.Query(ctx, `
SELECT id, thread_id, from_addr, to_addr, subject, snippet, body_text, received_at, rfc822_message_id, logical_thread_id, corpus_seq
FROM chase_gmail_messages WHERE tenant_id = $1 ORDER BY received_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GmailMessageFull
	for rows.Next() {
		var m GmailMessageFull
		if err := rows.Scan(&m.ID, &m.ThreadID, &m.From, &m.To, &m.Subject,
			&m.Snippet, &m.BodyText, &m.ReceivedAt, &m.RFC822MessageID, &m.LogicalThreadID, &m.CorpusSeq); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- agent runs ---

func CreateAgentRun(ctx context.Context, e Execer, tenantID, invoiceID, runID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_agent_runs (id, tenant_id, invoice_id, status) VALUES ($1,$2,$3,'queued')
ON CONFLICT (id) DO NOTHING`, runID, tenantID, invoiceID)
	return err
}

func GetRun(ctx context.Context, q Queryer, tenantID, runID string) (domain.AgentRun, error) {
	var r domain.AgentRun
	var lease *time.Time
	err := q.QueryRow(ctx, `
SELECT id, tenant_id, invoice_id, status, claimed_by, lease_until, error_code, revision, created_at, updated_at
FROM chase_agent_runs WHERE tenant_id = $1 AND id = $2`, tenantID, runID).Scan(
		&r.ID, &r.TenantID, &r.InvoiceID, &r.Status, &r.ClaimedBy, &lease,
		&r.ErrorCode, &r.Revision, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AgentRun{}, ErrNotFound
	}
	if lease != nil {
		r.LeaseUntil = *lease
	}
	return r, err
}

func LatestRunForInvoice(ctx context.Context, q Queryer, tenantID, invoiceID string) (*domain.AgentRun, error) {
	var id string
	err := q.QueryRow(ctx, `
SELECT id FROM chase_agent_runs WHERE tenant_id = $1 AND invoice_id = $2
ORDER BY created_at DESC, id DESC LIMIT 1`, tenantID, invoiceID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := GetRun(ctx, q, tenantID, id)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ClaimQueuedRun claims the oldest queued or expired-claimed run. A
// redelivered run keeps its stable ID; duplicate delivery cannot fork state.
func ClaimQueuedRun(ctx context.Context, q Queryer, tenantID, agentID string, lease time.Duration) (domain.AgentRun, error) {
	var r domain.AgentRun
	var leaseUntil time.Time
	err := q.QueryRow(ctx, `
UPDATE chase_agent_runs SET status = 'claimed', claimed_by = $2,
  lease_until = now() + make_interval(secs => $3), updated_at = now()
WHERE id = (
  SELECT id FROM chase_agent_runs
  WHERE tenant_id = $1 AND (status = 'queued' OR (status = 'claimed' AND lease_until < now()))
  ORDER BY created_at, id LIMIT 1
)
RETURNING id, tenant_id, invoice_id, status, claimed_by, lease_until, error_code, revision, created_at, updated_at`,
		tenantID, agentID, lease.Seconds()).Scan(
		&r.ID, &r.TenantID, &r.InvoiceID, &r.Status, &r.ClaimedBy, &leaseUntil,
		&r.ErrorCode, &r.Revision, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AgentRun{}, ErrNoQueuedRun
	}
	r.LeaseUntil = leaseUntil
	return r, err
}

func SetRunStatus(ctx context.Context, e Execer, tenantID, runID, status string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_agent_runs SET status = $1, updated_at = now()
WHERE tenant_id = $2 AND id = $3`, status, tenantID, runID)
}

// FailRunIfActive transitions a run to failed only from an active
// state (claimed/running), atomically with the caller's event write
// in the same transaction. transitioned=false means the run was
// already terminal and no blocked event may be recorded for it.
func FailRunIfActive(ctx context.Context, e Execer, tenantID, runID, code string) (bool, error) {
	n, err := e.Exec(ctx, `
UPDATE chase_agent_runs SET status = 'failed', error_code = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND status IN ('claimed','running')`, tenantID, runID, code)
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// ExtendRunLeaseAfter pushes an active run's lease to at least
// now()+retryAfter (SQL-side clock), honoring a provider's minimum
// wait across reclaim cycles. It never shortens the lease and only
// touches active (claimed/running) runs of the tenant. retryAfter
// must already be clamped by the caller.
func ExtendRunLeaseAfter(ctx context.Context, e Execer, tenantID, runID string, retryAfter time.Duration) (bool, error) {
	n, err := e.Exec(ctx, `
UPDATE chase_agent_runs SET
  lease_until = GREATEST(COALESCE(lease_until, now() + make_interval(secs => $3)), now() + make_interval(secs => $3)),
  updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND status IN ('claimed','running')`, tenantID, runID, retryAfter.Seconds())
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func FailRun(ctx context.Context, e Execer, tenantID, runID, code string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_agent_runs SET status = 'failed', error_code = $1, updated_at = now()
WHERE tenant_id = $2 AND id = $3`, code, tenantID, runID)
}

func AddRunEvent(ctx context.Context, q Queryer, tenantID, runID, step, status, detail string) error {
	return q.QueryRow(ctx, `
INSERT INTO chase_agent_run_events (tenant_id, run_id, seq, step, status, detail)
VALUES ($1, $2, nextval('chase_agent_run_event_seq'), $3, $4, $5)
RETURNING seq`, tenantID, runID, step, status, detail).Scan(new(int64))
}

func ListRunEvents(ctx context.Context, q Queryer, tenantID, runID string) ([]domain.AgentRunEvent, error) {
	rows, err := q.Query(ctx, `
SELECT run_id, seq, step, status, detail, created_at
FROM chase_agent_run_events WHERE tenant_id = $1 AND run_id = $2 ORDER BY seq`, tenantID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AgentRunEvent
	for rows.Next() {
		var e domain.AgentRunEvent
		if err := rows.Scan(&e.RunID, &e.Seq, &e.Step, &e.Status, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- proposals ---

func InsertProposal(ctx context.Context, e Execer, p domain.Proposal) error {
	facts, err := json.Marshal(p.Facts)
	if err != nil {
		return err
	}
	ev, err := json.Marshal(p.EvidenceRefs)
	if err != nil {
		return err
	}
	_, err = e.Exec(ctx, `
INSERT INTO chase_proposals
(id, tenant_id, run_id, invoice_id, base_revision, client_email, subject, body,
 action, facts_json, evidence_json, explanation, limitations, digest, status)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
ON CONFLICT (tenant_id, run_id) DO UPDATE SET
  subject = EXCLUDED.subject, body = EXCLUDED.body, action = EXCLUDED.action,
  facts_json = EXCLUDED.facts_json, evidence_json = EXCLUDED.evidence_json,
  explanation = EXCLUDED.explanation, limitations = EXCLUDED.limitations,
  digest = EXCLUDED.digest, status = EXCLUDED.status`,
		p.ID, p.TenantID, p.RunID, p.InvoiceID, p.BaseRevision, p.ClientEmail,
		p.Subject, p.Body, p.Action, facts, ev, p.Explanation, p.Limitations,
		p.Digest, p.Status)
	return err
}

func scanProposal(row Row) (domain.Proposal, error) {
	var p domain.Proposal
	var facts, ev []byte
	err := row.Scan(&p.ID, &p.TenantID, &p.RunID, &p.InvoiceID, &p.BaseRevision,
		&p.ClientEmail, &p.Subject, &p.Body, &p.Action, &facts, &ev,
		&p.Explanation, &p.Limitations, &p.Digest, &p.Status, &p.CreatedAt)
	if err != nil {
		return domain.Proposal{}, err
	}
	if len(facts) > 0 {
		_ = json.Unmarshal(facts, &p.Facts)
	}
	if len(ev) > 0 {
		_ = json.Unmarshal(ev, &p.EvidenceRefs)
	}
	return p, nil
}

const proposalCols = `id, tenant_id, run_id, invoice_id, base_revision, client_email,
subject, body, action, facts_json, evidence_json, explanation, limitations, digest, status, created_at`

func GetProposalByRun(ctx context.Context, q Queryer, tenantID, runID string) (domain.Proposal, error) {
	p, err := scanProposal(q.QueryRow(ctx, `SELECT `+proposalCols+`
FROM chase_proposals WHERE tenant_id = $1 AND run_id = $2`, tenantID, runID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Proposal{}, ErrNotFound
	}
	return p, err
}

func GetProposal(ctx context.Context, q Queryer, tenantID, proposalID string) (domain.Proposal, error) {
	p, err := scanProposal(q.QueryRow(ctx, `SELECT `+proposalCols+`
FROM chase_proposals WHERE tenant_id = $1 AND id = $2`, tenantID, proposalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Proposal{}, ErrNotFound
	}
	return p, err
}

func LatestProposalForInvoice(ctx context.Context, q Queryer, tenantID, invoiceID string) (*domain.Proposal, error) {
	p, err := scanProposal(q.QueryRow(ctx, `SELECT `+proposalCols+`
FROM chase_proposals WHERE tenant_id = $1 AND invoice_id = $2
ORDER BY created_at DESC, id DESC LIMIT 1`, tenantID, invoiceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func SetProposalStatus(ctx context.Context, e Execer, tenantID, proposalID, status string) error {
	_, err := e.Exec(ctx, `UPDATE chase_proposals SET status = $1 WHERE tenant_id = $2 AND id = $3`,
		status, tenantID, proposalID)
	return err
}

// --- approvals ---

func InsertApproval(ctx context.Context, e Execer, a domain.Approval) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_approvals
(id, tenant_id, proposal_id, owner, action, recipient, subject, body_digest,
 payload_digest, flow_exec_ref, invoice_revision, status, expires_at, consumed_at, created_at,
 in_reply_to, "references")
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		a.ID, a.TenantID, a.ProposalID, a.Owner, a.Action, a.Recipient, a.Subject,
		a.BodyDigest, a.PayloadDigest, a.FlowExecRef, a.InvoiceRevision, a.Status,
		a.ExpiresAt, a.ConsumedAt, a.CreatedAt, a.InReplyTo, a.References)
	return err
}

const approvalCols = `id, tenant_id, proposal_id, owner, action, recipient, subject,
body_digest, payload_digest, flow_exec_ref, invoice_revision, status, expires_at, consumed_at, created_at,
in_reply_to, "references"`

func scanApproval(row Row) (domain.Approval, error) {
	var a domain.Approval
	var consumed *time.Time
	err := row.Scan(&a.ID, &a.TenantID, &a.ProposalID, &a.Owner, &a.Action,
		&a.Recipient, &a.Subject, &a.BodyDigest, &a.PayloadDigest,
		&a.FlowExecRef, &a.InvoiceRevision, &a.Status, &a.ExpiresAt,
		&consumed, &a.CreatedAt, &a.InReplyTo, &a.References)
	if consumed != nil {
		a.ConsumedAt = consumed
	}
	return a, err
}

func GetApprovalByProposal(ctx context.Context, q Queryer, tenantID, proposalID string) (*domain.Approval, error) {
	a, err := scanApproval(q.QueryRow(ctx, `SELECT `+approvalCols+`
FROM chase_approvals WHERE tenant_id = $1 AND proposal_id = $2
ORDER BY created_at DESC LIMIT 1`, tenantID, proposalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func GetApproval(ctx context.Context, q Queryer, tenantID, approvalID string) (*domain.Approval, error) {
	a, err := scanApproval(q.QueryRow(ctx, `SELECT `+approvalCols+`
FROM chase_approvals WHERE tenant_id = $1 AND id = $2`, tenantID, approvalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func ConsumeApproval(ctx context.Context, e Execer, tenantID, approvalID string) (int64, error) {
	return e.Exec(ctx, `
UPDATE chase_approvals SET status = 'approved', consumed_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'pending' AND consumed_at IS NULL`, tenantID, approvalID)
}

func SetApprovalStatus(ctx context.Context, e Execer, tenantID, approvalID, status string) error {
	_, err := e.Exec(ctx, `UPDATE chase_approvals SET status = $1 WHERE tenant_id = $2 AND id = $3`,
		status, tenantID, approvalID)
	return err
}

func SetApprovalFlowExecRef(ctx context.Context, e Execer, tenantID, approvalID, execRef string) error {
	_, err := e.Exec(ctx, `UPDATE chase_approvals SET flow_exec_ref = $1 WHERE tenant_id = $2 AND id = $3`,
		execRef, tenantID, approvalID)
	return err
}

// --- external actions/send receipts ---

func InsertExternalAction(ctx context.Context, e Execer, a domain.ExternalAction) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_external_actions
(id, tenant_id, approval_id, effect_id, provider, status, provider_ref, thread_id, evidence, updated_at, rfc822_message_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,now(),$10)
ON CONFLICT (id) DO NOTHING`,
		a.ID, a.TenantID, a.ApprovalID, a.EffectID, a.Provider, a.Status,
		a.ProviderRef, a.ThreadID, a.Evidence, a.RFC822MessageID)
	return err
}

func UpdateExternalAction(ctx context.Context, e Execer, tenantID, id, status, providerRef, threadID, evidence string) error {
	_, err := e.Exec(ctx, `
UPDATE chase_external_actions SET status=$3, provider_ref=$4, thread_id=$5,
 evidence=$6, updated_at=now() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status, providerRef, threadID, evidence)
	return err
}

func GetActionByApproval(ctx context.Context, q Queryer, tenantID, approvalID string) (*domain.ExternalAction, error) {
	var a domain.ExternalAction
	err := q.QueryRow(ctx, `
SELECT id, tenant_id, approval_id, effect_id, provider, status, provider_ref,
       thread_id, evidence, updated_at, rfc822_message_id
FROM chase_external_actions WHERE tenant_id = $1 AND approval_id = $2
ORDER BY updated_at DESC LIMIT 1`, tenantID, approvalID).Scan(
		&a.ID, &a.TenantID, &a.ApprovalID, &a.EffectID, &a.Provider,
		&a.Status, &a.ProviderRef, &a.ThreadID, &a.Evidence, &a.UpdatedAt, &a.RFC822MessageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func InsertSendReceipt(ctx context.Context, e Execer, id, tenantID, effectID, providerMessageID, threadID string, raw []byte) error {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	_, err := e.Exec(ctx, `
INSERT INTO chase_send_receipts (id, tenant_id, effect_id, provider_message_id, thread_id, raw_evidence)
VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (id) DO NOTHING`,
		id, tenantID, effectID, providerMessageID, threadID, raw)
	return err
}

func InsertNotification(ctx context.Context, e Execer, id, tenantID, kind, recipient, subject, status, providerID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_notifications (id, tenant_id, kind, recipient, subject, status, provider_id)
VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (id) DO NOTHING`,
		id, tenantID, kind, recipient, subject, status, providerID)
	return err
}

func InsertStripeEvent(ctx context.Context, e Execer, tenantID, eventID, eventType string) (bool, error) {
	n, err := e.Exec(ctx, `
INSERT INTO chase_stripe_events (tenant_id, event_id, event_type)
VALUES ($1,$2,$3) ON CONFLICT (tenant_id, event_id) DO NOTHING`, tenantID, eventID, eventType)
	return n == 1, err
}

func InsertResendEvent(ctx context.Context, e Execer, tenantID, eventID, eventType string) (bool, error) {
	n, err := e.Exec(ctx, `
INSERT INTO chase_resend_events (tenant_id, event_id, event_type)
VALUES ($1,$2,$3) ON CONFLICT (tenant_id, event_id) DO NOTHING`, tenantID, eventID, eventType)
	return n == 1, err
}

func AddAudit(ctx context.Context, e Execer, tenantID, actor, action, object string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = e.Exec(ctx, `
INSERT INTO chase_audit_records (tenant_id, actor, action, object, detail)
VALUES ($1,$2,$3,$4,$5)`, tenantID, actor, action, object, raw)
	return err
}

func GetLatestActionForInvoice(ctx context.Context, q Queryer, tenantID, invoiceID string) (*domain.ExternalAction, error) {
	var a domain.ExternalAction
	err := q.QueryRow(ctx, `
SELECT a.id, a.tenant_id, a.approval_id, a.effect_id, a.provider, a.status,
       a.provider_ref, a.thread_id, a.evidence, a.updated_at, a.rfc822_message_id
FROM chase_external_actions a
JOIN chase_approvals ap ON ap.tenant_id = a.tenant_id AND ap.id = a.approval_id
JOIN chase_proposals p ON p.tenant_id = ap.tenant_id AND p.id = ap.proposal_id
WHERE a.tenant_id = $1 AND p.invoice_id = $2
ORDER BY a.updated_at DESC LIMIT 1`, tenantID, invoiceID).Scan(
		&a.ID, &a.TenantID, &a.ApprovalID, &a.EffectID, &a.Provider,
		&a.Status, &a.ProviderRef, &a.ThreadID, &a.Evidence, &a.UpdatedAt, &a.RFC822MessageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func InsertEvidenceRef(ctx context.Context, e Execer, ref domain.EvidenceRef) error {
	return InsertEvidenceRefForRun(ctx, e, ref, "")
}

func InsertEvidenceRefForRun(ctx context.Context, e Execer, ref domain.EvidenceRef, runID string) error {
	_, err := e.Exec(ctx, `
INSERT INTO chase_evidence_refs
(id, tenant_id, document_id, box_file_id, box_version_id, content_hash, page, section, passage, verified, reason, run_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		ref.ID, ref.TenantID, ref.DocumentID, ref.BoxFileID, ref.BoxVersionID,
		ref.ContentHash, ref.Page, ref.Section, ref.Passage, ref.Verified, ref.Reason, runID)
	return err
}

const evidenceRefCols = `id, tenant_id, document_id, box_file_id, box_version_id,
content_hash, page, section, passage, verified, reason`

func scanEvidenceRef(row Row) (domain.EvidenceRef, error) {
	var r domain.EvidenceRef
	err := row.Scan(&r.ID, &r.TenantID, &r.DocumentID, &r.BoxFileID, &r.BoxVersionID,
		&r.ContentHash, &r.Page, &r.Section, &r.Passage, &r.Verified, &r.Reason)
	return r, err
}

func GetEvidenceRef(ctx context.Context, q Queryer, tenantID, id string) (domain.EvidenceRef, error) {
	r, err := scanEvidenceRef(q.QueryRow(ctx, `SELECT `+evidenceRefCols+`
FROM chase_evidence_refs WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.EvidenceRef{}, ErrNotFound
	}
	return r, err
}

func GetEvidenceRefs(ctx context.Context, q Queryer, tenantID string, ids []string) ([]domain.EvidenceRef, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT `+evidenceRefCols+`
FROM chase_evidence_refs WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EvidenceRef
	for rows.Next() {
		r, err := scanEvidenceRef(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListEvidenceRefsForRun returns all persisted evidence refs for one
// run, ordered by ID for determinism (stage-skip reuse reads these
// as the durable evidence stage result).
func ListEvidenceRefsForRun(ctx context.Context, q Queryer, tenantID, runID string) ([]domain.EvidenceRef, error) {
	rows, err := q.Query(ctx, `SELECT `+evidenceRefCols+`
FROM chase_evidence_refs WHERE tenant_id = $1 AND run_id = $2 ORDER BY id`, tenantID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EvidenceRef
	for rows.Next() {
		r, err := scanEvidenceRef(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func GetEvidenceRefsForRun(ctx context.Context, q Queryer, tenantID, runID string, ids []string) ([]domain.EvidenceRef, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT `+evidenceRefCols+`
FROM chase_evidence_refs WHERE tenant_id = $1 AND run_id = $2 AND id = ANY($3)`, tenantID, runID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.EvidenceRef
	for rows.Next() {
		r, err := scanEvidenceRef(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func InsertAuditRaw(ctx context.Context, e Execer, tenantID, actor, action, object string, detail string) error {
	if detail == "" {
		detail = "{}"
	}
	_, err := e.Exec(ctx, `
INSERT INTO chase_audit_records (tenant_id, actor, action, object, detail)
VALUES ($1,$2,$3,$4,$5::jsonb)`, tenantID, actor, action, object, detail)
	return err
}

func CountRows(ctx context.Context, q Queryer, table string, tenantID string) (int, error) {
	if table != "chase_approvals" && table != "chase_proposals" && table != "chase_external_actions" && table != "chase_audit_records" {
		return 0, fmt.Errorf("store: unsupported count table %q", table)
	}
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, err
}
