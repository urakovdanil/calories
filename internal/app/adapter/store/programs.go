package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

// ListPrograms returns every program version, oldest first, and their
// version counter, both from one snapshot. A stored norm that is not exactly
// 7 days of 3 non-empty values is an error, never a partial norm.
func (s *Storage) ListPrograms(ctx context.Context) (diary.Programs, error) {
	var out diary.Programs
	err := s.withTx(ctx, readSnapshot, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, qListPrograms)
		if err != nil {
			return fmt.Errorf("list programs: %w", err)
		}
		defer rows.Close()
		out.List = []diary.Program{}
		for rows.Next() {
			var p diary.Program
			var raw []byte
			if err := rows.Scan(&p.StartDate, &raw); err != nil {
				return fmt.Errorf("list programs: %w", err)
			}
			if p.Days, err = decodeNorms(raw); err != nil {
				return fmt.Errorf("list programs: %s: %w", p.StartDate, err)
			}
			out.List = append(out.List, p)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("list programs: %w", err)
		}
		if err := tx.QueryRow(ctx, qProgramVersion).Scan(&out.Version); err != nil {
			return fmt.Errorf("program version: %w", err)
		}
		return nil
	})
	return out, err
}

// CreateProgram adds p if the programs are still at version expected. A
// moved version is entity.ErrConflict; a taken start date is
// entity.ErrAlreadyExists. Either way nothing changes, the version included.
func (s *Storage) CreateProgram(ctx context.Context, p diary.Program, expected int64) error {
	raw, err := json.Marshal(p.Days)
	if err != nil {
		return err
	}
	return s.withTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := bumpProgramVersion(ctx, tx, expected); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, qInsertProgram, p.StartDate, string(raw)); err != nil {
			if pe, ok := errors.AsType[*pgconn.PgError](err); ok && pe.Code == "23505" {
				return entity.ErrAlreadyExists
			}
			return fmt.Errorf("insert program: %w", err)
		}
		return nil
	})
}

// DeleteProgram removes the version starting on startDate, keeping a copy in
// program_history, if the programs are still at version expected. A moved
// version is entity.ErrConflict; no such version is entity.ErrNotFound.
// Either way nothing changes, the version included.
func (s *Storage) DeleteProgram(ctx context.Context, startDate string, expected int64) error {
	return s.withTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := bumpProgramVersion(ctx, tx, expected); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, qSaveProgramHistory, startDate); err != nil {
			return fmt.Errorf("save program history: %w", err)
		}
		tag, err := tx.Exec(ctx, qDeleteProgram, startDate)
		if err != nil {
			return fmt.Errorf("delete program: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return entity.ErrNotFound
		}
		return nil
	})
}

// bumpProgramVersion moves the programs' version on from expected, or fails
// with entity.ErrConflict when it is no longer expected.
func bumpProgramVersion(ctx context.Context, tx pgx.Tx, expected int64) error {
	var v int64
	err := tx.QueryRow(ctx, qBumpProgramVersion, expected).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.ErrConflict
	}
	if err != nil {
		return fmt.Errorf("bump program version: %w", err)
	}
	return nil
}

// decodeNorms reads a stored norms array strictly: exactly 7 days, only the
// three known keys, every value non-empty.
func decodeNorms(raw []byte) ([]diary.DayNorm, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var days []diary.DayNorm
	if err := dec.Decode(&days); err != nil {
		return nil, fmt.Errorf("norms: %w", err)
	}
	if len(days) != diary.WeekDays {
		return nil, fmt.Errorf("norms: %d days, want %d", len(days), diary.WeekDays)
	}
	for i, d := range days {
		if d.Protein == "" || d.Fat == "" || d.Carbs == "" {
			return nil, fmt.Errorf("norms: day %d has an empty value", i+1)
		}
	}
	return days, nil
}
