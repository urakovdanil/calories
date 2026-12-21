package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

// InsertEntries adds new dates in one transaction, if the diary is still at
// version expected. A moved version, or a date that already exists, is
// entity.ErrConflict and adds nothing.
func (s *Storage) InsertEntries(ctx context.Context, es []diary.Entry, expected int64) error {
	return s.withTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `set local statement_timeout = '30s'`); err != nil {
			return fmt.Errorf("statement timeout: %w", err)
		}
		if err := bumpVersion(ctx, tx, expected); err != nil {
			return err
		}
		for _, e := range es {
			if _, err := tx.Exec(ctx, qInsertEntry, entryArgs(e)...); err != nil {
				if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
					return entity.ErrConflict
				}
				return fmt.Errorf("insert entry %s: %w", e.Date, err)
			}
		}
		return nil
	})
}
