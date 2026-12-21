package diary

import "calorie_tracker/internal/app/entity"

// DayNorm is the trainer's protein, fat and carbs target for one weekday, in
// grams, as normalised decimal strings.
type DayNorm struct {
	Protein string `json:"protein"`
	Fat     string `json:"fat"`
	Carbs   string `json:"carbs"`
}

// Program is one version of the trainer's program: it applies from
// StartDate until the next version's StartDate. Days holds 7 norms, Monday
// first.
type Program struct {
	StartDate string    `json:"start_date"` // YYYY-MM-DD
	Days      []DayNorm `json:"days"`
}

// ProgramInput is a program as the user typed it.
type ProgramInput Program

// Programs is every program version, oldest first, and their version counter.
type Programs struct {
	List    []Program
	Version int64
}

// WeekDays is the number of norms in a program, one per weekday.
const WeekDays = 7

// NewProgram checks in and returns the program with its numbers normalised.
// Every one of the 21 values is required and must be above zero. A broken
// rule gives an entity.ValidationError with the message for the user.
func NewProgram(in ProgramInput) (Program, error) {
	if err := CheckDate(in.StartDate); err != nil {
		return Program{}, err
	}
	if len(in.Days) != WeekDays {
		return Program{}, entity.Invalid("Заполните Б, Ж и У для всех семи дней.")
	}
	out := Program{StartDate: in.StartDate, Days: make([]DayNorm, WeekDays)}
	for i, d := range in.Days {
		for _, f := range []struct {
			raw string
			to  *string
		}{
			{d.Protein, &out.Days[i].Protein},
			{d.Fat, &out.Days[i].Fat},
			{d.Carbs, &out.Days[i].Carbs},
		} {
			v, err := normalizeNorm(f.raw)
			if err != nil {
				return Program{}, err
			}
			*f.to = v
		}
	}
	return out, nil
}

func normalizeNorm(raw string) (string, error) {
	v, fault := parseDecimal(raw)
	switch fault {
	case decimalMalformed:
		return "", entity.Invalid("Заполните Б, Ж и У для всех семи дней.")
	case decimalTooPrecise:
		return "", entity.Invalid("Допустимо не более трёх знаков после запятой.")
	case decimalTooLarge:
		return "", entity.Invalid("Норма должна быть больше нуля и не больше 10 000 000 г.")
	}
	if v == "0" {
		return "", entity.Invalid("Норма должна быть больше нуля и не больше 10 000 000 г.")
	}
	return v, nil
}
