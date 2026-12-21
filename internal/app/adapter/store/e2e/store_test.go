//go:build e2e

// Store tests against a real, throwaway Postgres. Each test migrates its own
// schema from empty and drops it at the end. Run with: make e2e
package e2e

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/adapter/store"
	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
	"calorie_tracker/internal/app/infrastructure/postgres"
	diaryuc "calorie_tracker/internal/app/usecase/diary"
)

// env is a migrated schema: the store on it, and a direct connection for
// checks the store has no method for.
type env struct {
	store *store.Storage
	raw   *pgx.Conn
}

func newEnv(t *testing.T, schema string) env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL not set: export it to run the e2e tests")
	}
	_, err := postgres.LocalDatabase(url)
	require.NoError(t, err, "e2e tests drop schemas: TEST_DATABASE_URL must be local")
	ctx := context.Background()
	raw, err := pgx.Connect(ctx, url)
	require.NoError(t, err)
	_, err = raw.Exec(ctx, "drop schema if exists "+schema+" cascade")
	require.NoError(t, err)
	_, err = raw.Exec(ctx, "create schema "+schema)
	require.NoError(t, err)
	_, err = raw.Exec(ctx, "set search_path = "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		raw.Exec(context.Background(), "drop schema "+schema+" cascade")
		raw.Close(context.Background())
	})
	db, err := postgres.Open(ctx, url, schema, true)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	s, err := store.New(ctx, store.Settings{DB: db})
	require.NoError(t, err)
	return env{store: s, raw: raw}
}

func day(date, weight string) diary.Entry {
	return diary.Entry{Date: date, Weight: weight, Calories: "2381", Protein: "213", Fat: "58.5", Carbs: "196",
		Steps: "11256", Training: "Силовая — грудь", Status: diary.Tracked}
}

func missingDay(date string) diary.Entry {
	return diary.Entry{Date: date, Weight: "121.2", Steps: "15760", Training: "Без тренировки", Status: diary.Missing}
}

func TestMigrationsSecureEveryTable(t *testing.T) {
	e := newEnv(t, "t_migrate")
	ctx := context.Background()

	rows, err := e.raw.Query(ctx, `select relname from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = current_schema() and c.relkind = 'r' and not c.relrowsecurity`)
	require.NoError(t, err)
	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.Empty(t, open, "tables without row level security")

	var version int
	require.NoError(t, e.raw.QueryRow(ctx, `select max(version) from migrations`).Scan(&version))
	require.Equal(t, 3, version)
}

func TestConstraintsRefuseBadRows(t *testing.T) {
	e := newEnv(t, "t_constraints")
	ctx := context.Background()
	for name, sql := range map[string]string{
		"tracked without calories": `insert into entries (date, weight, steps, training, nutrition_status) values ('2026-01-01', 1, 1, 'x', 'tracked')`,
		"missing with calories": `insert into entries (date, weight, calories, steps, training, nutrition_status)
			values ('2026-01-01', 1, 5, 1, 'x', 'missing')`,
		"zero weight":              `insert into entries (date, weight, steps, training, nutrition_status) values ('2026-01-01', 0, 1, 'x', 'missing')`,
		"pipe":                     `insert into entries (date, weight, steps, training, nutrition_status) values ('2026-01-01', 1, 1, 'a|b', 'missing')`,
		"unknown status":           `insert into entries (date, weight, steps, training, nutrition_status) values ('2026-01-01', 1, 1, 'x', 'maybe')`,
		"second version row":       `insert into data_version values (2, 0)`,
		"norms not an array":       `insert into programs (start_date, norms) values ('2026-01-01', '{}')`,
		"six days of norms":        `insert into programs (start_date, norms) values ('2026-01-01', '[{},{},{},{},{},{}]')`,
		"second program row":       `insert into program_version values (2, 0)`,
		"negative program version": `update program_version set version = -1`,
	} {
		_, err := e.raw.Exec(ctx, sql)
		require.Error(t, err, name)
	}
}

func TestSaveEntry(t *testing.T) {
	e := newEnv(t, "t_save")
	ctx := context.Background()

	snap, err := e.store.ListEntries(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Snapshot{Entries: []diary.Entry{}, Version: 0}, snap)

	updated, err := e.store.SaveEntry(ctx, day("2026-09-13", "120.9"), 0)
	require.NoError(t, err)
	require.False(t, updated)
	updated, err = e.store.SaveEntry(ctx, missingDay("2026-09-12"), 1)
	require.NoError(t, err)
	require.False(t, updated)

	_, err = e.store.SaveEntry(ctx, day("2026-09-13", "999"), 1)
	require.ErrorIs(t, err, entity.ErrConflict, "a save based on an old version")

	updated, err = e.store.SaveEntry(ctx, day("2026-09-13", "0.005"), 2)
	require.NoError(t, err)
	require.True(t, updated)

	snap, err = e.store.ListEntries(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Snapshot{Version: 3, Entries: []diary.Entry{day("2026-09-13", "0.005"), missingDay("2026-09-12")}}, snap,
		"exact decimals back, newest first, nutrition of the missing day empty")

	var old map[string]any
	require.NoError(t, e.raw.QueryRow(ctx, `select old from entry_history where date = '2026-09-13'`).Scan(&old))
	require.Equal(t, 120.9, old["weight"], "the overwritten version is kept")
	require.Equal(t, "Силовая — грудь", old["training"])
	var n int
	require.NoError(t, e.raw.QueryRow(ctx, `select count(*) from entry_history`).Scan(&n))
	require.Equal(t, 1, n, "new dates write no history")
}

func TestConcurrentSavesOneWins(t *testing.T) {
	e := newEnv(t, "t_concurrent")
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, w := range []string{"100", "101"} {
		wg.Go(func() { _, errs[i] = e.store.SaveEntry(ctx, day("2026-09-13", w), 0) })
	}
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			require.ErrorIs(t, err, entity.ErrConflict)
		}
	}
	require.Equal(t, 1, ok, "exactly one save at version 0 wins")
	snap, err := e.store.ListEntries(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), snap.Version)
}

func TestImportIsIdempotent(t *testing.T) {
	e := newEnv(t, "t_import")
	ctx := context.Background()
	uc, err := diaryuc.New(ctx, diaryuc.Settings{Store: e.store, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	require.NoError(t, err)
	file := []diary.Entry{missingDay("2026-09-12"), day("2026-09-13", "120.9"), day("2026-09-14", "121.1")}

	res, err := uc.Import(ctx, file)
	require.NoError(t, err)
	require.Equal(t, diaryuc.ImportResult{Inserted: 3}, res)

	res, err = uc.Import(ctx, file)
	require.NoError(t, err)
	require.Equal(t, diaryuc.ImportResult{Same: 3}, res, "a rerun adds nothing")

	_, err = uc.Import(ctx, append([]diary.Entry{day("2026-09-15", "1")}, day("2026-09-13", "50")))
	require.ErrorIs(t, err, entity.ErrConflict)
	snap, err := e.store.ListEntries(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Entries, 3, "a conflicting import adds nothing")
	require.Equal(t, int64(1), snap.Version, "one import is one version")
}

func TestInsertEntriesExistingDateAddsNothing(t *testing.T) {
	e := newEnv(t, "t_insert")
	ctx := context.Background()
	_, err := e.store.SaveEntry(ctx, day("2026-09-13", "120"), 0)
	require.NoError(t, err)

	err = e.store.InsertEntries(ctx, []diary.Entry{day("2026-09-12", "1"), day("2026-09-13", "2")}, 1)

	require.ErrorIs(t, err, entity.ErrConflict)
	snap, err := e.store.ListEntries(ctx)
	require.NoError(t, err)
	require.Equal(t, []diary.Entry{day("2026-09-13", "120")}, snap.Entries)
}

func TestPreferences(t *testing.T) {
	e := newEnv(t, "t_prefs")
	ctx := context.Background()

	p, err := e.store.GetPreferences(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Preferences{MetricOrder: diary.MetricIDs, Version: 0}, p)

	order := []string{"goal", "pfc", "tdee", "deficit", "macros", "training", "weight"}
	v, err := e.store.SavePreferences(ctx, order, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), v)

	_, err = e.store.SavePreferences(ctx, diary.MetricIDs, 0)
	require.ErrorIs(t, err, entity.ErrConflict)

	p, err = e.store.GetPreferences(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Preferences{MetricOrder: order, Version: 1}, p)
}

func week(protein string) []diary.DayNorm {
	days := make([]diary.DayNorm, diary.WeekDays)
	for i := range days {
		days[i] = diary.DayNorm{Protein: protein, Fat: "70.5", Carbs: "250"}
	}
	days[6].Carbs = "0.001"
	return days
}

func TestPrograms(t *testing.T) {
	e := newEnv(t, "t_programs")
	ctx := context.Background()
	first := diary.Program{StartDate: "2026-12-15", Days: week("160")}
	second := diary.Program{StartDate: "2026-12-22", Days: week("180")}

	ps, err := e.store.ListPrograms(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Programs{List: []diary.Program{}, Version: 0}, ps)

	require.NoError(t, e.store.CreateProgram(ctx, second, 0))
	require.NoError(t, e.store.CreateProgram(ctx, first, 1))
	require.ErrorIs(t, e.store.CreateProgram(ctx, first, 1), entity.ErrConflict, "a create based on an old version")

	err = e.store.CreateProgram(ctx, diary.Program{StartDate: "2026-12-22", Days: week("1")}, 2)
	require.ErrorIs(t, err, entity.ErrAlreadyExists)
	ps, err = e.store.ListPrograms(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Programs{List: []diary.Program{first, second}, Version: 2}, ps,
		"oldest first, exact decimals back; the refused duplicate left the version unchanged")

	require.ErrorIs(t, e.store.DeleteProgram(ctx, "2026-12-01", 2), entity.ErrNotFound)
	require.ErrorIs(t, e.store.DeleteProgram(ctx, "2026-12-22", 1), entity.ErrConflict)
	require.NoError(t, e.store.DeleteProgram(ctx, "2026-12-22", 2))

	ps, err = e.store.ListPrograms(ctx)
	require.NoError(t, err)
	require.Equal(t, diary.Programs{List: []diary.Program{first}, Version: 3}, ps,
		"the refused delete left the version unchanged")

	var start string
	var old struct {
		Norms []diary.DayNorm `json:"norms"`
	}
	require.NoError(t, e.raw.QueryRow(ctx, `select to_char(start_date, 'YYYY-MM-DD'), old from program_history`).Scan(&start, &old))
	require.Equal(t, "2026-12-22", start)
	require.Equal(t, second.Days, old.Norms, "the deleted version is kept")
}

func TestConcurrentProgramCreatesOneWins(t *testing.T) {
	e := newEnv(t, "t_programs_concurrent")
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, start := range []string{"2026-12-15", "2026-12-22"} {
		wg.Go(func() { errs[i] = e.store.CreateProgram(ctx, diary.Program{StartDate: start, Days: week("160")}, 0) })
	}
	wg.Wait()

	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			require.ErrorIs(t, err, entity.ErrConflict)
		}
	}
	require.Equal(t, 1, ok, "exactly one create at version 0 wins")
	ps, err := e.store.ListPrograms(ctx)
	require.NoError(t, err)
	require.Len(t, ps.List, 1)
	require.Equal(t, int64(1), ps.Version)
}
