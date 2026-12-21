package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

// GetPreferences returns the saved tile order and its version.
func (s *Storage) GetPreferences(ctx context.Context) (diary.Preferences, error) {
	var out diary.Preferences
	err := s.withTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, qGetPreferences).Scan(&raw, &out.Version); err != nil {
			return fmt.Errorf("get preferences: %w", err)
		}
		if err := json.Unmarshal(raw, &out.MetricOrder); err != nil {
			return fmt.Errorf("get preferences: metric_order: %w", err)
		}
		return nil
	})
	return out, err
}

// SavePreferences stores the tile order if the preferences are still at
// version expected, and returns the new version. A moved version is
// entity.ErrConflict.
func (s *Storage) SavePreferences(ctx context.Context, order []string, expected int64) (int64, error) {
	raw, err := json.Marshal(order)
	if err != nil {
		return 0, err
	}
	var v int64
	err = s.withTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, qSavePreferences, string(raw), expected).Scan(&v)
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ErrConflict
		}
		if err != nil {
			return fmt.Errorf("save preferences: %w", err)
		}
		return nil
	})
	return v, err
}
