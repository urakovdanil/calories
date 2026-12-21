package diary

import (
	"context"
	"fmt"
	"strings"

	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
)

// ImportResult says what an import did.
type ImportResult struct {
	Inserted int // dates added
	Same     int // dates already stored with the same values
}

// Import adds the dates of es that the diary lacks, in one transaction. It
// is idempotent: dates already stored with the same values are skipped. A
// date stored with different values stops the import with
// entity.ErrConflict, naming the dates, and nothing is added.
func (u *UseCase) Import(ctx context.Context, es []diary.Entry) (ImportResult, error) {
	snap, err := u.store.ListEntries(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	stored := make(map[string]diary.Entry, len(snap.Entries))
	for _, e := range snap.Entries {
		stored[e.Date] = e
	}
	var res ImportResult
	var add []diary.Entry
	var differ []string
	for _, e := range es {
		have, ok := stored[e.Date]
		switch {
		case !ok:
			add = append(add, e)
		case have == e:
			res.Same++
		default:
			differ = append(differ, e.Date)
		}
	}
	if len(differ) > 0 {
		return ImportResult{}, fmt.Errorf("%w: stored with different values: %s", entity.ErrConflict, strings.Join(differ, ", "))
	}
	if len(add) == 0 {
		return res, nil
	}
	if err := u.store.InsertEntries(ctx, add, snap.Version); err != nil {
		return ImportResult{}, fmt.Errorf("import: %w", err)
	}
	res.Inserted = len(add)
	return res, nil
}
