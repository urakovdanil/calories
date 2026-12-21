package store

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/adapter/store/mocks"
	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

const dayJSON = `{"protein":"160","fat":"70","carbs":"250.5"}`

func normsJSON(days ...string) []byte { return []byte("[" + strings.Join(days, ",") + "]") }

func sevenDays() []string {
	return []string{dayJSON, dayJSON, dayJSON, dayJSON, dayJSON, dayJSON, dayJSON}
}

var program = diary.Program{StartDate: "2026-12-21", Days: []diary.DayNorm{
	{Protein: "160", Fat: "70", Carbs: "250.5"}, {Protein: "160", Fat: "70", Carbs: "250.5"},
	{Protein: "160", Fat: "70", Carbs: "250.5"}, {Protein: "160", Fat: "70", Carbs: "250.5"},
	{Protein: "160", Fat: "70", Carbs: "250.5"}, {Protein: "160", Fat: "70", Carbs: "250.5"},
	{Protein: "160", Fat: "70", Carbs: "250.5"},
}}

var deleted1 = pgconn.NewCommandTag("DELETE 1")

func TestListPrograms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		norms   []byte
		want    diary.Programs
		wantErr string
	}{
		{name: "decodes each version", norms: normsJSON(sevenDays()...),
			want: diary.Programs{List: []diary.Program{program}, Version: 2}},
		{name: "six days", norms: normsJSON(sevenDays()[:6]...), wantErr: "6 days, want 7"},
		{name: "unknown key", norms: normsJSON(append(sevenDays()[:6], `{"protein":"1","fat":"1","carbs":"1","kcal":"1"}`)...),
			wantErr: `unknown field "kcal"`},
		{name: "empty value", norms: normsJSON(append(sevenDays()[:6], `{"protein":"1","fat":"","carbs":"1"}`)...),
			wantErr: "day 7 has an empty value"},
		{name: "missing key", norms: normsJSON(append(sevenDays()[:6], `{"protein":"1","fat":"1"}`)...),
			wantErr: "day 7 has an empty value"},
		{name: "number instead of string", norms: normsJSON(append(sevenDays()[:6], `{"protein":1,"fat":"1","carbs":"1"}`)...),
			wantErr: "cannot unmarshal number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tx := mocks.NewTx(t)
			if tt.wantErr != "" {
				rows := mocks.NewRows(t)
				rows.EXPECT().Next().Return(true).Once()
				rows.EXPECT().Scan(matchN(2)...).RunAndReturn(scanInto("2026-12-21", tt.norms)).Once()
				rows.EXPECT().Close().Return().Maybe()
				tx.EXPECT().Query(mock.Anything, qListPrograms).Return(rows, nil).Once()
			} else {
				tx.EXPECT().Query(mock.Anything, qListPrograms).Return(rowsOf(t, []any{"2026-12-21", tt.norms}), nil).Once()
				tx.EXPECT().QueryRow(mock.Anything, qProgramVersion).Return(rowOf(t, int64(2))).Once()
			}

			got, err := newStorage(t, tx, tt.wantErr == "").ListPrograms(t.Context())

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestListProgramsEmpty(t *testing.T) {
	t.Parallel()
	tx := mocks.NewTx(t)
	tx.EXPECT().Query(mock.Anything, qListPrograms).Return(rowsOf(t), nil).Once()
	tx.EXPECT().QueryRow(mock.Anything, qProgramVersion).Return(rowOf(t, int64(0))).Once()

	got, err := newStorage(t, tx, true).ListPrograms(t.Context())

	require.NoError(t, err)
	require.Equal(t, diary.Programs{List: []diary.Program{}}, got)
}

func TestCreateProgram(t *testing.T) {
	t.Parallel()
	stored := string(normsJSON(sevenDays()...))
	tests := []struct {
		name    string
		setup   func(t *testing.T, tx *mocks.Tx)
		commit  bool
		wantErr error
	}{
		{
			name: "bumps the version and inserts",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qInsertProgram, "2026-12-21", stored).Return(inserted1, nil).Once()
			},
			commit: true,
		},
		{
			name: "a moved version is a conflict and inserts nothing",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowErr(t, 1, pgxErrNoRows)).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "a taken start date rolls the bump back",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qInsertProgram, "2026-12-21", stored).Return(inserted0, errUnique).Once()
			},
			wantErr: entity.ErrAlreadyExists,
		},
		{
			name: "another insert error",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qInsertProgram, "2026-12-21", stored).Return(inserted0, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tx := mocks.NewTx(t)
			tt.setup(t, tx)

			err := newStorage(t, tx, tt.commit).CreateProgram(t.Context(), program, 3)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestDeleteProgram(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(t *testing.T, tx *mocks.Tx)
		commit  bool
		wantErr error
	}{
		{
			name: "keeps a copy, then deletes",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qSaveProgramHistory, "2026-12-21").Return(inserted1, nil).Once()
				tx.EXPECT().Exec(mock.Anything, qDeleteProgram, "2026-12-21").Return(deleted1, nil).Once()
			},
			commit: true,
		},
		{
			name: "a moved version is a conflict",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowErr(t, 1, pgxErrNoRows)).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "no such version rolls the bump back",
			setup: func(t *testing.T, tx *mocks.Tx) {
				tx.EXPECT().QueryRow(mock.Anything, qBumpProgramVersion, int64(3)).Return(rowOf(t, int64(4))).Once()
				tx.EXPECT().Exec(mock.Anything, qSaveProgramHistory, "2026-12-21").Return(inserted0, nil).Once()
				tx.EXPECT().Exec(mock.Anything, qDeleteProgram, "2026-12-21").Return(pgconn.NewCommandTag("DELETE 0"), nil).Once()
			},
			wantErr: entity.ErrNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tx := mocks.NewTx(t)
			tt.setup(t, tx)

			err := newStorage(t, tx, tt.commit).DeleteProgram(t.Context(), "2026-12-21", 3)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
