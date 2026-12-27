// Package store contains CHASE's PostgreSQL schema, migrations, and
// repository operations.
package store

import (
	"context"

	"github.com/PithomLabs/miniapp-studio/sdk"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Row and Rows mirror sdk's narrow database types so one repository can run
// under both API v3 transaction-scoped handles and host-owned pgx transactions.
type Row interface {
	Scan(dest ...any) error
}

type Rows interface {
	Close()
	Err() error
	Next() bool
	Scan(dest ...any) error
}

type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
}

type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
}

type DB interface {
	Queryer
	Execer
}

type pgConn interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type pgDB struct{ q pgConn }

func (p pgDB) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	rows, err := p.q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
func (p pgDB) QueryRow(ctx context.Context, sql string, args ...any) Row {
	return p.q.QueryRow(ctx, sql, args...)
}
func (p pgDB) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := p.q.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// FromPG exposes a pgx pool or transaction through the narrow DB interface.
func FromPG(q pgConn) DB { return pgDB{q: q} }

func FromPGPool(pool *pgxpool.Pool) DB { return FromPG(pool) }
func FromPGTx(tx pgx.Tx) DB            { return FromPG(tx) }

type sdkRead struct{ db sdk.ReadOnlyDB }

func (s sdkRead) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
func (s sdkRead) QueryRow(ctx context.Context, sql string, args ...any) Row {
	return s.db.QueryRow(ctx, sql, args...)
}

type sdkWrite struct{ db sdk.TransactionDB }

func (s sdkWrite) Query(ctx context.Context, sql string, args ...any) (Rows, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
func (s sdkWrite) QueryRow(ctx context.Context, sql string, args ...any) Row {
	return s.db.QueryRow(ctx, sql, args...)
}
func (s sdkWrite) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	return s.db.Exec(ctx, sql, args...)
}

// FromSDKRead adapts an API v3 Query/read transaction handle.
func FromSDKRead(db sdk.ReadOnlyDB) Queryer { return sdkRead{db: db} }

// FromSDKWrite adapts an API v3 Command/Tx transaction handle.
func FromSDKWrite(db sdk.TransactionDB) DB { return sdkWrite{db: db} }
