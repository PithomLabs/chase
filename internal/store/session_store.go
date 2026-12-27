package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/PithomLabs/miniapp-studio/t1/webauth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SessionStore implements t1/webauth.Store over PostgreSQL. Only SHA-256
// hashes of random bearer tokens are persisted.
type SessionStore struct {
	pool *pgxpool.Pool
}

func NewSessionStore(pool *pgxpool.Pool) *SessionStore {
	return &SessionStore{pool: pool}
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *SessionStore) Create(ctx context.Context, in webauth.SessionIn) (webauth.Session, string, error) {
	if in.Principal == "" || in.Tenant == "" || in.TTL <= 0 {
		return webauth.Session{}, "", errors.New("webauth: principal, tenant, and positive TTL required")
	}
	id, err := randomHex(16)
	if err != nil {
		return webauth.Session{}, "", err
	}
	token, err := randomHex(32)
	if err != nil {
		return webauth.Session{}, "", err
	}
	expires := time.Now().UTC().Add(in.TTL)
	values := in.Values
	if values == nil {
		values = map[string]string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return webauth.Session{}, "", err
	}
	if _, err := s.pool.Exec(ctx, `
INSERT INTO chase_sessions (token_hash, session_id, tenant_id, principal, values, expires_at)
VALUES ($1,$2,$3,$4,$5,$6)`,
		tokenHash(token), id, in.Tenant, in.Principal, raw, expires); err != nil {
		return webauth.Session{}, "", err
	}
	return webauth.Session{
		ID: id, Principal: in.Principal, Tenant: in.Tenant,
		Values: values, ExpiresAt: expires,
	}, token, nil
}

func (s *SessionStore) Validate(ctx context.Context, token string) (webauth.Session, error) {
	if token == "" {
		return webauth.Session{}, webauth.ErrInvalidSession
	}
	var out webauth.Session
	var values []byte
	err := s.pool.QueryRow(ctx, `
SELECT session_id, tenant_id, principal, values, expires_at
FROM chase_sessions WHERE token_hash = $1`, tokenHash(token)).Scan(
		&out.ID, &out.Tenant, &out.Principal, &values, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return webauth.Session{}, webauth.ErrInvalidSession
	}
	if err != nil {
		return webauth.Session{}, err
	}
	if !time.Now().UTC().Before(out.ExpiresAt) {
		_, _ = s.pool.Exec(ctx, `DELETE FROM chase_sessions WHERE token_hash = $1`, tokenHash(token))
		return webauth.Session{}, webauth.ErrInvalidSession
	}
	out.Values = map[string]string{}
	_ = json.Unmarshal(values, &out.Values)
	return out, nil
}

func (s *SessionStore) Revoke(ctx context.Context, token string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM chase_sessions WHERE token_hash = $1`, tokenHash(token))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return webauth.ErrInvalidSession
	}
	return nil
}

func (s *SessionStore) Rotate(ctx context.Context, token string) (webauth.Session, string, error) {
	sess, err := s.Validate(ctx, token)
	if err != nil {
		return webauth.Session{}, "", err
	}
	fresh, err := randomHex(32)
	if err != nil {
		return webauth.Session{}, "", err
	}
	raw, err := json.Marshal(sess.Values)
	if err != nil {
		return webauth.Session{}, "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return webauth.Session{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM chase_sessions WHERE token_hash = $1`, tokenHash(token)); err != nil {
		return webauth.Session{}, "", err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO chase_sessions (token_hash, session_id, tenant_id, principal, values, expires_at)
VALUES ($1,$2,$3,$4,$5,$6)`,
		tokenHash(fresh), sess.ID, sess.Tenant, sess.Principal, raw, sess.ExpiresAt); err != nil {
		return webauth.Session{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return webauth.Session{}, "", err
	}
	return sess, fresh, nil
}
