package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// VerifyRuntimeRole fails closed unless the runtime database role is a
// non-superuser, NOBYPASSRLS role that does not own CHASE tenant tables.
// Local disposable tests may opt out explicitly via local=true.
func VerifyRuntimeRole(ctx context.Context, pool *pgxpool.Pool, local bool) error {
	if local {
		return nil
	}
	var current string
	var super, bypass bool
	if err := pool.QueryRow(ctx, `
SELECT current_user, r.rolsuper, r.rolbypassrls
FROM pg_roles r WHERE r.rolname = current_user`).Scan(&current, &super, &bypass); err != nil {
		return fmt.Errorf("runtime role check: %w", err)
	}
	if super || bypass {
		return fmt.Errorf("runtime role %q is privileged (rolsuper=%v rolbypassrls=%v); use a NOBYPASSRLS application role for CHASE_DATABASE_URL", current, super, bypass)
	}
	var owned int
	if err := pool.QueryRow(ctx, `
SELECT count(*) FROM pg_tables
WHERE schemaname = current_schema()
  AND tablename LIKE 'chase_%'
  AND tableowner = current_user`).Scan(&owned); err != nil {
		return fmt.Errorf("runtime table-owner check: %w", err)
	}
	if owned > 0 {
		return fmt.Errorf("runtime role %q owns %d CHASE table(s); use a separate migration owner for CHASE_MIGRATION_DATABASE_URL", current, owned)
	}
	return nil
}
