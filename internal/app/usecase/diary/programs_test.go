package diary

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
	"calorie_tracker/internal/app/usecase/diary/mocks"
)

func programOf(start, protein string) diary.Program {
	days := make([]diary.DayNorm, diary.WeekDays)
	for i := range days {
		days[i] = diary.DayNorm{Protein: protein, Fat: "70", Carbs: "250"}
	}
	return diary.Program{StartDate: start, Days: days}
}

func TestPrograms(t *testing.T) {
	t.Parallel()
	st := mocks.NewIStore(t)
	want := diary.Programs{List: []diary.Program{programOf("2026-12-21", "160")}, Version: 2}
	st.EXPECT().ListPrograms(mock.Anything).Return(want, nil).Once()

	got, err := newUC(t, st).Programs(context.Background())

	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestCreateProgram(t *testing.T) {
	t.Parallel()
	saved := programOf("2026-12-21", "160.5")
	after := diary.Programs{List: []diary.Program{saved}, Version: 8}
	tests := []struct {
		name    string
		in      diary.ProgramInput
		setup   func(st *mocks.IStore)
		want    diary.Programs
		wantErr error
	}{
		{
			name: "creates the normalised program and returns the reloaded list",
			in:   diary.ProgramInput(programOf("2026-12-21", "160,50")),
			setup: func(st *mocks.IStore) {
				st.EXPECT().CreateProgram(mock.Anything, saved, int64(7)).Return(nil).Once()
				st.EXPECT().ListPrograms(mock.Anything).Return(after, nil).Once()
			},
			want: after,
		},
		{
			name:    "invalid input never reaches the store",
			in:      diary.ProgramInput(programOf("2026-12-21", "0")),
			setup:   func(*mocks.IStore) {},
			wantErr: entity.ErrInvalidInput,
		},
		{
			name: "conflict",
			in:   diary.ProgramInput(saved),
			setup: func(st *mocks.IStore) {
				st.EXPECT().CreateProgram(mock.Anything, saved, int64(7)).Return(entity.ErrConflict).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "taken start date",
			in:   diary.ProgramInput(saved),
			setup: func(st *mocks.IStore) {
				st.EXPECT().CreateProgram(mock.Anything, saved, int64(7)).Return(entity.ErrAlreadyExists).Once()
			},
			wantErr: entity.ErrAlreadyExists,
		},
		{
			name: "reload fails",
			in:   diary.ProgramInput(saved),
			setup: func(st *mocks.IStore) {
				st.EXPECT().CreateProgram(mock.Anything, saved, int64(7)).Return(nil).Once()
				st.EXPECT().ListPrograms(mock.Anything).Return(diary.Programs{}, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := mocks.NewIStore(t)
			tt.setup(st)

			got, err := newUC(t, st).CreateProgram(context.Background(), tt.in, 7)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestDeleteProgram(t *testing.T) {
	t.Parallel()
	after := diary.Programs{List: []diary.Program{}, Version: 8}
	tests := []struct {
		name    string
		date    string
		setup   func(st *mocks.IStore)
		want    diary.Programs
		wantErr error
	}{
		{
			name: "deletes and returns the reloaded list",
			date: "2026-12-21",
			setup: func(st *mocks.IStore) {
				st.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(7)).Return(nil).Once()
				st.EXPECT().ListPrograms(mock.Anything).Return(after, nil).Once()
			},
			want: after,
		},
		{name: "a bad date never reaches the store", date: "2026-13-01", setup: func(*mocks.IStore) {}, wantErr: entity.ErrInvalidInput},
		{name: "an unpadded date never reaches the store", date: "2026-1-01", setup: func(*mocks.IStore) {}, wantErr: entity.ErrInvalidInput},
		{
			name: "not found",
			date: "2026-12-21",
			setup: func(st *mocks.IStore) {
				st.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(7)).Return(entity.ErrNotFound).Once()
			},
			wantErr: entity.ErrNotFound,
		},
		{
			name: "conflict",
			date: "2026-12-21",
			setup: func(st *mocks.IStore) {
				st.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(7)).Return(entity.ErrConflict).Once()
			},
			wantErr: entity.ErrConflict,
		},
		{
			name: "reload fails",
			date: "2026-12-21",
			setup: func(st *mocks.IStore) {
				st.EXPECT().DeleteProgram(mock.Anything, "2026-12-21", int64(7)).Return(nil).Once()
				st.EXPECT().ListPrograms(mock.Anything).Return(diary.Programs{}, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := mocks.NewIStore(t)
			tt.setup(st)

			got, err := newUC(t, st).DeleteProgram(context.Background(), tt.date, 7)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
