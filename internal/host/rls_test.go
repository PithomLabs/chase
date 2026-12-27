package host

import (
	"context"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/store"
)

type rlsTableCase struct {
	table  string
	keyCol string
	keyVal string
	mutCol string
}

var rlsTables = []rlsTableCase{
	{"chase_tenants", "id", "rls-b", "name"},
	{"chase_memberships", "tenant_id", "rls-b", "role"},
	{"chase_clients", "id", "client-rls-b", "name"},
	{"chase_invoices", "id", "inv-rls-b", "number"},
	{"chase_documents", "id", "doc-rls-b", "title"},
	{"chase_governing_sows", "id", "sow-rls-b", "active"},
	{"chase_evidence_refs", "id", "ev-rls-b", "reason"},
	{"chase_gmail_connections", "tenant_id", "rls-b", "status"},
	{"chase_gmail_messages", "id", "gmsg-rls-b", "subject"},
	{"chase_agent_runs", "id", "run-rls-b", "status"},
	{"chase_agent_run_events", "run_id", "run-rls-b", "status"},
	{"chase_proposals", "id", "prop-rls-b", "status"},
	{"chase_approvals", "id", "appr-rls-b", "status"},
	{"chase_external_actions", "id", "act-rls-b", "status"},
	{"chase_send_receipts", "id", "rcpt-rls-b", "thread_id"},
	{"chase_notifications", "id", "ntf-rls-b", "status"},
	{"chase_stripe_events", "event_id", "evt-rls-b", "event_type"},
	{"chase_resend_events", "event_id", "svix-rls-b", "event_type"},
	{"chase_audit_records", "tenant_id", "rls-b", "action"},
	{"chase_stripe_customers", "tenant_id", "rls-b", "stripe_customer_id"},
	{"chase_stripe_checkouts", "session_id", "cs-rls-b", "status"},
	{"chase_entitlements", "tenant_id", "rls-b", "status"},
	{"chase_gmail_thread_bindings", "thread_id", "thread-rls-b", "binding_source"},
	{"chase_token_nonces", "jti", "jti-rls-b", "audience"},
	{"chase_gmail_send_attempts", "action_id", "act-rls-b", "detail"},
}

func seedRLSTenant(t *testing.T, pool *pgxpool.Pool, tenant string) {
	t.Helper()
	ctx := context.Background()
	if err := store.InTenantTx(ctx, pool, tenant, func(db store.DB) error {
		stmts := []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO chase_tenants (id,name,owner_email) VALUES ($1,$2,$3)`, []any{tenant, tenant + " Name", "owner@" + tenant + ".test"}},
			{`INSERT INTO chase_memberships (tenant_id,principal,role) VALUES ($1,$2,'owner')`, []any{tenant, "owner@" + tenant + ".test"}},
			{`INSERT INTO chase_clients (id,tenant_id,name,contact_email) VALUES ($1,$2,'Client','ap@example.test')`, []any{"client-" + tenant, tenant}},
			{`INSERT INTO chase_invoices (id,tenant_id,client_id,number,amount_minor,due_date,payment_state,collection_state,revision) VALUES ($1,$2,$3,'INV-1',1000,now(),'unpaid','disputed',1)`, []any{"inv-" + tenant, tenant, "client-" + tenant}},
			{`INSERT INTO chase_documents (id,tenant_id,client_id,relationship,title,box_folder_id,box_file_id,box_version_id,content_hash,verified,page_count) VALUES ($1,$2,$3,'governing_sow','SOW','root','f','v','h',true,1)`, []any{"doc-" + tenant, tenant, "client-" + tenant}},
			{`INSERT INTO chase_governing_sows (id,tenant_id,client_id,document_id,box_file_id,box_version_id,effective_from,active,verified) VALUES ($1,$2,$3,$4,'f','v',now(),true,true)`, []any{"sow-" + tenant, tenant, "client-" + tenant, "doc-" + tenant}},
			{`INSERT INTO chase_evidence_refs (id,tenant_id,document_id,box_file_id,box_version_id,content_hash,page,section,passage,verified,reason) VALUES ($1,$2,$3,'f','v','h',1,'S','passage',true,'r')`, []any{"ev-" + tenant, tenant, "doc-" + tenant}},
			{`INSERT INTO chase_gmail_connections (tenant_id,owner_email,encrypted_refresh_token,key_version,status) VALUES ($1,'owner@x.test','ct','v1','connected')`, []any{tenant}},
			{`INSERT INTO chase_gmail_messages (tenant_id,id,thread_id,from_addr,to_addr,subject,snippet,body_text,received_at,client_id,invoice_id) VALUES ($1,$2,'th','a@x.test','b@x.test','subj','snip','body',now(),$3,$4)`, []any{tenant, "gmsg-" + tenant, "client-" + tenant, "inv-" + tenant}},
			{`INSERT INTO chase_agent_runs (id,tenant_id,invoice_id,status,claimed_by,lease_until,revision) VALUES ($1,$2,$3,'completed','agent',now(),1)`, []any{"run-" + tenant, tenant, "inv-" + tenant}},
			{`INSERT INTO chase_agent_run_events (tenant_id,run_id,seq,step,status,detail) VALUES ($1,$2,1,'step','completed','d')`, []any{tenant, "run-" + tenant}},
			{`INSERT INTO chase_proposals (id,tenant_id,run_id,invoice_id,base_revision,client_email,subject,body,action,digest,status) VALUES ($1,$2,$3,$4,1,'a@x.test','subj','body','respond','digest','pending')`, []any{"prop-" + tenant, tenant, "run-" + tenant, "inv-" + tenant}},
			{`INSERT INTO chase_approvals (id,tenant_id,proposal_id,owner,action,recipient,subject,body_digest,payload_digest,invoice_revision,status,expires_at) VALUES ($1,$2,$3,'owner@x.test','respond','a@x.test','subj','bd','pd',1,'pending',now()+interval '1 hour')`, []any{"appr-" + tenant, tenant, "prop-" + tenant}},
			{`INSERT INTO chase_external_actions (id,tenant_id,approval_id,effect_id,provider,status) VALUES ($1,$2,$3,'','gmail','pending')`, []any{"act-" + tenant, tenant, "appr-" + tenant}},
			{`INSERT INTO chase_gmail_send_attempts (tenant_id,action_id,effect_id,outcome) VALUES ($1,$2,'eff-rls','provider_applied')`, []any{tenant, "act-" + tenant}},
			{`INSERT INTO chase_send_receipts (id,tenant_id,effect_id,provider_message_id,thread_id) VALUES ($1,$2,'eff','pm','th')`, []any{"rcpt-" + tenant, tenant}},
			{`INSERT INTO chase_notifications (id,tenant_id,kind,recipient,subject,status,provider_id) VALUES ($1,$2,'approval-needed','owner@x.test','subj','sent',$3)`, []any{"ntf-" + tenant, tenant, "pid-" + tenant}},
			{`INSERT INTO chase_stripe_events (tenant_id,event_id,event_type) VALUES ($1,$2,'checkout.session.completed')`, []any{tenant, "evt-" + tenant}},
			{`INSERT INTO chase_resend_events (tenant_id,event_id,event_type) VALUES ($1,$2,'email.delivered')`, []any{tenant, "svix-" + tenant}},
			{`INSERT INTO chase_audit_records (tenant_id,actor,action,object) VALUES ($1,'actor','action','obj')`, []any{tenant}},
			{`INSERT INTO chase_stripe_customers (tenant_id,stripe_customer_id) VALUES ($1,$2)`, []any{tenant, "cus-" + tenant}},
			{`INSERT INTO chase_stripe_checkouts (session_id,tenant_id,plan,price_id,customer_id,status) VALUES ($1,$2,'standard','price','cus-x','created')`, []any{"cs-" + tenant, tenant}},
			{`INSERT INTO chase_entitlements (tenant_id,plan,status,stripe_customer_id,stripe_subscription_id) VALUES ($1,'standard','active',$2,$3)`, []any{tenant, "cus-" + tenant, "sub-" + tenant}},
			{`INSERT INTO chase_gmail_thread_bindings (tenant_id,thread_id,client_id,invoice_id,binding_source,confirmed_by) VALUES ($1,$2,$3,$4,'config','')`, []any{tenant, "thread-" + tenant, "client-" + tenant, "inv-" + tenant}},
			{`INSERT INTO chase_token_nonces (tenant_id,jti,audience,operation,expires_at) VALUES ($1,$2,'chase-provider-worker','box.verify',now()+interval '1 hour')`, []any{tenant, "jti-" + tenant}},
		}
		for _, st := range stmts {
			if _, err := db.Exec(ctx, st.sql, st.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("seed RLS tenant %s: %v", tenant, err)
	}
}

func TestFullTenantRLSMatrix(t *testing.T) {
	gw := newGoldenWorld(t)
	h := gw.host
	ctx := context.Background()
	seedRLSTenant(t, h.Pool, "rls-a")
	seedRLSTenant(t, h.Pool, "rls-b")

	if _, err := h.Pool.Exec(ctx, `DO $$ BEGIN
IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='chase_rls_app') THEN
  CREATE ROLE chase_rls_app LOGIN PASSWORD 'chase_rls_app_pw' NOSUPERUSER NOBYPASSRLS;
END IF; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pool.Exec(ctx, `GRANT USAGE ON SCHEMA public TO chase_rls_app;
GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO chase_rls_app;
GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO chase_rls_app;`); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(h.Cfg.DatabaseURL)
	u.User = url.UserPassword("chase_rls_app", "chase_rls_app_pw")
	appPool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer appPool.Close()

	withTenant := func(tenant string, fn func(store.DB) error) error {
		tx, err := appPool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if tenant != "" {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
				return err
			}
		}
		return fn(store.FromPGTx(tx))
	}

	for _, tc := range rlsTables {
		t.Run(tc.table, func(t *testing.T) {
			// Tenant A sees exactly A's row.
			if err := withTenant("rls-a", func(db store.DB) error {
				var n int
				if err := db.QueryRow(ctx, `SELECT count(*) FROM `+tc.table).Scan(&n); err != nil {
					return err
				}
				if n != 1 {
					t.Errorf("tenant A count = %d, want 1", n)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Tenant B sees exactly B's row.
			if err := withTenant("rls-b", func(db store.DB) error {
				var n int
				if err := db.QueryRow(ctx, `SELECT count(*) FROM `+tc.table).Scan(&n); err != nil {
					return err
				}
				if n != 1 {
					t.Errorf("tenant B count = %d, want 1", n)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// No tenant GUC sees no rows.
			if err := withTenant("", func(db store.DB) error {
				var n int
				if err := db.QueryRow(ctx, `SELECT count(*) FROM `+tc.table).Scan(&n); err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("tenantless count = %d, want 0", n)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Tenant A cannot update or delete B's row.
			if err := withTenant("rls-a", func(db store.DB) error {
				n, err := db.Exec(ctx, `UPDATE `+tc.table+` SET `+tc.mutCol+` = `+tc.mutCol+` WHERE `+tc.keyCol+` = $1`, tc.keyVal)
				if err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("cross-tenant UPDATE affected %d rows", n)
				}
				n, err = db.Exec(ctx, `DELETE FROM `+tc.table+` WHERE `+tc.keyCol+` = $1`, tc.keyVal)
				if err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("cross-tenant DELETE affected %d rows", n)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}

	// Cross-tenant INSERT is refused by WITH CHECK.
	for _, stmt := range []string{
		`INSERT INTO chase_clients (id,tenant_id,name,contact_email) VALUES ('cross-a', 'rls-b', 'x', 'x@x.test')`,
		`INSERT INTO chase_audit_records (tenant_id,actor,action) VALUES ('rls-b','x','x')`,
	} {
		if err := withTenant("rls-a", func(db store.DB) error {
			_, err := db.Exec(ctx, stmt)
			return err
		}); err == nil {
			t.Fatalf("cross-tenant insert accepted: %s", stmt)
		}
	}

	// Composite tenant-consistent FKs refuse cross-tenant relationships even
	// while the inserting transaction is correctly scoped to tenant A.
	fkBad := []string{
		`INSERT INTO chase_invoices (id,tenant_id,client_id,number,amount_minor,due_date) VALUES ('xb-inv','rls-a','client-rls-b','X',1,now())`,
		`INSERT INTO chase_governing_sows (id,tenant_id,client_id,document_id,box_file_id,box_version_id,effective_from) VALUES ('xb-sow','rls-a','client-rls-a','doc-rls-b','f','v',now())`,
		`INSERT INTO chase_evidence_refs (id,tenant_id,document_id,box_file_id,box_version_id,page,passage) VALUES ('xb-ev','rls-a','doc-rls-b','f','v',1,'x')`,
		`INSERT INTO chase_agent_runs (id,tenant_id,invoice_id) VALUES ('xb-run','rls-a','inv-rls-b')`,
		`INSERT INTO chase_agent_run_events (tenant_id,run_id,seq,step) VALUES ('rls-a','run-rls-b',99,'x')`,
		`INSERT INTO chase_proposals (id,tenant_id,run_id,invoice_id,base_revision,client_email,subject,body,action) VALUES ('xb-prop','rls-a','run-rls-b','inv-rls-a',1,'a@x.test','s','b','a')`,
		`INSERT INTO chase_approvals (id,tenant_id,proposal_id,owner,action,recipient,subject,body_digest,payload_digest,invoice_revision,expires_at) VALUES ('xb-appr','rls-a','prop-rls-b','o','a','a@x.test','s','b','p',1,now())`,
		`INSERT INTO chase_external_actions (id,tenant_id,approval_id,effect_id,provider,status) VALUES ('xb-act','rls-a','appr-rls-b','','gmail','pending')`,
		`INSERT INTO chase_gmail_thread_bindings (tenant_id,thread_id,client_id,invoice_id) VALUES ('rls-a','xb-thread','client-rls-b','inv-rls-a')`,
		`INSERT INTO chase_gmail_send_attempts (tenant_id,action_id,effect_id,outcome) VALUES ('rls-a','act-rls-b','eff-xb','unknown')`,
	}
	for _, stmt := range fkBad {
		if err := withTenant("rls-a", func(db store.DB) error {
			_, err := db.Exec(ctx, stmt)
			return err
		}); err == nil {
			t.Fatalf("cross-tenant FK insert accepted: %s", stmt)
		}
	}
}
