package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/PithomLabs/miniapp-studio/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const MigrationTable = "chase_schema_migrations"

// Migrate applies CHASE's application migrations through Miniapp Studio's
// bounded migration adapter. It requires a production/Neon policy or a local
// test policy supplied by the caller.
func Migrate(ctx context.Context, dsn string, pol dbenv.EndpointPolicy) error {
	return pgutil.MigrateFS(ctx, dsn, pol, "chase", migrationFS, "migrations", MigrationTable)
}

// AppliedMigrations returns the migration file names recorded as
// applied, derived unambiguously from the single (version, dirty)
// row golang-migrate maintains in chase_schema_migrations:
// version is the highest applied numeric prefix, so the applied
// set is every embedded migration file whose prefix is <= version.
// It fails closed on any ambiguity — dirty row, multiple rows,
// negative or beyond-chain version, duplicate/unparseable file
// prefixes — instead of guessing migration identities. A missing
// table means nothing has been applied.
func AppliedMigrations(ctx context.Context, dsn string) ([]string, error) {
	names, err := migrationNames()
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("applied migrations: connect: %w", err)
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, "SELECT version, dirty FROM "+MigrationTable)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
			return []string{}, nil
		}
		return nil, fmt.Errorf("applied migrations: read %s: %w", MigrationTable, err)
	}
	defer rows.Close()
	var versions []int64
	var dirty bool
	for rows.Next() {
		var v int64
		var d bool
		if err := rows.Scan(&v, &d); err != nil {
			return nil, fmt.Errorf("applied migrations: scan: %w", err)
		}
		versions = append(versions, v)
		dirty = dirty || d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("applied migrations: read %s: %w", MigrationTable, err)
	}
	if len(versions) == 0 {
		return []string{}, nil
	}
	if len(versions) > 1 {
		return nil, fmt.Errorf("applied migrations: %s holds %d rows, want at most one version row", MigrationTable, len(versions))
	}
	if dirty {
		return nil, fmt.Errorf("applied migrations: %s reports a dirty migration state", MigrationTable)
	}
	version := versions[0]
	if version < 0 {
		return nil, fmt.Errorf("applied migrations: negative version %d", version)
	}
	applied := []string{}
	maxPrefix := int64(-1)
	for _, n := range names {
		prefix, err := migrationPrefix(n)
		if err != nil {
			return nil, err
		}
		if prefix > maxPrefix {
			maxPrefix = prefix
		}
		if prefix <= version {
			applied = append(applied, n)
		}
	}
	if version > maxPrefix && version != 0 {
		return nil, fmt.Errorf("applied migrations: recorded version %d is beyond the embedded migration chain (max %d)", version, maxPrefix)
	}
	return applied, nil
}

func migrationPrefix(name string) (int64, error) {
	idx := strings.Index(name, "_")
	if idx <= 0 {
		return 0, fmt.Errorf("applied migrations: cannot parse numeric prefix of %q", name)
	}
	n, err := strconv.ParseInt(name[:idx], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("applied migrations: cannot parse numeric prefix of %q", name)
	}
	return n, nil
}

func migrationNames() ([]string, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	seen := map[int64]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".up.sql") {
			continue
		}
		prefix, err := migrationPrefix(e.Name())
		if err != nil {
			return nil, err
		}
		if prev, dup := seen[prefix]; dup {
			return nil, fmt.Errorf("applied migrations: duplicate migration prefix %d (%s, %s)", prefix, prev, e.Name())
		}
		seen[prefix] = e.Name()
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}

// InTenantTx runs app-owned SQL inside a tenant-armed transaction using
// Miniapp Studio's canonical tenant GUC helper.
func InTenantTx(ctx context.Context, pool *pgxpool.Pool, tenant string, fn func(DB) error) error {
	return pgutil.InTenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		return fn(FromPGTx(tx))
	})
}

// InTenantReadTx runs read-only work in a tenant-armed transaction. Framework
// handlers use sdk.Reader's already-scoped transaction instead.
func InTenantReadTx(ctx context.Context, pool *pgxpool.Pool, tenant string, fn func(DB) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant); err != nil {
		return err
	}
	if err := fn(FromPGTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
