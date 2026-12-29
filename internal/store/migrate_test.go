package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/jackc/pgx/v5/pgxpool"

	"net/url"
)

// testDBDSN rewrites the database name in a postgres URL DSN.
func testDBDSN(t *testing.T, dsn, dbName string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + dbName
	return u.String()
}

func TestAppliedMigrationsLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: AppliedMigrations NOT RUN")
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
	dbName := "chase_applied_" + hex.EncodeToString(suffixBytes[:])
	t.Cleanup(func() {
		_, _ = maint.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
	})
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatal(err)
	}
	freshDSN := testDBDSN(t, dsn, dbName)

	// Missing table: nothing applied, no error.
	applied, err := AppliedMigrations(ctx, freshDSN)
	if err != nil || len(applied) != 0 {
		t.Fatalf("fresh DB applied = %v, %v; want empty", applied, err)
	}

	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, freshDSN, policy); err != nil {
		t.Fatal(err)
	}
	applied, err = AppliedMigrations(ctx, freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	all, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(all) {
		t.Fatalf("after Migrate applied = %d files, want full chain %d (%v)", len(applied), len(all), applied)
	}
	if applied[len(applied)-1] != all[len(all)-1] {
		t.Fatalf("last applied = %q, want chain head %q", applied[len(applied)-1], all[len(all)-1])
	}
	for i, name := range applied {
		wantPrefix := fmt.Sprintf("%06d_", i+1)
		if !strings.HasPrefix(name, wantPrefix) {
			t.Fatalf("applied[%d] = %q, want prefix %s (contiguous chain)", i, name, wantPrefix)
		}
	}

	// Dirty state must fail closed, never guess identities.
	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE "+MigrationTable+" SET dirty = true"); err != nil {
		pool.Close()
		t.Fatal(err)
	}
	pool.Close()
	if _, err := AppliedMigrations(ctx, freshDSN); err == nil || !strings.Contains(err.Error(), "dirty") {
		t.Fatalf("dirty state err = %v, want dirty-state rejection", err)
	}
}
