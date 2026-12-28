package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/PithomLabs/miniapp-studio/dbenv"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pithomlabs/chase/internal/store"
)

// MigrateOnly applies framework/runtime/River/broker/CHASE migrations using the
// migration-owner DSN and never starts the HTTP server or runtime services.
func MigrateOnly(ctx context.Context, cfg Config) error {
	migrationURL := strings.TrimSpace(cfg.MigrationDatabaseURL)
	if migrationURL == "" {
		if cfg.LocalDB {
			migrationURL = strings.TrimSpace(cfg.DatabaseURL)
		}
	}
	if migrationURL == "" {
		return fmt.Errorf("CHASE_MIGRATION_DATABASE_URL required")
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return fmt.Errorf("CHASE_DATABASE_URL required for runtime role verification context")
	}
	if !cfg.LocalDB && strings.TrimSpace(cfg.MigrationDatabaseURL) == strings.TrimSpace(cfg.DatabaseURL) {
		return fmt.Errorf("CHASE_DATABASE_URL and CHASE_MIGRATION_DATABASE_URL must be separate roles/DSNs outside local mode")
	}
	var policy dbenv.EndpointPolicy
	var err error
	if cfg.endpointPolicyForTest != nil {
		policy = *cfg.endpointPolicyForTest
	} else if cfg.LocalDB {
		policy, err = dbenv.LocalTestPolicy("127.0.0.1", "localhost")
	} else {
		policy, err = dbenv.PolicyFromEnv()
	}
	if err != nil {
		return fmt.Errorf("database endpoint policy: %w", err)
	}
	pool, err := dbenv.Pool(ctx, migrationURL, policy)
	if err != nil {
		return fmt.Errorf("open migration pool: %w", err)
	}
	defer pool.Close()
	h := &Host{Cfg: cfg, Pool: pool, MigrationPool: pool}
	if err := h.migrate(ctx, policy, pool, migrationURL); err != nil {
		return err
	}
	// Verify the runtime role is non-privileged once the schema exists, when a
	// separate runtime DSN is configured.
	if cfg.DatabaseURL != migrationURL {
		runtimePool, rerr := dbenv.Pool(ctx, cfg.DatabaseURL, policy)
		if rerr != nil {
			return fmt.Errorf("open runtime pool for role check: %w", rerr)
		}
		defer runtimePool.Close()
		if rerr := store.VerifyRuntimeRole(ctx, runtimePool, cfg.LocalDB); rerr != nil {
			return rerr
		}
	}
	return nil
}

var runtimeRoleIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ensureMigratePrerequisites establishes the harness-owned prerequisites
// the broker/receipts migration chains require before they run: the
// framework baseline (app.audit_events) and the studio_app application
// role. Both operations are idempotent (baseline tolerates no-change;
// role creation is create-only), so they run in every migrate mode, not
// only local. Outside local mode the runtime DSN connects as CHASE's own
// runtime role rather than studio_app, so membership in studio_app is
// granted to it; the framework chains grant privileges TO studio_app,
// which only take effect for the runtime role through membership.
func (h *Host) ensureMigratePrerequisites(ctx context.Context, migrationPool *pgxpool.Pool, migrationURL string, policy dbenv.EndpointPolicy) error {
	moduleDir, err := dbenv.FrameworkModuleDir(ctx, ".")
	if err != nil {
		return fmt.Errorf("framework module dir: %w", err)
	}
	if err := dbenv.ApplyFrameworkBaseline(ctx, migrationURL, moduleDir, policy); err != nil {
		return fmt.Errorf("framework baseline: %w", err)
	}
	if err := dbenv.EnsureLiveRole(ctx, migrationPool); err != nil {
		return fmt.Errorf("studio_app role: %w", err)
	}
	if h.Cfg.LocalDB {
		return nil
	}
	migrCfg, err := pgconn.ParseConfig(h.Cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("runtime database URL: %w", err)
	}
	runtimeRole := strings.TrimSpace(migrCfg.User)
	if runtimeRole == "" || runtimeRole == "studio_app" {
		return nil
	}
	if !runtimeRoleIdent.MatchString(runtimeRole) {
		return fmt.Errorf("runtime database role %q is not a plain identifier", runtimeRole)
	}
	if _, err := migrationPool.Exec(ctx, fmt.Sprintf("GRANT studio_app TO %s", runtimeRole)); err != nil {
		return fmt.Errorf("grant studio_app membership to runtime role: %w", err)
	}
	return nil
}
