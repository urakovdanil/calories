// Package diary is the food and activity diary: listing and saving days,
// the tile order of the key metrics, the trainer's БЖУ programs, and the
// one-time import of the old statistics.md history.
package diary

import (
	"context"
	"errors"
	"log/slog"

	"calorie_tracker/internal/app/entity/diary"
)

type iStore interface {
	ListEntries(ctx context.Context) (diary.Snapshot, error)
	SaveEntry(ctx context.Context, e diary.Entry, expected int64) (bool, error)
	InsertEntries(ctx context.Context, es []diary.Entry, expected int64) error
	GetPreferences(ctx context.Context) (diary.Preferences, error)
	SavePreferences(ctx context.Context, order []string, expected int64) (int64, error)
	ListPrograms(ctx context.Context) (diary.Programs, error)
	CreateProgram(ctx context.Context, p diary.Program, expected int64) error
	DeleteProgram(ctx context.Context, startDate string, expected int64) error
}

// Settings configures a UseCase.
type Settings struct {
	Store iStore
	Log   *slog.Logger
}

// UseCase runs the diary's steps.
type UseCase struct {
	store iStore
	log   *slog.Logger
}

// New returns a UseCase.
func New(_ context.Context, s Settings) (*UseCase, error) {
	if s.Store == nil || s.Log == nil {
		return nil, errors.New("diary: Settings.Store and Log are required")
	}
	return &UseCase{store: s.Store, log: s.Log}, nil
}
