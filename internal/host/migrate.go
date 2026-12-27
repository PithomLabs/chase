package host

import (
	"context"
	"fmt"
	"strings"

	"github.com/PithomLabs/miniapp-studio/dbenv"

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
