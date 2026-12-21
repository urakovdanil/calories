package diary

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/entity"
)

func valid() EntryInput {
	return EntryInput{Date: "2026-09-13", Weight: "120.90", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
		Steps: "11256", Training: " Без тренировки ", Status: Tracked}
}

func TestNewEntry(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		edit    func(*EntryInput)
		want    Entry
		wantErr string
	}{
		{name: "normalises numbers and trims training", edit: func(*EntryInput) {},
			want: Entry{Date: "2026-09-13", Weight: "120.9", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
				Steps: "11256", Training: "Без тренировки", Status: Tracked}},
		{name: "comma decimal, leading zeros", edit: func(in *EntryInput) { in.Weight = "0120,500"; in.Fat = "0" },
			want: Entry{Date: "2026-09-13", Weight: "120.5", Calories: "2381", Protein: "213", Fat: "0", Carbs: "196",
				Steps: "11256", Training: "Без тренировки", Status: Tracked}},
		{name: "empty status means tracked", edit: func(in *EntryInput) { in.Status = "" },
			want: Entry{Date: "2026-09-13", Weight: "120.9", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
				Steps: "11256", Training: "Без тренировки", Status: Tracked}},
		{name: "missing nutrition drops the four values", edit: func(in *EntryInput) { in.Status = Missing; in.Calories = "abc" },
			want: Entry{Date: "2026-09-13", Weight: "120.9", Steps: "11256", Training: "Без тренировки", Status: Missing}},
		{name: "steps with zero fraction", edit: func(in *EntryInput) { in.Steps = "100.0" },
			want: Entry{Date: "2026-09-13", Weight: "120.9", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
				Steps: "100", Training: "Без тренировки", Status: Tracked}},
		{name: "upper bound", edit: func(in *EntryInput) { in.Steps = "10000000" },
			want: Entry{Date: "2026-09-13", Weight: "120.9", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
				Steps: "10000000", Training: "Без тренировки", Status: Tracked}},
		{name: "bad date", edit: func(in *EntryInput) { in.Date = "2026-02-30" }, wantErr: "Укажите корректную дату."},
		{name: "unpadded date", edit: func(in *EntryInput) { in.Date = "2026-9-13" }, wantErr: "Укажите корректную дату."},
		{name: "unknown status", edit: func(in *EntryInput) { in.Status = "maybe" }, wantErr: "Неизвестный статус учёта питания."},
		{name: "empty number", edit: func(in *EntryInput) { in.Protein = "" }, wantErr: "Заполните все числовые поля."},
		{name: "negative", edit: func(in *EntryInput) { in.Fat = "-1" }, wantErr: "Заполните все числовые поля."},
		{name: "exponent", edit: func(in *EntryInput) { in.Fat = "1e3" }, wantErr: "Заполните все числовые поля."},
		{name: "zero weight", edit: func(in *EntryInput) { in.Weight = "0.000" },
			wantErr: "Вес должен быть больше нуля, остальные значения — неотрицательными."},
		{name: "four fraction digits", edit: func(in *EntryInput) { in.Weight = "120.1234" },
			wantErr: "Допустимо не более трёх знаков после запятой."},
		{name: "over the bound", edit: func(in *EntryInput) { in.Calories = "10000000.5" },
			wantErr: "Проверьте значения. Шаги должны быть целым числом."},
		{name: "fractional steps", edit: func(in *EntryInput) { in.Steps = "10.5" },
			wantErr: "Проверьте значения. Шаги должны быть целым числом."},
		{name: "empty training", edit: func(in *EntryInput) { in.Training = "  " },
			wantErr: "Укажите тип тренировки (до 160 символов, без вертикальной черты и переносов)."},
		{name: "pipe in training", edit: func(in *EntryInput) { in.Training = "a|b" },
			wantErr: "Укажите тип тренировки (до 160 символов, без вертикальной черты и переносов)."},
		{name: "161 characters", edit: func(in *EntryInput) { in.Training = repeat("ж", 161) },
			wantErr: "Укажите тип тренировки (до 160 символов, без вертикальной черты и переносов)."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := valid()
			tt.edit(&in)

			got, err := NewEntry(in)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				require.True(t, errors.Is(err, entity.ErrInvalidInput))
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestNewEntry160Characters(t *testing.T) {
	t.Parallel()
	in := valid()
	in.Training = repeat("ж", 160)

	_, err := NewEntry(in)

	require.NoError(t, err)
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestCheckMetricOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		order []string
		ok    bool
	}{
		{name: "default", order: MetricIDs, ok: true},
		{name: "swapped", order: []string{"tdee", "weight", "deficit", "macros", "training", "pfc", "goal"}, ok: true},
		{name: "duplicate", order: []string{"weight", "weight", "deficit", "macros", "training", "goal", "pfc"}},
		{name: "unknown", order: []string{"x", "tdee", "deficit", "macros", "training", "goal", "pfc"}},
		{name: "without pfc", order: []string{"weight", "tdee", "deficit", "macros", "training", "goal"}},
		{name: "short", order: []string{"weight"}},
		{name: "nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckMetricOrder(tt.order)

			if tt.ok {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, entity.ErrInvalidInput)
		})
	}
}
