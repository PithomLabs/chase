package host

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PithomLabs/miniapp-studio/broker"

	"github.com/pithomlabs/chase/internal/app"
	"github.com/pithomlabs/chase/internal/providers"
	"github.com/pithomlabs/chase/internal/store"
)

// LiveDocumentSeed is a real Box-verified source document registered in Neon.
type LiveDocumentSeed struct {
	ID           string
	Title        string
	Relationship string
	BoxFolderID  string
	BoxFileID    string
	BoxVersionID string
	ContentHash  string
	PageCount    int
}

// LiveSeedInput registers the demo tenant, Acme invoice/client, four real Box
// document references, API grants, and Gmail capability budget. It never
// inserts synthetic Gmail messages or Box identifiers.
type LiveSeedInput struct {
	TenantID          string
	OwnerEmail        string
	BoxRootID         string
	PineconeNamespace string
	Documents         []LiveDocumentSeed
}

// SeedLive is the non-local seeding path. Synthetic Gmail rows are never
// inserted; correspondence must arrive through real Gmail OAuth sync.
func (h *Host) SeedLive(ctx context.Context, in LiveSeedInput) error {
	if h == nil || h.Pool == nil {
		return fmt.Errorf("live seed requires database host")
	}
	if h.Cfg.LocalDB {
		return fmt.Errorf("SeedLive refuses local fixture database; use SeedDemo for local fixtures")
	}
	if strings.TrimSpace(in.TenantID) == "" || strings.TrimSpace(in.OwnerEmail) == "" ||
		strings.TrimSpace(in.BoxRootID) == "" || strings.TrimSpace(in.PineconeNamespace) == "" {
		return fmt.Errorf("live seed requires tenant, owner email, Box root, and Pinecone namespace")
	}
	if len(in.Documents) != 4 {
		return fmt.Errorf("live seed requires exactly four verified Box documents, got %d", len(in.Documents))
	}
	byRel := map[string]LiveDocumentSeed{}
	for _, d := range in.Documents {
		if strings.TrimSpace(d.ID) == "" || strings.TrimSpace(d.Relationship) == "" ||
			strings.TrimSpace(d.BoxFileID) == "" || strings.TrimSpace(d.BoxVersionID) == "" ||
			strings.TrimSpace(d.ContentHash) == "" || d.PageCount < 1 {
			return fmt.Errorf("live seed document %q incomplete", d.ID)
		}
		byRel[d.Relationship] = d
	}
	sow, okSow := byRel["governing_sow"]
	_, okRate := byRel["rate_card"]
	_, okInv := byRel["invoice"]
	_, okDel := byRel["delivery_acceptance"]
	if !okSow || !okRate || !okInv || !okDel {
		return fmt.Errorf("live seed requires governing_sow, rate_card, invoice, and delivery_acceptance documents")
	}
	tenant := in.TenantID
	owner := in.OwnerEmail
	if err := store.InTenantTx(ctx, h.Pool, tenant, func(db store.DB) error {
		if _, err := db.Exec(ctx, `
INSERT INTO chase_tenants (id, name, owner_email, box_root_id, pinecone_namespace)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name, owner_email = EXCLUDED.owner_email,
  box_root_id = EXCLUDED.box_root_id, pinecone_namespace = EXCLUDED.pinecone_namespace`,
			tenant, "Acme Studio Tenant", owner, in.BoxRootID, in.PineconeNamespace); err != nil {
			return fmt.Errorf("seed tenant: %w", err)
		}
		// Preserve an already-bound Google subject; never overwrite it here.
		if _, err := db.Exec(ctx, `
INSERT INTO chase_memberships (tenant_id, principal, role) VALUES ($1,$2,'owner')
ON CONFLICT (tenant_id, principal) DO UPDATE SET role = EXCLUDED.role`, tenant, owner); err != nil {
			return fmt.Errorf("seed membership: %w", err)
		}
		if _, err := db.Exec(ctx, `
INSERT INTO chase_clients (id, tenant_id, name, contact_email) VALUES ($1,$2,$3,$4)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, contact_email = EXCLUDED.contact_email`,
			DemoClientID, tenant, "Acme Studio", "billing@acme.test"); err != nil {
			return fmt.Errorf("seed client: %w", err)
		}
		due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
		if _, err := db.Exec(ctx, `
INSERT INTO chase_invoices
(id, tenant_id, client_id, number, amount_minor, currency, due_date, payment_state, collection_state, revision)
VALUES ($1,$2,$3,'INV-001',600000,'USD',$4,'unpaid','disputed',1)
ON CONFLICT (id) DO NOTHING`, DemoInvoiceID, tenant, DemoClientID, due); err != nil {
			return fmt.Errorf("seed invoice: %w", err)
		}
		for _, d := range in.Documents {
			if _, err := db.Exec(ctx, `
INSERT INTO chase_documents
(id, tenant_id, client_id, relationship, title, box_folder_id, box_file_id, box_version_id, content_hash, verified, page_count)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,TRUE,$10)
ON CONFLICT (id) DO UPDATE SET
  relationship = EXCLUDED.relationship, title = EXCLUDED.title,
  box_folder_id = EXCLUDED.box_folder_id, box_file_id = EXCLUDED.box_file_id,
  box_version_id = EXCLUDED.box_version_id, content_hash = EXCLUDED.content_hash,
  verified = TRUE, page_count = EXCLUDED.page_count`,
				d.ID, tenant, DemoClientID, d.Relationship, d.Title,
				d.BoxFolderID, d.BoxFileID, d.BoxVersionID, d.ContentHash, d.PageCount); err != nil {
				return fmt.Errorf("seed document %s: %w", d.ID, err)
			}
		}
		if _, err := db.Exec(ctx, `
INSERT INTO chase_governing_sows
(id, tenant_id, client_id, document_id, box_file_id, box_version_id, effective_from, effective_to, active, verified)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,TRUE)
ON CONFLICT (id) DO UPDATE SET
  document_id = EXCLUDED.document_id, box_file_id = EXCLUDED.box_file_id,
  box_version_id = EXCLUDED.box_version_id, effective_from = EXCLUDED.effective_from,
  effective_to = EXCLUDED.effective_to, active = TRUE, verified = TRUE`,
			"sow-acme-001", tenant, DemoClientID, sow.ID, sow.BoxFileID, sow.BoxVersionID,
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)); err != nil {
			return fmt.Errorf("seed SOW: %w", err)
		}
		return nil
	}); err != nil {
		return err
	}
	if h.Grants == nil {
		return fmt.Errorf("live seed requires wired grant store")
	}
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
