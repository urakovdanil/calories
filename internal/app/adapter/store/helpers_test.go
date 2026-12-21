package store

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/adapter/store/mocks"
)

// scanInto returns a Scan implementation that copies vals into the destinations.
// Each value must have exactly the type of its destination.
func scanInto(vals ...any) func(dest ...any) error {
	return func(dest ...any) error {
		for i, d := range dest {
			reflect.ValueOf(d).Elem().Set(reflect.ValueOf(vals[i]))
		}
		return nil
	}
}

// matchN returns n mock.Anything matchers, for variadic expectations.
func matchN(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = mock.Anything
	}
	return out
}

// rowsOf returns a Rows mock yielding each row once, then ending cleanly.
func rowsOf(t *testing.T, rows ...[]any) *mocks.Rows {
	t.Helper()
	r := mocks.NewRows(t)
	for _, row := range rows {
		r.EXPECT().Next().Return(true).Once()
		r.EXPECT().Scan(matchN(len(row))...).RunAndReturn(scanInto(row...)).Once()
	}
	r.EXPECT().Next().Return(false).Once()
	r.EXPECT().Err().Return(nil).Once()
	r.EXPECT().Close().Return().Maybe()
	return r
}

// rowOf returns a QueryRow result that scans vals.
func rowOf(t *testing.T, vals ...any) *mocks.Row {
	t.Helper()
	r := mocks.NewRow(t)
	r.EXPECT().Scan(matchN(len(vals))...).RunAndReturn(scanInto(vals...)).Once()
	return r
}

// rowErr returns a QueryRow result whose Scan of n values fails with err.
func rowErr(t *testing.T, n int, err error) *mocks.Row {
	t.Helper()
	r := mocks.NewRow(t)
	r.EXPECT().Scan(matchN(n)...).Return(err).Once()
	return r
}

var (
	errBoom   = errors.New("boom")
	errUnique = &pgconn.PgError{Code: "23505"}
	inserted1 = pgconn.NewCommandTag("INSERT 0 1")
	inserted0 = pgconn.NewCommandTag("INSERT 0 0")
	setTag    = pgconn.NewCommandTag("SET")
)

// newStorage returns a Storage on a mocked database whose one transaction is
// tx, committed only when commit is set.
func newStorage(t *testing.T, tx *mocks.Tx, commit bool) *Storage {
	t.Helper()
	db := mocks.NewIDB(t)
	db.EXPECT().BeginTx(mock.Anything, mock.Anything).Return(tx, nil).Once()
	db.EXPECT().Wrap(mock.Anything).RunAndReturn(func(err error) error { return err }).Once()
	if commit {
		tx.EXPECT().Commit(mock.Anything).Return(nil).Once()
	}
	tx.EXPECT().Rollback(mock.Anything).Return(nil).Maybe() // pgx always defers it
	s, err := New(t.Context(), Settings{DB: db})
	require.NoError(t, err)
	return s
}

var _ pgx.Tx = (*mocks.Tx)(nil)

var pgxErrNoRows = pgx.ErrNoRows
