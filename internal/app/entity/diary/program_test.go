package diary

import (
	"testing"

	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/entity"
)

func week(n DayNorm) []DayNorm {
	out := make([]DayNorm, WeekDays)
	for i := range out {
		out[i] = n
	}
	return out
}

func TestNewProgram(t *testing.T) {
	t.Parallel()
	const tooBig = "Норма должна быть больше нуля и не больше 10 000 000 г."
	const fillAll = "Заполните Б, Ж и У для всех семи дней."
	tests := []struct {
		name    string
		edit    func(*ProgramInput)
		want    Program
		wantErr string
	}{
		{name: "as typed", edit: func(*ProgramInput) {},
			want: Program{StartDate: "2026-12-21", Days: week(DayNorm{Protein: "160", Fat: "70", Carbs: "250"})}},
		{name: "normalises each value", edit: func(in *ProgramInput) { in.Days[6] = DayNorm{Protein: " 0160,50 ", Fat: "70.000", Carbs: "0.001"} },
			want: Program{StartDate: "2026-12-21", Days: append(week(DayNorm{Protein: "160", Fat: "70", Carbs: "250"})[:6],
				DayNorm{Protein: "160.5", Fat: "70", Carbs: "0.001"})}},
		{name: "upper bound", edit: func(in *ProgramInput) { in.Days[0].Carbs = "10000000" },
			want: Program{StartDate: "2026-12-21", Days: append([]DayNorm{{Protein: "160", Fat: "70", Carbs: "10000000"}},
				week(DayNorm{Protein: "160", Fat: "70", Carbs: "250"})[1:]...)}},
		{name: "bad date", edit: func(in *ProgramInput) { in.StartDate = "2026-02-30" }, wantErr: "Укажите корректную дату."},
		{name: "no date", edit: func(in *ProgramInput) { in.StartDate = "" }, wantErr: "Укажите корректную дату."},
		{name: "six days", edit: func(in *ProgramInput) { in.Days = in.Days[:6] }, wantErr: fillAll},
		{name: "eight days", edit: func(in *ProgramInput) { in.Days = append(in.Days, in.Days[0]) }, wantErr: fillAll},
		{name: "no days", edit: func(in *ProgramInput) { in.Days = nil }, wantErr: fillAll},
		{name: "blank cell", edit: func(in *ProgramInput) { in.Days[3].Fat = " " }, wantErr: fillAll},
		{name: "negative", edit: func(in *ProgramInput) { in.Days[3].Fat = "-5" }, wantErr: fillAll},
		{name: "zero", edit: func(in *ProgramInput) { in.Days[5].Protein = "0.000" }, wantErr: tooBig},
		{name: "over the bound", edit: func(in *ProgramInput) { in.Days[1].Carbs = "10000000.5" }, wantErr: tooBig},
		{name: "four fraction digits", edit: func(in *ProgramInput) { in.Days[2].Protein = "1.2345" },
			wantErr: "Допустимо не более трёх знаков после запятой."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := ProgramInput{StartDate: "2026-12-21", Days: week(DayNorm{Protein: "160", Fat: "70", Carbs: "250"})}
			tt.edit(&in)

			got, err := NewProgram(in)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				require.ErrorIs(t, err, entity.ErrInvalidInput)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCheckDate(t *testing.T) {
	t.Parallel()
	for in, ok := range map[string]bool{
		"2026-12-21": true,
		"2028-02-29": true,
		"2026-02-29": false,
		"2026-12-1":  false,
		"21.12.2026": false,
		"":           false,
	} {
		err := CheckDate(in)
		if ok {
			require.NoError(t, err, in)
		} else {
			require.ErrorIs(t, err, entity.ErrInvalidInput, in)
		}
	}
}
