package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrTokenInvocationMismatch means the token was already consumed
// for a different logical invocation (operation, run, invocation
// key, or request fingerprint) than the retry presented.
var ErrTokenInvocationMismatch = errors.New("store: service token already consumed for a different invocation")

// ConsumeServiceTokenInvocation records the first consumption of a
// Core-issued token for one immutable logical invocation and
// returns its durable receipt. An exact retry (same tenant, JTI,
// audience, operation, run, invocation key, and fingerprint)
// returns the SAME receipt with fresh=false, making lost-response
// retries safe; any binding mismatch is ErrTokenInvocationMismatch.
// One token authorizes exactly one invocation.
func ConsumeServiceTokenInvocation(ctx context.Context, pool *pgxpool.Pool, tenant, jti, runID, audience, operation, invocationKey, fingerprint string, expiresAt time.Time) (receiptID string, fresh bool, err error) {
	if tenant == "" || jti == "" || audience == "" || operation == "" || invocationKey == "" || fingerprint == "" || expiresAt.IsZero() {
		return "", false, errors.New("store: tenant, jti, audience, operation, invocation key, fingerprint, and expiry required")
	}
	var receiptBytes [16]byte
	if _, err := rand.Read(receiptBytes[:]); err != nil {
		return "", false, fmt.Errorf("store: receipt id: %w", err)
	}
	candidate := hex.EncodeToString(receiptBytes[:])
	err = InTenantTx(ctx, pool, tenant, func(db DB) error {
		var inserted string
		err := db.QueryRow(ctx, `
INSERT INTO chase_service_token_consumptions
  (tenant_id, jti, invocation_key, audience, operation, run_id, request_fingerprint, receipt_id, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (tenant_id, jti) DO NOTHING
RETURNING receipt_id`, tenant, jti, invocationKey, audience, operation, runID, fingerprint, candidate, expiresAt.UTC()).Scan(&inserted)
		if err == nil {
			receiptID, fresh = inserted, true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var storedKey, storedFingerprint, storedAudience, storedOperation, storedRun, storedReceipt string
		err = db.QueryRow(ctx, `
SELECT invocation_key, request_fingerprint, audience, operation, run_id, receipt_id
FROM chase_service_token_consumptions WHERE tenant_id = $1 AND jti = $2`,
			tenant, jti).Scan(&storedKey, &storedFingerprint, &storedAudience, &storedOperation, &storedRun, &storedReceipt)
		if err != nil {
			return err
		}
		if storedKey != invocationKey || storedFingerprint != fingerprint ||
			storedAudience != audience || storedOperation != operation || storedRun != runID {
			return ErrTokenInvocationMismatch
		}
		receiptID, fresh = storedReceipt, false
		return nil
	})
	if err != nil {
		return "", false, err
	}
	return receiptID, fresh, nil
}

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

// DeleteExpiredTokenConsumptions removes expired consumption rows.
// Called periodically by the host sweep, NOT on the consume hot path
// (a DELETE round-trip per consume dominated cross-region latency;
// JTIs are never reused, so expired rows are inert until swept).
func DeleteExpiredTokenConsumptions(ctx context.Context, e Execer) error {
	if _, err := e.Exec(ctx, `DELETE FROM chase_service_token_consumptions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := e.Exec(ctx, `DELETE FROM chase_token_nonces WHERE expires_at < now()`)
	return err
}
