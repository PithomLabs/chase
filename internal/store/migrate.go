package store

import (
	"context"
	"embed"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/PithomLabs/miniapp-studio/pgutil"
	"github.com/jackc/pgx/v5"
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
