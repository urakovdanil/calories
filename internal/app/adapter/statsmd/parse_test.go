package statsmd

import (
	"testing"

	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/entity/diary"
)

const intro = "# Статистика питания и активности\n\nОдна строка на дату.\n\n"

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     string
		want    []diary.Entry
		wantErr string
	}{
		{
			name: "tracked and missing rows",
			raw: intro + Header + "\n" + Divider + "\n" +
				"| 2026-09-12 | 121.2 | — | — | — | — | 15760 | Без тренировки | Нет данных — ресторан/доставка; вероятен перебор |\n" +
				"| 2026-09-13 | 120.90 | 2381 | 213 | 58 | 196 | 11256 | Силовая — грудь | Учтено |\n",
			want: []diary.Entry{
				{Date: "2026-09-12", Weight: "121.2", Steps: "15760", Training: "Без тренировки", Status: diary.Missing},
				{Date: "2026-09-13", Weight: "120.9", Calories: "2381", Protein: "213", Fat: "58", Carbs: "196",
					Steps: "11256", Training: "Силовая — грудь", Status: diary.Tracked},
			},
		},
		{name: "empty table", raw: Header + "\n" + Divider + "\n"},
		{name: "text after the table is ignored", raw: Header + "\n" + Divider + "\n| 2026-09-13 | 120 | 1 | 1 | 1 | 1 | 1 | x | Учтено |\n\nnotes | here\n",
			want: []diary.Entry{{Date: "2026-09-13", Weight: "120", Calories: "1", Protein: "1", Fat: "1", Carbs: "1", Steps: "1", Training: "x", Status: diary.Tracked}}},
		{name: "no header", raw: "# nothing\n", wantErr: "statistics.md: table header not found (only the format with «Учёт питания» is read)"},
		{name: "old header", raw: "| Дата | Вес, кг | Ккал | Б, г | Ж, г | У, г | Шаги | Тип тренировки |\n", wantErr: "statistics.md: table header not found (only the format with «Учёт питания» is read)"},
		{name: "no divider", raw: Header + "\n| 2026 |\n", wantErr: "statistics.md line 2: expected the table divider"},
		{name: "short row", raw: Header + "\n" + Divider + "\n| 2026-09-13 | 120 |\n", wantErr: "statistics.md line 3: expected 9 cells, got 2"},
		{name: "bad value", raw: Header + "\n" + Divider + "\n| 2026-09-13 | abc | 1 | 1 | 1 | 1 | 1 | x | Учтено |\n", wantErr: "statistics.md line 3: Заполните все числовые поля."},
		{name: "unknown status", raw: Header + "\n" + Divider + "\n| 2026-09-13 | 120 | 1 | 1 | 1 | 1 | 1 | x | ? |\n", wantErr: `statistics.md line 3: unknown nutrition status "?"`},
		{name: "repeated date", raw: Header + "\n" + Divider + "\n| 2026-09-13 | 120 | 1 | 1 | 1 | 1 | 1 | x | Учтено |\n| 2026-09-13 | 121 | 1 | 1 | 1 | 1 | 1 | x | Учтено |\n",
			wantErr: "statistics.md line 4: date 2026-09-13 repeats"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Parse([]byte(tt.raw))

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
