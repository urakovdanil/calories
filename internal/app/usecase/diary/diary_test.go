package diary

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
	"calorie_tracker/internal/app/usecase/diary/mocks"
)

var errBoom = errors.New("boom")

func newUC(t *testing.T, st *mocks.IStore) *UseCase {
	t.Helper()
	uc, err := New(context.Background(), Settings{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	require.NoError(t, err)
	return uc
}

func day(date, weight string) diary.Entry {
	return diary.Entry{Date: date, Weight: weight, Calories: "2000", Protein: "150", Fat: "60", Carbs: "200",
		Steps: "10000", Training: "Кардио", Status: diary.Tracked}
}

func input(e diary.Entry) diary.EntryInput { return diary.EntryInput(e) }

func TestSave(t *testing.T) {
	t.Parallel()
	saved := day("2026-12-20", "100.5")
	after := diary.Snapshot{Entries: []diary.Entry{saved}, Version: 8}
	tests := []struct {
		name        string
		in          diary.EntryInput
		setup       func(st *mocks.IStore)
		want        diary.Snapshot
		wantUpdated bool
		wantErr     error
	}{
		{
			name: "saves the normalised entry and returns the reloaded diary",
			in:   input(day("2026-12-20", "100.50")),
			setup: func(st *mocks.IStore) {
				st.EXPECT().SaveEntry(mock.Anything, saved, int64(7)).Return(true, nil).Once()
				st.EXPECT().ListEntries(mock.Anything).Return(after, nil).Once()
			},
			want: after, wantUpdated: true,
		},
		{
			name:    "invalid input never reaches the store",
			in:      input(day("2026-12-20", "abc")),
			setup:   func(*mocks.IStore) {},
			wantErr: entity.ErrInvalidInput,
		},
		{
			name: "conflict",
			in:   input(saved),
			setup: func(st *mocks.IStore) {
				st.EXPECT().SaveEntry(mock.Anything, saved, int64(7)).Return(false, entity.ErrConflict).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "reload fails",
			in:   input(saved),
			setup: func(st *mocks.IStore) {
				st.EXPECT().SaveEntry(mock.Anything, saved, int64(7)).Return(false, nil).Once()
				st.EXPECT().ListEntries(mock.Anything).Return(diary.Snapshot{}, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := mocks.NewIStore(t)
			tt.setup(st)

			got, updated, err := newUC(t, st).Save(context.Background(), tt.in, 7)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantUpdated, updated)
		})
	}
}

func TestPreferences(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		stored diary.Preferences
		want   diary.Preferences
	}{
		{name: "valid order as stored",
			stored: diary.Preferences{MetricOrder: []string{"goal", "pfc", "tdee", "deficit", "macros", "training", "weight"}, Version: 3},
			want:   diary.Preferences{MetricOrder: []string{"goal", "pfc", "tdee", "deficit", "macros", "training", "weight"}, Version: 3}},
		{name: "broken order falls back to the default, keeping the version",
			stored: diary.Preferences{MetricOrder: []string{"weight"}, Version: 3},
			want:   diary.Preferences{MetricOrder: diary.MetricIDs, Version: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := mocks.NewIStore(t)
			st.EXPECT().GetPreferences(mock.Anything).Return(tt.stored, nil).Once()

			got, err := newUC(t, st).Preferences(context.Background())

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSavePreferences(t *testing.T) {
	t.Parallel()
	order := []string{"tdee", "weight", "deficit", "macros", "training", "goal", "pfc"}
	t.Run("saved", func(t *testing.T) {
		t.Parallel()
		st := mocks.NewIStore(t)
		st.EXPECT().SavePreferences(mock.Anything, order, int64(2)).Return(int64(3), nil).Once()

		got, err := newUC(t, st).SavePreferences(context.Background(), order, 2)

		require.NoError(t, err)
		require.Equal(t, diary.Preferences{MetricOrder: order, Version: 3}, got)
	})
	t.Run("invalid order never reaches the store", func(t *testing.T) {
		t.Parallel()

		_, err := newUC(t, mocks.NewIStore(t)).SavePreferences(context.Background(), []string{"weight"}, 2)

		require.ErrorIs(t, err, entity.ErrInvalidInput)
	})
	t.Run("conflict", func(t *testing.T) {
		t.Parallel()
		st := mocks.NewIStore(t)
		st.EXPECT().SavePreferences(mock.Anything, order, int64(2)).Return(int64(0), entity.ErrConflict).Once()

		_, err := newUC(t, st).SavePreferences(context.Background(), order, 2)

		require.ErrorIs(t, err, entity.ErrConflict)
	})
}

func TestImport(t *testing.T) {
	t.Parallel()
	a, b, c := day("2026-09-12", "121.2"), day("2026-09-13", "120.9"), day("2026-09-14", "121.1")
	tests := []struct {
		name    string
		stored  []diary.Entry
		file    []diary.Entry
		insert  []diary.Entry // nil: InsertEntries is not called
		want    ImportResult
		wantErr string
	}{
		{name: "empty database", file: []diary.Entry{a, b, c}, insert: []diary.Entry{a, b, c}, want: ImportResult{Inserted: 3}},
		{name: "rerun adds nothing", stored: []diary.Entry{c, b, a}, file: []diary.Entry{a, b, c}, want: ImportResult{Same: 3}},
		{name: "partial", stored: []diary.Entry{a}, file: []diary.Entry{a, b, c}, insert: []diary.Entry{b, c}, want: ImportResult{Inserted: 2, Same: 1}},
		{name: "different values stop everything", stored: []diary.Entry{day("2026-09-13", "99")}, file: []diary.Entry{a, b, c},
			wantErr: "conflict: stored with different values: 2026-09-13"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := mocks.NewIStore(t)
			st.EXPECT().ListEntries(mock.Anything).Return(diary.Snapshot{Entries: tt.stored, Version: 5}, nil).Once()
			if tt.insert != nil {
				st.EXPECT().InsertEntries(mock.Anything, tt.insert, int64(5)).Return(nil).Once()
			}

			got, err := newUC(t, st).Import(context.Background(), tt.file)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				require.ErrorIs(t, err, entity.ErrConflict)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
