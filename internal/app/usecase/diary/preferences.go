package diary

import (
	"context"
	"fmt"

	"calorie_tracker/internal/app/entity/diary"
)

// Preferences returns the tile order. A stored order that no longer holds
// every tile once falls back to the default, keeping its version, so the
// next save repairs it.
func (u *UseCase) Preferences(ctx context.Context) (diary.Preferences, error) {
	p, err := u.store.GetPreferences(ctx)
	if err != nil {
		return diary.Preferences{}, err
	}
	if diary.CheckMetricOrder(p.MetricOrder) != nil {
		u.log.Warn("stored metric order is invalid, serving the default", "order", p.MetricOrder)
		p.MetricOrder = append([]string(nil), diary.MetricIDs...)
	}
	return p, nil
}

// SavePreferences stores order if the preferences are still at version.
func (u *UseCase) SavePreferences(ctx context.Context, order []string, version int64) (diary.Preferences, error) {
	if err := diary.CheckMetricOrder(order); err != nil {
		return diary.Preferences{}, err
	}
	v, err := u.store.SavePreferences(ctx, order, version)
	if err != nil {
		return diary.Preferences{}, fmt.Errorf("save preferences: %w", err)
	}
	return diary.Preferences{MetricOrder: order, Version: v}, nil
}
