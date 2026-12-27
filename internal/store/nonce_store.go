package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConsumeComponentNonce records a one-time component request nonce. It returns
// true only when the nonce was fresh.
func ConsumeComponentNonce(ctx context.Context, pool *pgxpool.Pool, component, nonce string, expiresAt time.Time) (bool, error) {
	if component == "" || nonce == "" {
		return false, nil
	}
	_, _ = pool.Exec(ctx, `DELETE FROM chase_component_nonces WHERE expires_at < now()`)
	tag, err := pool.Exec(ctx, `
INSERT INTO chase_component_nonces (component, nonce, expires_at)
VALUES ($1, $2, $3) ON CONFLICT (component, nonce) DO NOTHING`,
		component, nonce, expiresAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
