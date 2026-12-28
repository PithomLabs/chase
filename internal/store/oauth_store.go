package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrOAuthStateInvalid = errors.New("store: OAuth state invalid, expired, or replayed")

type OAuthStateRecord struct {
	StateHash    string
	Kind         string
	TenantID     string
	Principal    string
	BrowserHash  string
	Nonce        string
	CodeVerifier string
	RedirectURI  string
	ExpiresAt    time.Time
}

func HashOAuthToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func SaveOAuthState(ctx context.Context, pool *pgxpool.Pool, st OAuthStateRecord) error {
	if st.Kind != "oidc" && st.Kind != "gmail" && st.Kind != "gmail_sender" {
		return errors.New("store: invalid OAuth state kind")
	}
	if st.StateHash == "" || st.BrowserHash == "" {
		return errors.New("store: OAuth state hash and browser hash required")
	}
	_, err := pool.Exec(ctx, `
INSERT INTO chase_oauth_states
(state_hash, kind, tenant_id, principal, browser_hash, nonce, code_verifier, redirect_uri, expires_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		st.StateHash, st.Kind, st.TenantID, st.Principal, st.BrowserHash,
		st.Nonce, st.CodeVerifier, st.RedirectURI, st.ExpiresAt)
	return err
}

// ConsumeOAuthState atomically consumes a one-time state only when state,
// browser binding, kind, and expiry all match.
func ConsumeOAuthState(ctx context.Context, pool *pgxpool.Pool, rawState, rawBrowser, kind string) (OAuthStateRecord, error) {
	var out OAuthStateRecord
	err := pool.QueryRow(ctx, `
DELETE FROM chase_oauth_states
WHERE state_hash = $1 AND browser_hash = $2 AND kind = $3 AND expires_at > now()
RETURNING state_hash, kind, tenant_id, principal, browser_hash, nonce, code_verifier, redirect_uri, expires_at`,
		HashOAuthToken(rawState), HashOAuthToken(rawBrowser), kind).Scan(
		&out.StateHash, &out.Kind, &out.TenantID, &out.Principal,
		&out.BrowserHash, &out.Nonce, &out.CodeVerifier, &out.RedirectURI, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthStateRecord{}, ErrOAuthStateInvalid
	}
	return out, err
}

func PruneOAuthStates(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `DELETE FROM chase_oauth_states WHERE expires_at < now() OR used_at IS NOT NULL`)
	return err
}
