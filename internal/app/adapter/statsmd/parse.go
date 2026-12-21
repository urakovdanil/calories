// Package statsmd reads the statistics.md table the old Python tracker kept:
// one markdown row per date. It exists for the one-time import.
package statsmd

import (
	"errors"
	"fmt"
	"strings"

	"calorie_tracker/internal/app/entity/diary"
)

// Header and Divider open the table. Only the last format (with the
// nutrition status column) is read.
const (
	Header  = "| Дата | Вес, кг | Ккал | Б, г | Ж, г | У, г | Шаги | Тип тренировки | Учёт питания |"
	Divider = "| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- |"
)

// The nutrition status column's two values, and the cell of an unknown value.
const (
	tracked = "Учтено"
	missing = "Нет данных — ресторан/доставка; вероятен перебор"
	unknown = "—"
)

// Parse returns the entries of the table in raw, in file order, each checked
// by diary.NewEntry. Any broken row or repeated date fails the whole parse,
// naming the line.
func Parse(raw []byte) ([]diary.Entry, error) {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if l == Header {
			if start >= 0 {
				return nil, errors.New("statistics.md: the table header appears twice")
			}
			start = i
		}
	}
	if start < 0 {
		return nil, errors.New("statistics.md: table header not found (only the format with «Учёт питания» is read)")
	}
	if start+1 >= len(lines) || lines[start+1] != Divider {
		return nil, fmt.Errorf("statistics.md line %d: expected the table divider", start+2)
	}
	var out []diary.Entry
	seen := map[string]bool{}
	for i := start + 2; i < len(lines) && strings.HasPrefix(lines[i], "|"); i++ {
		e, err := parseRow(lines[i])
		if err != nil {
			return nil, fmt.Errorf("statistics.md line %d: %w", i+1, err)
		}
		if seen[e.Date] {
			return nil, fmt.Errorf("statistics.md line %d: date %s repeats", i+1, e.Date)
		}
		seen[e.Date] = true
		out = append(out, e)
	}
	return out, nil
}

func parseRow(line string) (diary.Entry, error) {
	cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	if len(cells) != 9 {
		return diary.Entry{}, fmt.Errorf("expected 9 cells, got %d", len(cells))
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
		if cells[i] == unknown {
			cells[i] = ""
		}
	}
	var status diary.NutritionStatus
	switch cells[8] {
	case tracked:
		status = diary.Tracked
	case missing:
		status = diary.Missing
	default:
		return diary.Entry{}, fmt.Errorf("unknown nutrition status %q", cells[8])
	}
	return diary.NewEntry(diary.EntryInput{Date: cells[0], Weight: cells[1], Calories: cells[2], Protein: cells[3],
		Fat: cells[4], Carbs: cells[5], Steps: cells[6], Training: cells[7], Status: status})
}
