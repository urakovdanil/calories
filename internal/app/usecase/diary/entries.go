package diary

import (
	"context"
	"fmt"

	"calorie_tracker/internal/app/entity/diary"
)

// List returns the whole diary, newest date first, with its version.
func (u *UseCase) List(ctx context.Context) (diary.Snapshot, error) {
	return u.store.ListEntries(ctx)
}

// Save checks in and writes it over its date if the diary is still at
// version. It returns the diary after the write and whether the date
// existed. A broken rule is entity.ErrInvalidInput; a moved version is
// entity.ErrConflict.
func (u *UseCase) Save(ctx context.Context, in diary.EntryInput, version int64) (diary.Snapshot, bool, error) {
	e, err := diary.NewEntry(in)
	if err != nil {
		return diary.Snapshot{}, false, err
	}
	updated, err := u.store.SaveEntry(ctx, e, version)
	if err != nil {
		return diary.Snapshot{}, false, fmt.Errorf("save %s: %w", e.Date, err)
	}
	snap, err := u.store.ListEntries(ctx)
	if err != nil {
		return diary.Snapshot{}, false, fmt.Errorf("saved %s, reload failed: %w", e.Date, err)
	}
	return snap, updated, nil
}
