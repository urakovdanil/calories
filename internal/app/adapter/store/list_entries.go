package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"calorie_tracker/internal/app/entity/diary"
)

// ListEntries returns the whole diary, newest date first, and its version,
// both from one snapshot.
func (s *Storage) ListEntries(ctx context.Context) (diary.Snapshot, error) {
	var out diary.Snapshot
	err := s.withTx(ctx, readSnapshot, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, qListEntries)
		if err != nil {
			return fmt.Errorf("list entries: %w", err)
		}
		defer rows.Close()
		out.Entries = []diary.Entry{}
		for rows.Next() {
			var e diary.Entry
			var status string
			if err := rows.Scan(&e.Date, &e.Weight, &e.Calories, &e.Protein, &e.Fat, &e.Carbs, &e.Steps, &e.Training, &status); err != nil {
				return fmt.Errorf("list entries: %w", err)
			}
			e.Status = diary.NutritionStatus(status)
			out.Entries = append(out.Entries, e)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("list entries: %w", err)
		}
		if err := tx.QueryRow(ctx, qDataVersion).Scan(&out.Version); err != nil {
			return fmt.Errorf("data version: %w", err)
		}
		return nil
	})
	return out, err
}
