// Package store keeps the diary in Postgres: every SQL statement of the
// service lives here. Each method runs in one transaction (withTx), and every
// error it returns has the password scrubbed.
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// iDB is the database the store needs: transactions and the password
// scrubbing of errors. The infrastructure client satisfies it.
type iDB interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
	Wrap(err error) error
}

// Settings configures a Storage.
type Settings struct {
	DB iDB
}

// Storage runs the service's queries.
type Storage struct {
	db iDB
}

// New returns a Storage on a migrated client.
func New(_ context.Context, s Settings) (*Storage, error) {
	if s.DB == nil {
		return nil, errors.New("store: Settings.DB is required")
	}
	return &Storage{db: s.DB}, nil
}

// withTx runs fn in one transaction with opts (rolled back on error, else
// committed) and returns its error scrubbed. Every method goes through it, so
// no error leaves this package with the password in it.
func (s *Storage) withTx(ctx context.Context, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	return s.db.Wrap(pgx.BeginTxFunc(ctx, s.db, opts, fn))
}

// readSnapshot is the isolation of reads that must see one version of
// several tables.
var readSnapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
