package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	rtfx "github.com/PithomLabs/miniapp-studio/runtime/fx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration 000012 must seed proposal-op grants under the REAL
// framework RLS policy (miniapp_effect_grants, FORCE RLS) without
// disturbing pre-existing grant state: active rows keep version,
// revoked rows stay revoked, tenants only receive their own rows,
// the down migration refuses (forward-only), and a chase-only
// database without the framework table applies as a no-op.
func TestProposalOpGrantsMigration000012(t *testing.T) {
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: proposal grants migration NOT RUN")
	}
	ctx := context.Background()
	maint, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()
	newDB := func(prefix string) (string, string) {
		var suffixBytes [3]byte
		if _, err := rand.Read(suffixBytes[:]); err != nil {
			t.Fatal(err)
		}
		dbName := prefix + hex.EncodeToString(suffixBytes[:])
		t.Cleanup(func() {
			_, _ = maint.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
		})
		if _, err := maint.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
			t.Fatal(err)
		}
		return dbName, testDBDSN(t, dsn, dbName)
	}

	// --- Absent-table (chase-only) database: full chain applies, 000012 no-ops.
	_, chaseOnlyDSN := newDB("chase_grantsonly_")
	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, chaseOnlyDSN, policy); err != nil {
		t.Fatalf("chase-only migrate (000012 absent-table no-op): %v", err)
	}

	// --- Framework-present database under real RLS.
	_, freshDSN := newDB("chase_grants_")
	if err := Migrate(ctx, freshDSN, policy); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Apply the real framework grants migrations (create + tenancy + RLS).
	fxFS := rtfx.MigrationFiles()
	entries, err := fxFS.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	var fxFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			fxFiles = append(fxFiles, e.Name())
		}
	}
	sort.Strings(fxFiles)
	for _, name := range fxFiles {
		raw, err := fxFS.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("fx migration %s: %v", name, err)
		}
	}
	// Tenants + pre-existing grants (superuser setup bypasses RLS).
	for _, tenant := range []string{"t-a", "t-b"} {
		if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ($1, 'G', 'o@example.test')`, tenant); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO miniapp_effect_grants (tenant, subject, object, operation, version, revoked_at) VALUES
		('t-a','chase-agent','op:chase.agent.proposal.persist','chase.proposal.submit',3,NULL),
		('t-a','chase-agent','op:chase.approval.flow.start','chase.proposal.submit',2,now())`); err != nil {
		t.Fatal(err)
	}
	// Migration runs as the table-owner role. Production's migration
	// role (chase_migration_owner) carries rolbypassrls=t (verified
	// live against pg_roles), so the test role mirrors it; a separate
	// non-bypass probe role proves the FORCE RLS policy itself.
	// Passwords are per-test random (never literals, never logged).
	var pwBytes [16]byte
	if _, err := rand.Read(pwBytes[:]); err != nil {
		t.Fatal(err)
	}
	migPW := hex.EncodeToString(pwBytes[:])
	if _, err := rand.Read(pwBytes[:]); err != nil {
		t.Fatal(err)
	}
	probePW := hex.EncodeToString(pwBytes[:])
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE ROLE migowner LOGIN PASSWORD '%s' BYPASSRLS`, migPW)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE miniapp_effect_grants OWNER TO migowner`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `GRANT SELECT ON chase_tenants TO migowner`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE ROLE rlsprobe LOGIN PASSWORD '%s'`, probePW)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `GRANT SELECT ON miniapp_effect_grants TO rlsprobe`); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("migowner", migPW)
	migPool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer migPool.Close()
	upSQL, err := migrationFS.ReadFile("migrations/000012_proposal_op_grants.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migPool.Exec(ctx, string(upSQL)); err != nil {
		t.Fatalf("000012 up as table owner under FORCE RLS: %v", err)
	}
	// Assertions as superuser (sees all rows).
	type grantRow struct {
		version int
		revoked bool
	}
	load := func(tenant, object string) grantRow {
		var r grantRow
		var revokedAt *string
		if err := pool.QueryRow(ctx, `SELECT version, revoked_at::text FROM miniapp_effect_grants WHERE tenant=$1 AND subject='chase-agent' AND object=$2 AND operation='chase.proposal.submit'`, tenant, object).Scan(&r.version, &revokedAt); err != nil {
			t.Fatalf("load %s/%s: %v", tenant, object, err)
		}
		r.revoked = revokedAt != nil
		return r
	}
	if got := load("t-a", "op:chase.agent.proposal.persist"); got.version != 3 || got.revoked {
		t.Fatalf("t-a persist pre-existing active = %+v, want v3 active preserved", got)
	}
	if got := load("t-a", "op:chase.approval.flow.start"); got.version != 2 || !got.revoked {
		t.Fatalf("t-a flow-start pre-existing revoked = %+v, want v2 revoked preserved (no silent un-revoke)", got)
	}
	for _, obj := range []string{"op:chase.agent.proposal.persist", "op:chase.approval.flow.start"} {
		if got := load("t-b", obj); got.version != 1 || got.revoked {
			t.Fatalf("t-b %s = %+v, want freshly seeded v1 active", obj, got)
		}
	}
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_effect_grants`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 4 {
		t.Fatalf("grant rows = %d, want exactly 4 (2 preserved + 2 seeded for t-b)", total)
	}
	// RLS proof as the non-bypass probe role: without tenant GUC
	// nothing is visible; with t-a GUC only t-a rows.
	probeURL := *u
	probeURL.User = url.UserPassword("rlsprobe", probePW)
	probePool, err := pgxpool.New(ctx, probeURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer probePool.Close()
	var visible int
	if err := probePool.QueryRow(ctx, `SELECT count(*) FROM miniapp_effect_grants`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("rlsprobe without tenant GUC saw %d grants, want 0 (FORCE RLS)", visible)
	}
	conn, err := probePool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', 't-a', false)`); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM miniapp_effect_grants`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 2 {
		t.Fatalf("rlsprobe with t-a GUC saw %d grants, want exactly t-a's 2", visible)
	}
	// Down is forward-only: refuses and preserves all rows.
	downSQL, err := migrationFS.ReadFile("migrations/000012_proposal_op_grants.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(downSQL)); err == nil || !strings.Contains(err.Error(), "forward-only") {
		t.Fatalf("000012 down err = %v, want forward-only refusal", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM miniapp_effect_grants`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 4 {
		t.Fatalf("grant rows after refused down = %d, want 4 preserved", total)
	}
}
