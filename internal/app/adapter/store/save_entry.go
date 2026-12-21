package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

// SaveEntry writes e over its date, keeping the previous version of that day
// in entry_history, if the diary is still at version expected. It reports
// whether the date existed. A moved version is entity.ErrConflict.
func (s *Storage) SaveEntry(ctx context.Context, e diary.Entry, expected int64) (bool, error) {
	var updated bool
	err := s.withTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := bumpVersion(ctx, tx, expected); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, qSaveHistory, e.Date)
		if err != nil {
			return fmt.Errorf("save history: %w", err)
		}
		updated = tag.RowsAffected() == 1
		if _, err := tx.Exec(ctx, qUpsertEntry, entryArgs(e)...); err != nil {
			return fmt.Errorf("save entry: %w", err)
		}
		return nil
	})
	return updated, err
}

// bumpVersion moves the diary version on from expected, or fails with
// entity.ErrConflict when it is no longer expected.
func bumpVersion(ctx context.Context, tx pgx.Tx, expected int64) error {
	var v int64
	err := tx.QueryRow(ctx, qBumpVersion, expected).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("bump version: %w", err)
	}
	return nil
}

func entryArgs(e diary.Entry) []any {
	return []any{e.Date, e.Weight, e.Calories, e.Protein, e.Fat, e.Carbs, e.Steps, e.Training, string(e.Status)}
}
