package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"testing"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/jackc/pgx/v5/pgxpool"
)

var liveSimIdent = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type liveSim struct {
	migDSN      string
	runtimeDSN  string
	runtimeRole string
}

// setupLiveSim creates a fresh database and a separate NOBYPASSRLS
// runtime role on the disposable test cluster, mirroring the
// Neon-provisioned live topology (migration owner DSN + runtime DSN).
func setupLiveSim(t *testing.T) liveSim {
	t.Helper()
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: PostgreSQL 18 live-like migrate NOT RUN")
	}
	ctx := context.Background()
	maint, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()

	var suffixBytes [4]byte
	if _, err := rand.Read(suffixBytes[:]); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(suffixBytes[:])
	dbName := "chase_live_sim_" + suffix
	runtimeRole := "chase_rt_" + suffix
	if !liveSimIdent.MatchString(dbName) || !liveSimIdent.MatchString(runtimeRole) {
		t.Fatalf("generated identifiers invalid: db=%q role=%q", dbName, runtimeRole)
	}
	t.Cleanup(func() {
		_, _ = maint.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
		_, _ = maint.Exec(ctx, fmt.Sprintf("DROP ROLE IF EXISTS %s", runtimeRole))
	})
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatalf("create sim database: %v", err)
	}
	simPWBytes := make([]byte, 16)
	if _, err := rand.Read(simPWBytes); err != nil {
		t.Fatal(err)
	}
	simPW := hex.EncodeToString(simPWBytes)
	if _, err := maint.Exec(ctx, fmt.Sprintf(
		"CREATE ROLE %s WITH LOGIN NOBYPASSRLS PASSWORD '%s'", runtimeRole, simPW)); err != nil {
		t.Fatalf("create runtime role: %v", err)
	}
	rewrite := func(user, pass string) string {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		if user != "" {
			u.User = url.UserPassword(user, pass)
		}
		u.Path = "/" + dbName
		return u.String()
	}
	return liveSim{
		migDSN:      rewrite("", ""),
		runtimeDSN:  rewrite(runtimeRole, simPW),
		runtimeRole: runtimeRole,
	}
}

func (s liveSim) migrateConfig(t *testing.T) Config {
	t.Helper()
	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	return Config{
		DatabaseURL:           s.runtimeDSN,
		MigrationDatabaseURL:  s.migDSN,
		LocalDB:               false,
		endpointPolicyForTest: &policy,
	}
}

func (s liveSim) assertPrerequisites(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	check, err := pgxpool.New(ctx, s.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var studioApp, member, audit, runtimeInsert bool
	if err := check.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='studio_app')`).Scan(&studioApp); err != nil {
		t.Fatal(err)
	}
	if err := check.QueryRow(ctx, `SELECT pg_has_role($1, 'studio_app', 'member')`, s.runtimeRole).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := check.QueryRow(ctx, `SELECT to_regclass('app.audit_events') IS NOT NULL`).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	if audit {
		if err := check.QueryRow(ctx, `SELECT has_table_privilege($1, 'app.audit_events', 'INSERT')`, s.runtimeRole).Scan(&runtimeInsert); err != nil {
			t.Fatal(err)
		}
	}
	if !studioApp || !member || !audit || !runtimeInsert {
		t.Fatalf("prerequisites missing after migrate: studio_app=%v runtime_member=%v audit_events=%v runtime_insert=%v",
			studioApp, member, audit, runtimeInsert)
	}
}

// TestLiveLikeMigrateEnsuresPrerequisites drives MigrateOnly in live mode
// (LocalDB=false, separate NOBYPASSRLS runtime role) against a fresh
// database and requires the framework prerequisites the broker/receipts
// chains depend on: the framework baseline (app.audit_events), the
// studio_app application role, and runtime-role membership in studio_app
// so the chains' grants to studio_app take effect for the runtime DSN.
// Regression test for the first live migrate failure: "precondition
// failed: studio_app missing" on a Neon-provisioned database.
func TestLiveLikeMigrateEnsuresPrerequisites(t *testing.T) {
	sim := setupLiveSim(t)
	if err := MigrateOnly(context.Background(), sim.migrateConfig(t)); err != nil {
		t.Fatalf("live-like MigrateOnly: %v", err)
	}
	sim.assertPrerequisites(t)
}

// TestLiveLikeMigrateAfterDirtyReceiptsReset rehearses the recovery for a
// receipts migration that failed and marked version 1 dirty after its
// transaction rolled back: the canonical reset is deleting the version
// row (empty table reads as NilVersion), not forcing version 0, which
// golang-migrate rejects with "no migration found for version 0".
func TestLiveLikeMigrateAfterDirtyReceiptsReset(t *testing.T) {
	sim := setupLiveSim(t)
	ctx := context.Background()
	maint, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()
	if _, err := maint.Exec(ctx, `CREATE TABLE receipts_schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := maint.Exec(ctx, `INSERT INTO receipts_schema_migrations (version, dirty) VALUES (1, true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := maint.Exec(ctx, `DELETE FROM receipts_schema_migrations`); err != nil {
		t.Fatal(err)
	}
	maint.Close()

	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("live-like MigrateOnly after dirty reset: %v", err)
	}
	sim.assertPrerequisites(t)
}

// TestMigrateOnlyOrdersFrameworkGrantsBeforeChase000012 proves the
// production migration ORDERING (not a hand-recreated sequence):
// Host.MigrateOnly — the same orchestration chase-provision migrate
// runs — establishes the framework grants table with FORCE RLS
// before chase migration 000012 executes. Phase 1 runs the full
// orchestration on a fresh database; phase 2 stages the production
// precondition (tenant + a deliberately revoked grant row existed
// before 000012 was deployed) by rewinding only the chase schema
// version to 11, then re-runs the same orchestration so 000012
// itself performs the seeding. The chase-only absent-table scope
// remains covered separately by store.Migrate tests.
func TestMigrateOnlyOrdersFrameworkGrantsBeforeChase000012(t *testing.T) {
	sim := setupLiveSim(t)
	ctx := context.Background()
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("phase1 MigrateOnly: %v", err)
	}
	maint, err := pgxpool.New(ctx, sim.migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer maint.Close()
	var rls, forceRLS bool
	if err := maint.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE relname='miniapp_effect_grants'`).Scan(&rls, &forceRLS); err != nil {
		t.Fatalf("grants table RLS state: %v", err)
	}
	if !rls || !forceRLS {
		t.Fatalf("miniapp_effect_grants RLS=%v FORCE=%v, want both true after MigrateOnly", rls, forceRLS)
	}
	var policies int
	if err := maint.QueryRow(ctx, `SELECT count(*) FROM pg_policies WHERE tablename='miniapp_effect_grants' AND policyname='tenant_isolation'`).Scan(&policies); err != nil {
		t.Fatal(err)
	}
	if policies != 1 {
		t.Fatalf("tenant_isolation policies = %d, want 1", policies)
	}
	var version int
	if err := maint.QueryRow(ctx, `SELECT version FROM chase_schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 12 {
		t.Fatalf("chase schema version after phase1 = %d, want 12", version)
	}
	// Production precondition staging: tenant exists, one deliberate
	// revocation exists. Rewind chase version so the SAME
	// orchestration re-executes 000012 against this state.
	if _, err := maint.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ('t-ord','G','o@example.test')`); err != nil {
		t.Fatal(err)
	}
	if _, err := maint.Exec(ctx, `INSERT INTO miniapp_effect_grants (tenant, subject, object, operation, version, revoked_at)
VALUES ('t-ord','chase-agent','op:chase.approval.flow.start','chase.proposal.submit',2,now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := maint.Exec(ctx, `UPDATE chase_schema_migrations SET version=11, dirty=false`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateOnly(ctx, sim.migrateConfig(t)); err != nil {
		t.Fatalf("phase2 MigrateOnly (000012): %v", err)
	}
	var persistVersion, flowVersion int
	var flowRevoked bool
	if err := maint.QueryRow(ctx, `SELECT version FROM miniapp_effect_grants WHERE tenant='t-ord' AND object='op:chase.agent.proposal.persist'`).Scan(&persistVersion); err != nil {
		t.Fatalf("persist grant seeded by orchestration: %v", err)
	}
	if err := maint.QueryRow(ctx, `SELECT version, revoked_at IS NOT NULL FROM miniapp_effect_grants WHERE tenant='t-ord' AND object='op:chase.approval.flow.start'`).Scan(&flowVersion, &flowRevoked); err != nil {
		t.Fatal(err)
	}
	if persistVersion != 1 {
		t.Fatalf("persist grant version = %d, want seeded v1", persistVersion)
	}
	if flowVersion != 2 || !flowRevoked {
		t.Fatalf("revoked grant after 000012 = v%d revoked=%v, want v2 preserved revoked", flowVersion, flowRevoked)
	}
	if err := maint.QueryRow(ctx, `SELECT version FROM chase_schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 12 {
		t.Fatalf("chase schema version after phase2 = %d, want 12", version)
	}
}
