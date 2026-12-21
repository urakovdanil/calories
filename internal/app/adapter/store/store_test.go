package store

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/adapter/store/mocks"
	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

var tracked = diary.Entry{Date: "2026-12-20", Weight: "100.5", Calories: "2000", Protein: "150", Fat: "60", Carbs: "200",
	Steps: "10000", Training: "Кардио", Status: diary.Tracked}

var trackedArgs = []any{"2026-12-20", "100.5", "2000", "150", "60", "200", "10000", "Кардио", "tracked"}

func TestListEntries(t *testing.T) {
	t.Parallel()
	tx := mocks.NewTx(t)
	tx.EXPECT().Query(mock.Anything, qListEntries).Return(rowsOf(t,
		[]any{"2026-12-20", "100.5", "2000", "150", "60", "200", "10000", "Кардио", "tracked"},
		[]any{"2026-12-19", "101", "", "", "", "", "9000", "Без тренировки", "missing"},
	), nil).Once()
	tx.EXPECT().QueryRow(mock.Anything, qDataVersion).Return(rowOf(t, int64(4))).Once()

	got, err := newStorage(t, tx, true).ListEntries(t.Context())

	require.NoError(t, err)
	require.Equal(t, diary.Snapshot{Version: 4, Entries: []diary.Entry{tracked,
		{Date: "2026-12-19", Weight: "101", Steps: "9000", Training: "Без тренировки", Status: diary.Missing}}}, got)
}

func TestSaveEntry(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		setup       func(t *testing.T, tx *mocks.Tx)
		commit      bool
		wantUpdated bool
		wantErr     error
	}{
		{
			name: "overwrites a day, keeping its history",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qSaveHistory, "2026-12-20").Return(inserted1, nil).Once()
				tx.EXPECT().Exec(mock.Anything, qUpsertEntry, trackedArgs...).Return(inserted1, nil).Once()
			},
			commit: true, wantUpdated: true,
		},
		{
			name: "a new day has no history",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qSaveHistory, "2026-12-20").Return(inserted0, nil).Once()
				tx.EXPECT().Exec(mock.Anything, qUpsertEntry, trackedArgs...).Return(inserted1, nil).Once()
			},
			commit: true,
		},
		{
			name: "a moved version is a conflict and writes nothing",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpVersion, int64(3)).Return(rowErr(t, 1, pgxErrNoRows)).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "a failed upsert rolls back",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qSaveHistory, "2026-12-20").Return(inserted1, nil).Once()
				tx.EXPECT().Exec(mock.Anything, qUpsertEntry, trackedArgs...).Return(inserted0, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tx := mocks.NewTx(t)
			tt.setup(t, tx)

			updated, err := newStorage(t, tx, tt.commit).SaveEntry(t.Context(), tracked, 3)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantUpdated, updated)
		})
	}
}

func TestInsertEntriesDuplicateIsConflict(t *testing.T) {
	t.Parallel()
	tx := mocks.NewTx(t)
	tx.EXPECT().Exec(mock.Anything, "set local statement_timeout = '30s'").Return(setTag, nil).Once()
	tx.EXPECT().QueryRow(mock.Anything, qBumpVersion, int64(0)).Return(rowOf(t, int64(1))).Once()
	tx.EXPECT().Exec(mock.Anything, qInsertEntry, trackedArgs...).Return(inserted0, errUnique).Once()

	err := newStorage(t, tx, false).InsertEntries(t.Context(), []diary.Entry{tracked}, 0)

	require.ErrorIs(t, err, entity.ErrConflict)
}

func TestPreferencesStore(t *testing.T) {
	t.Parallel()
	t.Run("get", func(t *testing.T) {
		t.Parallel()
		tx := mocks.NewTx(t)
		tx.EXPECT().QueryRow(mock.Anything, qGetPreferences).Return(rowOf(t, []byte(`["goal","weight"]`), int64(2))).Once()

		got, err := newStorage(t, tx, true).GetPreferences(t.Context())

		require.NoError(t, err)
		require.Equal(t, diary.Preferences{MetricOrder: []string{"goal", "weight"}, Version: 2}, got)
	})
	t.Run("save", func(t *testing.T) {
		t.Parallel()
		tx := mocks.NewTx(t)
		tx.EXPECT().QueryRow(mock.Anything, qSavePreferences, `["goal","weight"]`, int64(2)).Return(rowOf(t, int64(3))).Once()

		v, err := newStorage(t, tx, true).SavePreferences(t.Context(), []string{"goal", "weight"}, 2)

		require.NoError(t, err)
		require.Equal(t, int64(3), v)
	})
	t.Run("save conflict", func(t *testing.T) {
		t.Parallel()
		tx := mocks.NewTx(t)
		tx.EXPECT().QueryRow(mock.Anything, qSavePreferences, `["goal"]`, int64(2)).Return(rowErr(t, 1, pgxErrNoRows)).Once()

		_, err := newStorage(t, tx, false).SavePreferences(t.Context(), []string{"goal"}, 2)

		require.ErrorIs(t, err, entity.ErrConflict)
	})
}
