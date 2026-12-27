package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConsumeCoreTokenNonce durably records one Core-issued token JTI. It returns
// true only for the first consumption of that (tenant, jti) pair. The check and
// insert are one atomic statement, so replay protection survives restarts and
// multiple Core instances.
func ConsumeCoreTokenNonce(ctx context.Context, pool *pgxpool.Pool, tenant, jti, audience, operation string, expiresAt time.Time) (bool, error) {
	if tenant == "" || jti == "" || audience == "" || operation == "" || expiresAt.IsZero() {
		return false, errors.New("store: tenant, jti, audience, operation, and expiry required")
	}
	var fresh bool
	err := InTenantTx(ctx, pool, tenant, func(db DB) error {
		if _, err := db.Exec(ctx, `DELETE FROM chase_token_nonces WHERE expires_at < now()`); err != nil {
			return err
		}
		n, err := db.Exec(ctx, `
INSERT INTO chase_token_nonces (tenant_id, jti, audience, operation, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, jti, operation) DO NOTHING`, tenant, jti, audience, operation, expiresAt.UTC())
		if err != nil {
			return err
		}
		fresh = n == 1
		return nil
	})
	return fresh, err
}
