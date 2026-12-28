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
	if _, err := maint.Exec(ctx, fmt.Sprintf(
		"CREATE ROLE %s WITH LOGIN NOBYPASSRLS PASSWORD 'live-sim-test-pw'", runtimeRole)); err != nil {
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
		runtimeDSN:  rewrite(runtimeRole, "live-sim-test-pw"),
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
