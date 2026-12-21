// Package diary holds the day entries of the food and activity diary, the
// tile order of the key metrics, and their rules.
package diary

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"calorie_tracker/internal/app/entity"
)

// NutritionStatus says whether the day's calories and macros are known.
type NutritionStatus string

const (
	// Tracked: calories, protein, fat and carbs are all known.
	Tracked NutritionStatus = "tracked"
	// Missing: eaten out or delivered, nutrition unknown (likely over). The
	// four values are empty, never zero.
	Missing NutritionStatus = "missing"
)

// Entry is one day of the diary. Numbers are decimal strings, normalised
// (no leading or trailing zeros, at most 3 fraction digits), so they keep
// exactly the value entered. The nutrition values are "" when Status is
// Missing.
type Entry struct {
	Date     string          `json:"date"` // YYYY-MM-DD
	Weight   string          `json:"weight"`
	Calories string          `json:"calories"`
	Protein  string          `json:"protein"`
	Fat      string          `json:"fat"`
	Carbs    string          `json:"carbs"`
	Steps    string          `json:"steps"` // a whole number
	Training string          `json:"training"`
	Status   NutritionStatus `json:"nutrition_status"`
}

// EntryInput is an entry as the user typed it.
type EntryInput Entry

const maxTraining = 160

var decimalRe = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]+))?$`)

// NewEntry checks in and returns the entry with its numbers normalised. A
// broken rule gives an entity.ValidationError with the message for the user.
func NewEntry(in EntryInput) (Entry, error) {
	if err := CheckDate(in.Date); err != nil {
		return Entry{}, err
	}
	out := Entry{Date: in.Date, Status: in.Status}
	if out.Status == "" {
		out.Status = Tracked
	}
	if out.Status != Tracked && out.Status != Missing {
		return Entry{}, entity.Invalid("Неизвестный статус учёта питания.")
	}
	for _, f := range []struct {
		name      string
		raw       string
		to        *string
		nutrition bool
	}{
		{"weight", in.Weight, &out.Weight, false},
		{"calories", in.Calories, &out.Calories, true},
		{"protein", in.Protein, &out.Protein, true},
		{"fat", in.Fat, &out.Fat, true},
		{"carbs", in.Carbs, &out.Carbs, true},
		{"steps", in.Steps, &out.Steps, false},
	} {
		if f.nutrition && out.Status == Missing {
			continue // unknown, kept empty whatever was sent
		}
		v, err := normalize(f.name, f.raw)
		if err != nil {
			return Entry{}, err
		}
		*f.to = v
	}
	training := strings.TrimSpace(in.Training)
	if training == "" || utf8.RuneCountInString(training) > maxTraining || strings.ContainsAny(training, "|\r\n") {
		return Entry{}, entity.Invalid("Укажите тип тренировки (до 160 символов, без вертикальной черты и переносов).")
	}
	out.Training = training
	return out, nil
}

// CheckDate fails unless s is a calendar date written YYYY-MM-DD.
func CheckDate(s string) error {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return entity.Invalid("Укажите корректную дату.")
	}
	if d.Format(time.DateOnly) != s {
		return entity.Invalid("Дата должна иметь формат ГГГГ-ММ-ДД.")
	}
	return nil
}

// normalize checks one number of the entry and returns it without leading
// zeros and trailing fraction zeros.
func normalize(name, raw string) (string, error) {
	v, fault := parseDecimal(raw)
	switch fault {
	case decimalMalformed:
		return "", entity.Invalid("Заполните все числовые поля.")
	case decimalTooPrecise:
		return "", entity.Invalid("Допустимо не более трёх знаков после запятой.")
	case decimalTooLarge:
		return "", entity.Invalid("Проверьте значения. Шаги должны быть целым числом.")
	}
	if name == "weight" && v == "0" {
		return "", entity.Invalid("Вес должен быть больше нуля, остальные значения — неотрицательными.")
	}
	if name == "steps" && strings.Contains(v, ".") {
		return "", entity.Invalid("Проверьте значения. Шаги должны быть целым числом.")
	}
	return v, nil
}

// decimalFault is the rule a number broke, so each caller can word it.
type decimalFault int

const (
	decimalOK         decimalFault = iota
	decimalMalformed               // empty, negative or not a plain decimal
	decimalTooPrecise              // more than 3 fraction digits
	decimalTooLarge                // over 10 000 000 (a typo guard)
)

// parseDecimal reads a non-negative decimal ("," or "." as the point) and
// returns it without leading zeros and trailing fraction zeros.
func parseDecimal(raw string) (string, decimalFault) {
	s := strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	m := decimalRe.FindStringSubmatch(s)
	if m == nil {
		return "", decimalMalformed
	}
	whole, frac := strings.TrimLeft(m[1], "0"), m[2]
	if len(frac) > 3 {
		return "", decimalTooPrecise
	}
	frac = strings.TrimRight(frac, "0")
	if whole == "" {
		whole = "0"
	}
	// whole has no leading zeros, so its length orders it.
	if len(whole) > 8 || len(whole) == 8 && (whole > "10000000" || frac != "") {
		return "", decimalTooLarge
	}
	if frac == "" {
		return whole, decimalOK
	}
	return whole + "." + frac, decimalOK
}

// Snapshot is the whole diary at one version, newest date first.
type Snapshot struct {
	Entries []Entry
	Version int64
}
