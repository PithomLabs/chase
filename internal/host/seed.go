package host

import (
	"context"
	"fmt"
	"time"

	"github.com/PithomLabs/miniapp-studio/broker"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/benchmark"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

const (
	DemoTenantID       = "tenant-acme-demo"
	DemoClientID       = "client-acme"
	DemoInvoiceID      = "inv-acme-001"
	DemoOwnerPrincipal = "chase-agent"
)

// SeedDemo inserts the scenario's tenant, client, invoice, document
// records, governing SOW metadata (when the scenario declares one),
// synthetic correspondence, grants, and the broker budget row required
// by the governed host. It is idempotent and refuses non-local
// databases: local fixture rows must never pose as provider records
// in a real deployment. All business values derive from the loaded
// scenario; nothing Acme-specific is recovered from hidden fixtures.
func (h *Host) SeedDemo(ctx context.Context, scenario *benchmark.Scenario) error {
	if !h.Cfg.LocalDB {
		return fmt.Errorf("SeedDemo is a local fixture only; refusing to insert synthetic Gmail/Box/SOW rows into a non-local database")
	}
	if scenario == nil {
		return fmt.Errorf("SeedDemo requires a loaded benchmark scenario")
	}
	c := scenario.Case
	tenant := c.TenantID
	owner := h.Cfg.OwnerEmail
	tenantName := c.TenantName
	if tenantName == "" {
		tenantName = c.ClientName + " Demo Tenant"
	}
	due, err := time.Parse("2006-01-02", c.DueDate)
	if err != nil {
		return fmt.Errorf("seed scenario due_date: %w", err)
	}
	docs := scenario.Documents
	msgs := scenario.GmailMessages()
	boxRoot := tenant
	if len(docs) > 0 && docs[0].BoxFolderID != "" {
		boxRoot = docs[0].BoxFolderID
	}
	if err := store.InTenantTx(ctx, h.Pool, tenant, func(db store.DB) error {
		if _, err := db.Exec(ctx, `
INSERT INTO chase_tenants (id, name, owner_email, box_root_id, pinecone_namespace)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name, owner_email = EXCLUDED.owner_email,
  box_root_id = EXCLUDED.box_root_id, pinecone_namespace = EXCLUDED.pinecone_namespace`,
			tenant, tenantName, owner, boxRoot, tenant); err != nil {
			return fmt.Errorf("seed tenant: %w", err)
		}
		if _, err := db.Exec(ctx, `
INSERT INTO chase_memberships (tenant_id, principal, role) VALUES ($1,$2,'owner')
ON CONFLICT (tenant_id, principal) DO UPDATE SET role = EXCLUDED.role`, tenant, owner); err != nil {
			return fmt.Errorf("seed membership: %w", err)
		}
		if _, err := db.Exec(ctx, `
INSERT INTO chase_clients (id, tenant_id, name, contact_email) VALUES ($1,$2,$3,$4)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, contact_email = EXCLUDED.contact_email`,
			c.ClientID, tenant, c.ClientName, c.ClientContact); err != nil {
			return fmt.Errorf("seed client: %w", err)
		}
		clientSender := c.ClientContact
		for _, m := range scenario.Messages {
			if m.SenderRole == "client" && m.From != "" {
				clientSender = m.From
				break
			}
		}
		if err := store.UpsertGmailConnectionByRole(ctx, db, tenant, store.GmailRoleClient, owner, clientSender, "sub-client-fixture", "ct-client-fixture", "v1"); err != nil {
			return fmt.Errorf("seed client sender connection: %w", err)
		}
		if _, err := db.Exec(ctx, `
INSERT INTO chase_invoices
(id, tenant_id, client_id, number, amount_minor, currency, due_date, payment_state, collection_state, revision)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,1)
ON CONFLICT (id) DO NOTHING`, c.InvoiceID, tenant, c.ClientID, c.InvoiceNumber, c.AmountMinor, c.Currency, due, c.PaymentState, c.CollectionState); err != nil {
			return fmt.Errorf("seed invoice: %w", err)
		}
		for _, d := range docs {
			if _, err := db.Exec(ctx, `
INSERT INTO chase_documents
(id, tenant_id, client_id, relationship, title, box_folder_id, box_file_id, box_version_id, content_hash, verified, page_count)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,TRUE,$10)
ON CONFLICT (id) DO UPDATE SET
  relationship = EXCLUDED.relationship, title = EXCLUDED.title,
  box_folder_id = EXCLUDED.box_folder_id, box_file_id = EXCLUDED.box_file_id,
  box_version_id = EXCLUDED.box_version_id, content_hash = EXCLUDED.content_hash,
  verified = TRUE, page_count = EXCLUDED.page_count`,
				d.ID, tenant, c.ClientID, d.Relationship, d.Title,
				d.BoxFolderID, d.BoxFileID, d.BoxVersionID, d.ContentHash(), len(d.Pages)); err != nil {
				return fmt.Errorf("seed document %s: %w", d.ID, err)
			}
		}
		for _, d := range docs {
			if d.Relationship != "governing_sow" {
				continue
			}
			// Insert the governing row iff the loader-verified scenario
			// declares governing_sow_id. No ID is ever synthesized:
			// absence of a governing agreement is explicit in the
			// scenario, and the pipeline abstains on missing evidence.
			sowRowID := scenario.GoverningSOWID
			if sowRowID == "" {
				break
			}
			if _, err := db.Exec(ctx, `
INSERT INTO chase_governing_sows
(id, tenant_id, client_id, document_id, box_file_id, box_version_id, effective_from, effective_to, active, verified)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,TRUE)
ON CONFLICT (id) DO UPDATE SET
  document_id = EXCLUDED.document_id, box_file_id = EXCLUDED.box_file_id,
  box_version_id = EXCLUDED.box_version_id, effective_from = EXCLUDED.effective_from,
  effective_to = EXCLUDED.effective_to, active = TRUE, verified = TRUE`,
				sowRowID, tenant, c.ClientID, d.ID, d.BoxFileID, d.BoxVersionID,
				time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)); err != nil {
				return fmt.Errorf("seed SOW: %w", err)
			}
			break
		}
		byThread := map[string][]providers.GmailMessage{}
		var demoIDs []string
		for _, m := range msgs {
			at := m.ReceivedAt
			if _, err := db.Exec(ctx, `
INSERT INTO chase_gmail_messages
(tenant_id, id, thread_id, from_addr, to_addr, subject, snippet, body_text, received_at, client_id, invoice_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'','')
ON CONFLICT (tenant_id, id) DO NOTHING`,
				tenant, m.ID, m.ThreadID, m.From, m.To, m.Subject, m.Snippet, m.Body, at); err != nil {
				return fmt.Errorf("seed gmail %s: %w", m.ID, err)
			}
			demoIDs = append(demoIDs, m.ID)
			byThread[m.ThreadID] = append(byThread[m.ThreadID], providers.GmailMessage{
				ID: m.ID, ThreadID: m.ThreadID, From: m.From, To: m.To,
				Subject: m.Subject, Snippet: m.Snippet, Body: m.Body, ReceivedAt: at,
			})
		}
		candidates, err := store.ListCaseCandidates(ctx, db, tenant)
		if err != nil {
			return err
		}
		unbound := map[string]bool{}
		for threadID, threadMsgs := range byThread {
			b, berr := store.GetGmailThreadBinding(ctx, db, tenant, threadID)
			if berr != nil {
				return berr
			}
			if b == nil {
				if cand, ok := h.matchCaseThread(threadMsgs, candidates); ok {
					now := time.Now().UTC()
					b = &store.GmailThreadBinding{
						TenantID: tenant, ThreadID: threadID,
						ClientID: cand.ClientID, InvoiceID: cand.InvoiceID,
						BindingSource: "config", ConfirmedAt: &now,
					}
				}
			}
			if b == nil {
				unbound[threadID] = true
				continue
			}
			if berr := store.BindGmailThread(ctx, db, *b); berr != nil {
				return berr
			}
		}
		var clearIDs []string
		for _, id := range demoIDs {
			for _, m := range msgs {
				if m.ID == id && unbound[m.ThreadID] {
					clearIDs = append(clearIDs, id)
				}
			}
		}
		if len(clearIDs) > 0 {
			if _, err := db.Exec(ctx, `UPDATE chase_gmail_messages SET client_id='', invoice_id=''
WHERE tenant_id=$1 AND id = ANY($2)`, tenant, clearIDs); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	// API v3 grants for the Owner UI operations.
	grants := []struct {
		principal, op, perm string
	}{
		{owner, app.OpDashboardGet, app.PermDashboard},
		{owner, app.OpProposalGet, app.PermDashboard},
		{owner, app.OpRunRequest, app.PermRunRequest},
		{owner, app.OpApprovalDecide, app.PermApprovalDecide},
		{owner, app.OpEscalate, app.PermEscalate},
		{owner, app.OpGmailSendFlow, app.PermGmailSend},
		{owner, app.OpGmailSendFlow, app.PermApprovalDecide},
		{owner, app.OpStripeCheckout, app.PermStripeCheckout},
		{owner, app.OpGmailSync, app.PermGmailSync},
		{owner, app.OpGmailBindThread, app.PermGmailBind},
		{DemoOwnerPrincipal, app.OpProposalSubmit, app.PermProposalSubmit},
		{DemoOwnerPrincipal, app.OpProposalPersist, app.PermProposalSubmit},
		{DemoOwnerPrincipal, app.OpApprovalFlowStart, app.PermProposalSubmit},
		{DemoOwnerPrincipal, app.OpGmailSendFlow, "start"},
		{DemoOwnerPrincipal, app.OpGmailSendFlow, app.PermGmailSend},
		{DemoOwnerPrincipal, app.OpGmailSendFlow, app.PermApprovalDecide},
	}
	for _, g := range grants {
		if err := h.Grants.Grant(ctx, tenant, g.principal, "op:"+g.op, g.perm); err != nil {
			return fmt.Errorf("seed grant %s/%s: %w", g.principal, g.op, err)
		}
	}
	if err := broker.SetBudget(ctx, h.Pool, tenant, providers.CapabilityEmailDelivery, 100000); err != nil {
		return fmt.Errorf("seed gmail budget: %w", err)
	}
	return nil
}
