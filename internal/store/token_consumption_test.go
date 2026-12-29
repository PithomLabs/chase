package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConsumeServiceTokenInvocationIdempotentReplay(t *testing.T) {
	dsn := os.Getenv("TEST_CHASE_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_CHASE_DATABASE_URL unset: token consumption NOT RUN")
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
	dbName := "chase_tokenc_" + hex.EncodeToString(suffixBytes[:])
	t.Cleanup(func() {
		_, _ = maint.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
	})
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatal(err)
	}
	freshDSN := testDBDSN(t, dsn, dbName)
	policy, err := dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, freshDSN, policy); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `INSERT INTO chase_tenants (id, name, owner_email) VALUES ('tenant-tok', 'Tok', 'o@example.test')`); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(2 * time.Minute)
	args := []string{"tenant-tok", "jti-1", "run-1", "provider", "pinecone.query", "inv-1", "fp-1"}

	receipt, fresh, err := ConsumeServiceTokenInvocation(ctx, pool, args[0], args[1], args[2], args[3], args[4], args[5], args[6], exp)
	if err != nil || !fresh || receipt == "" {
		t.Fatalf("first consume: receipt=%q fresh=%v err=%v", receipt, fresh, err)
	}
	// Exact retry (lost response) returns the SAME receipt.
	receipt2, fresh2, err := ConsumeServiceTokenInvocation(ctx, pool, args[0], args[1], args[2], args[3], args[4], args[5], args[6], exp)
	if err != nil || fresh2 || receipt2 != receipt {
		t.Fatalf("exact retry: receipt=%q fresh=%v err=%v, want same receipt replay", receipt2, fresh2, err)
	}
	// Fingerprint mismatch, invocation mismatch, run mismatch, and
	// operation mismatch are all rejected (never a second receipt).
	for name, mut := range map[string][]string{
		"fingerprint": {"tenant-tok", "jti-1", "run-1", "provider", "pinecone.query", "inv-1", "fp-OTHER"},
		"invocation":  {"tenant-tok", "jti-1", "run-1", "provider", "pinecone.query", "inv-OTHER", "fp-1"},
		"run":         {"tenant-tok", "jti-1", "run-OTHER", "provider", "pinecone.query", "inv-1", "fp-1"},
		"operation":   {"tenant-tok", "jti-1", "run-1", "provider", "box.verify", "inv-1", "fp-1"},
	} {
		_, _, err := ConsumeServiceTokenInvocation(ctx, pool, mut[0], mut[1], mut[2], mut[3], mut[4], mut[5], mut[6], exp)
		if !errors.Is(err, ErrTokenInvocationMismatch) {
			t.Fatalf("%s mismatch: err=%v, want ErrTokenInvocationMismatch", name, err)
		}
	}
	// Concurrent duplicates of one invocation: exactly one fresh,
	// both succeed with the same receipt, no error.
	var wg sync.WaitGroup
	results := make([]string, 2)
	freshFlags := make([]bool, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], freshFlags[idx], errs[idx] = ConsumeServiceTokenInvocation(ctx, pool,
				"tenant-tok", "jti-concurrent", "run-1", "provider", "pinecone.query", "inv-c", "fp-c", exp)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0] == "" || results[0] != results[1] {
		t.Fatalf("concurrent: receipts=%v errs=%v", results, errs)
	}
	if freshFlags[0] == freshFlags[1] {
		t.Fatalf("concurrent: fresh flags both %v, want exactly one fresh", freshFlags)
	}
}
