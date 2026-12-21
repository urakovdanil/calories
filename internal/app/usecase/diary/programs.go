package diary

import (
	"context"
	"fmt"

	"calorie_tracker/internal/app/entity/diary"
)

// Programs returns every program version, oldest first, with their version.
func (u *UseCase) Programs(ctx context.Context) (diary.Programs, error) {
	return u.store.ListPrograms(ctx)
}

// CreateProgram checks in and adds it if the programs are still at version,
// then returns every version after the write. A broken rule is
// entity.ErrInvalidInput, a moved version entity.ErrConflict, a taken start
// date entity.ErrAlreadyExists.
func (u *UseCase) CreateProgram(ctx context.Context, in diary.ProgramInput, version int64) (diary.Programs, error) {
	p, err := diary.NewProgram(in)
	if err != nil {
		return diary.Programs{}, err
	}
	if err := u.store.CreateProgram(ctx, p, version); err != nil {
		return diary.Programs{}, fmt.Errorf("create program %s: %w", p.StartDate, err)
	}
	return u.reloadPrograms(ctx, "created program "+p.StartDate)
}

// DeleteProgram removes the version starting on startDate if the programs
// are still at version, then returns every version after the write. A bad
// date is entity.ErrInvalidInput, a moved version entity.ErrConflict, no such
// version entity.ErrNotFound.
func (u *UseCase) DeleteProgram(ctx context.Context, startDate string, version int64) (diary.Programs, error) {
	if err := diary.CheckDate(startDate); err != nil {
		return diary.Programs{}, err
	}
	if err := u.store.DeleteProgram(ctx, startDate, version); err != nil {
		return diary.Programs{}, fmt.Errorf("delete program %s: %w", startDate, err)
	}
	return u.reloadPrograms(ctx, "deleted program "+startDate)
}

func (u *UseCase) reloadPrograms(ctx context.Context, done string) (diary.Programs, error) {
	ps, err := u.store.ListPrograms(ctx)
	if err != nil {
		return diary.Programs{}, fmt.Errorf("%s, reload failed: %w", done, err)
	}
	return ps, nil
}
