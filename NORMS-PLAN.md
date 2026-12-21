# Trainer БЖУ norms: plan

## Goal

The trainer regularly sends a daily breakdown of protein, fat and carbs (БЖУ) for each weekday. Store each breakdown as a dated **program version** and show, for every day in the diary, how the actual БЖУ compares with the norm that was in force on that date. A version applies from its start date until the next version's start date.

Builds on: the diary (`entries`), the version-counter pattern (`data_version`, `preferences.version`), `entry_history`, and the browser-side metrics in `web/static/weight-chart.js`.

## Critics (summary)

- **Architect:** fits the existing patterns; `diary.normalize` mixes parsing with entry-specific messages, so split it; read `jsonb` strictly and fail loudly.
- **Skeptic:** weekday off-by-one from JS date parsing; a stale quiet reload can roll back the programs list and version; a typo'd start date silently re-judges history; a duplicate insert must roll back the version bump.
- **Auditor:** `sameOrigin` already covers POST and DELETE (`middleware.go:100`), so prove it with a test; validate the path date in the entity; `textContent` only. No new surface.
- **First-principles:** delivers the outcome with nothing extra; entering 21 numbers is the main friction.

## Showstoppers

1. **Weekday off-by-one.** `new Date('YYYY-MM-DD')` is UTC midnight, `getDay()` is local: west of UTC every day gets the previous weekday's norm. Fixed in Critical failure mitigations M1.
2. **Stale reload rolls back programs.** The quiet reload on `visibilitychange` can land after a create and restore the old list and version, so the next write gets a false 409. Fixed in M2.
3. **Wrong validation text.** `normalize`'s messages mention steps and entries. Fixed in M3.

## What exists today (read at `9db5c7f`)

- `entries` holds one row per date with `protein`, `fat`, `carbs` (numeric, null on "нет данных" days, `nutrition_status = 'missing'`). No targets of any kind are stored.
- Numbers travel as normalised decimal strings (`diary.normalize`: at most 3 fraction digits, no leading or trailing zeros).
- Every write names a version; a moved version is `entity.ErrConflict` → 409 with a Russian message (`httpapi.fail`).
- All metrics (TDEE, deficit, 7-day averages) are computed in the browser from the full entry list. There are no JS tests and no build step; CSP forbids inline script and style.
- Layout: `entity/diary` (types and rules), `usecase/diary` (one `UseCase` with a small `iStore`), `adapter/store` (all SQL, one transaction per method), `api/httpapi` (JSON handlers, `iDiary`).

## Decisions (2026-12-21)

| # | Question | Decision | Why |
|---|---|---|---|
| P1 | Which nutrients have norms | Protein, fat, carbs only; no calorie norm | The trainer's breakdown is БЖУ; the actual values are already recorded |
| P2 | Same every day or by day type | A separate Б/Ж/У set for each weekday (Mon–Sun) | The trainer's breakdown differs by weekday |
| P3 | Norm shape | One target per value; show actual, target and signed difference | Matches how the trainer writes it |
| P4 | Where shown | Today card, history table, day form while typing | User choice |
| P5 | Which days a version covers | The user picks a start date (default today); a version applies from it until the next version's start | Plans often start on a set day, e.g. next Monday |
| P6 | Off-norm marking | Always show the difference; colour values more than 10% off (under/over) | Signal without noise |
| P7 | Where programs are edited | A separate "Программа тренера" tab: current grid, new-version form, list of all versions | Started as a section on the "Ключевые метрики" tab; moved to its own tab, like "Дневник" and "Графики" |
| P8 | Blank cells | Not allowed: all 21 numbers required | The trainer always gives all of them |
| P9 | Same start date as an existing version | Rejected | Every start date names exactly one version |
| P10 | Deleting a version | Allowed; a copy is kept in `program_history` | Fixes a wrong start date or a typo (delete, then save again) |
| P11 | Allowed start dates | Any date; past dates re-judge those days, a future one shows as upcoming | Flexibility |
| E1 | Where the norm and difference are computed | In the browser | Same as all other metrics; the day form needs norms for unsaved dates anyway |
| E2 | Two windows | Own counter `program_version`; create and delete name the version they saw, 409 when it moved | Same as `preferences` |
| E3 | API | Separate `GET/POST /api/programs`, `DELETE /api/programs/{start_date}` | Same as `/api/preferences` |
| E4 | Storage of the 21 numbers | One `jsonb` column per version, shape checked by the Go entity | User choice |
| R1 | Typo'd far start date (Skeptic) | Any date still allowed; a start more than 60 days from today asks for confirmation before saving ("Начать с 01.03.2016? Это пересчитает прошлые дни.") | Keeps P11, catches typos |
| R2 | Entering 21 numbers (First-principles) | Each row from Tuesday has a "copy from the previous day" button | Trainer's weekdays often repeat |
| R3 | Fixing a typo (critics) | Unchanged: delete, then save again (P9, P10) | Form prefill makes it cheap enough |

Stated assumptions (not asked; conventional or clear from the code):
- A norm is a positive decimal with at most 3 fraction digits, normalised like entry numbers. Zero is refused: "±10% of 0" has no meaning.
- Weekday of a date is its ISO weekday (Mon = 1 … Sun = 7) of the calendar date, timezone-free.
- "Today" is the browser's local date, as the today card already does (`localISO`).
- "Нет данных" days and days before the first version show no comparison.
- The new-version form is prefilled with the version in force on the chosen start date, since a new version usually changes a few numbers.

## Prior art

- Cronometer's [Macro Scheduler](https://cronometer.com/blog/target-scheduler) and MacroFactor's [manual programs](https://help.macrofactorapp.com/en/articles/91-program-styles) set targets per weekday: P2 is a known convention.
- Cronometer rewrites past days' targets when targets change, a long-standing complaint ([1](https://forums.cronometer.com/discussion/6502/macronutrient-target-changes-affecting-past-days), [2](https://forums.cronometer.com/discussion/3851/make-target-setting-changes-forward-looking-and-not-retrospective), [3](https://forums.cronometer.com/discussion/2374/save-historical-goals)). Dated versions avoid it by design.
- Effective-dated rows with only a start date, the end derived from the next row ([lead()](https://neon.tech/docs/functions/window-lead)), versus stored ranges with an exclusion constraint ([atomicobject](https://spin.atomicobject.com/versioned-records-prevent-overlaps/)). With one global timeline and a unique start date, overlaps and gaps are impossible, so start-only is enough.
- In this repo: `entry_history` (jsonb copy before a change), version counters with 409, browser-side metrics.

## Topology and data flow

No new process, worker, env variable or external call.

```
page load ──GET /api/entries──▶ (unchanged)
          └─GET /api/programs─▶ usecase.Programs ─▶ store.ListPrograms ─▶ programs + program_version
browser: Norms.forDate(date) = latest version with start_date ≤ date, its weekday's Б/Ж/У
         → today card, history rows, day-form hints

POST /api/programs {program, version}
   ─▶ diary.NewProgram (validate) ─▶ store.CreateProgram: bump program_version from version; insert
   ─▶ store.ListPrograms ─▶ {programs, version}
DELETE /api/programs/{start_date} {version}
   ─▶ store.DeleteProgram: bump program_version; copy row to program_history; delete
   ─▶ store.ListPrograms ─▶ {programs, version}
```

## Critical failure mitigations

- **M1 Weekday from parts.** `norms.js` splits `YYYY-MM-DD` and takes `new Date(Date.UTC(y, m-1, d)).getUTCDay()`, mapped to Mon = 0 … Sun = 6. Never `new Date(string)` with local getters.
- **M2 Programs have their own generation guard.** `programsGeneration` increments on every create or delete; a load whose generation moved meanwhile is dropped (the same rule `refresh` uses for entries). The quiet `visibilitychange` reload also reloads programs.
- **M3 Parsing apart from messages.** `entity/diary` gets `parseDecimal(raw) (string, error-kind)`, used by `normalize` (messages unchanged, entry tests unchanged) and by `NewProgram` with its own messages.
- **M4 Atomic writes.** Create and delete bump `program_version` first (row lock serialises them); any later error (23505, 0 rows) returns from the `withTx` function, so the bump rolls back. e2e test: a duplicate leaves the version unchanged.
- **M5 Strict read.** `ListPrograms` decodes `norms` with `DisallowUnknownFields`, requires 7 days with 3 non-empty values; anything else is an error (500, logged), not a silently partial norm.
- **M6 Path date validated.** `DeleteProgram` parses `{start_date}` as `YYYY-MM-DD` in the usecase (via the entity's date rule) before the store; a bad one is 400.
- **M7 Exact boundary.** Differences are computed in integer thousandths: off-norm when `|actual − target| × 10 > target`.
- **M8 No colour-only signal.** Under/over cells carry a text label ("недобор"/"перебор") for screen readers and a sign on the number.

## Schema: `migrations/002_programs.sql`

```sql
-- The trainer's БЖУ programs. A version applies from start_date until the
-- next version's start_date. norms is 7 objects, Monday first:
-- {"protein": "160", "fat": "70", "carbs": "250"} (normalised decimals).
create table programs (
  start_date date primary key,
  norms      jsonb not null check (case when jsonb_typeof(norms) = 'array' then jsonb_array_length(norms) = 7 else false end),
  created_at timestamptz not null default now()
);
alter table programs enable row level security;

-- A deleted version, kept forever.
create table program_history (
  id         bigint generated always as identity primary key,
  start_date date not null,
  old        jsonb not null,
  deleted_at timestamptz not null default now()
);
alter table program_history enable row level security;

-- Bumped by every create and delete; a write names the version it saw.
create table program_version (
  id      int primary key check (id = 1),
  version bigint not null check (version >= 0)
);
insert into program_version (id, version) values (1, 0);
alter table program_version enable row level security;
```

(`case`, because SQL does not promise `and` short-circuits, and `jsonb_array_length` raises on a non-array.)

## Packages and files

| Layer | File | What |
|---|---|---|
| entity | `entity/diary/program.go` (+ `_test.go`) | `DayNorm{Protein, Fat, Carbs string}`, `Program{StartDate string; Days []DayNorm}`, `ProgramInput`, `NewProgram`, `Programs{List []Program; Version int64}` |
| entity | `entity/entity.go` | `ErrAlreadyExists` |
| adapter | `adapter/store/programs.go`, `queries.go` | `ListPrograms`, `CreateProgram`, `DeleteProgram` |
| usecase | `usecase/diary/programs.go` (+ tests), `diary.go` | `Programs`, `CreateProgram`, `DeleteProgram`; `iStore` grows by 3 methods; `make mocks` |
| api | `api/httpapi/programs.go`, `routes.go`, `diary.go` | 3 handlers; `iDiary` grows; `fail` maps `ErrNotFound` → 404, `ErrAlreadyExists` → 409 |
| web | `web/static/norms.js` (new), `app.js`, `index.html`, `app.css` | norm lookup and judging, programs section, hints, history/today markers |

## API

- `GET /api/programs` → `{"programs": [{"start_date": "2026-12-21", "days": [{"protein": "160", "fat": "70", "carbs": "250"}, … 7]}], "version": 3}`, oldest first.
- `POST /api/programs` body `{"program": {"start_date": …, "days": […7]}, "version": 3}` → same shape as GET. 400 `invalid_input` on a broken rule, 409 `conflict` on a moved version, 409 `already_exists` on a taken start date.
- `DELETE /api/programs/{start_date}` body `{"version": 3}` → same shape. 404 when the version doesn't exist, 409 on a moved version.

## Steps

1. **Migration** `002_programs.sql` as above.
2. **Entity** `parseDecimal` split out of `normalize` (M3; existing entry tests must pass unchanged). `NewProgram`: valid `YYYY-MM-DD` start date; exactly 7 days; each value normalised and > 0, with norm-specific messages ("Заполните Б, Ж и У для всех семи дней.", "Норма должна быть больше нуля…"). Table tests.
3. **Store** `ListPrograms` (read-only, `readSnapshot`, strict decode M5), `CreateProgram` (bump, insert; 23505 → `ErrAlreadyExists`), `DeleteProgram` (bump; `insert into program_history … select`; delete; 0 rows → `ErrNotFound`). e2e tests, including M4.
4. **Usecase** three methods, each write followed by a reload of the list; the delete date checked first (M6); mocks; table tests.
5. **HTTP** handlers and routes; route tests for 200/400/404/409, and a cross-origin POST and DELETE refused with 403.
6. **Web**
   - `norms.js`: `Norms.set(list)`, `Norms.forDate(date)` → `{protein, fat, carbs, startDate}` or null (weekday per M1); `Norms.judge(actual, target)` → `{diff, state: 'ok'|'under'|'over'}` per M7.
   - Load `/api/programs` in parallel with entries, under its own generation guard (M2); on failure, comparisons are hidden and the programs section shows the error with a retry.
   - Today card: a "БЖУ к норме" stat with actual / norm and difference for each value.
   - History: under each Б/Ж/У value, the signed difference; `under`/`over` class beyond 10%, plus a text label for screen readers.
   - Day form: under each Б/Ж/У input, "норма 160 г · осталось 8 г" or "перебор 12 г", updated on input and date change; hidden for "нет данных" or no norm.
   - Programs section: the version in force today as a 7×3 table with "действует с …"; all versions with their ranges ("с 01.12 по 14.12", "действует", "с 05.01 — запланирована") and a delete button (confirm); the new-version form (start date, 7×3 inputs, prefilled; a "copy from the previous day" button on each row from Tuesday (R2); a confirmation when the start date is more than 60 days from today (R1)).

## Verification

- `go build ./... && go vet ./... && go vet -tags e2e ./... && go test ./...` pass; `make e2e` against local `postgres:17` passes.
- Saving a version on 2026-12-15 and another on 2026-12-22: the history shows 14–21 Dec against the first, 22 Dec on against the second; days before 15 Dec show no comparison.
- A second save with the same start date is refused with a clear message; deleting the 22 Dec version makes the first cover those days, and `program_history` holds the deleted row.
- Two windows: a create in a stale window gets 409 and a reload hint.
- Values at exactly ±10% are not coloured; 10.1% is (M7).
- With the system timezone set to America/Los_Angeles, Monday 2026-12-21 shows Monday's norm (M1).
- Create a version, switch tabs away and back: the list keeps it and the next delete succeeds (M2).
- A cross-origin POST or DELETE to `/api/programs` is 403.
- A start date 61 days from today asks for confirmation; 60 days does not (R1). "Copy from the previous day" on Wednesday copies Tuesday's three values (R2).

## Non-goals

Calorie norms; other nutrients; blank cells; per-day-type (training/rest) norms; editing a version in place; weekly adherence summaries; importing a program from text.

## Change control

This plan is the contract once approved. A **principal change** is anything that would alter a decision or stated assumption, the schema, what the API sends or the UI shows, a tuning number (the 10% threshold, limits), the topology, or the scope or order of the steps, the definition of done or the non-goals. For one: stop before writing code that depends on it, ask one `AskUserQuestion` batch (what the plan says, what was found, the options, always including "keep the plan as written"), implement only the answer, log it below and update every section it touches. A step with an open principal change is not done. **Minor changes** (file placement within the layout, names, internal helpers, test-only changes, wording) are just logged. When unsure, treat a change as principal.

### Change log

2026-12-21, implementation (all minor unless marked):
- Entity: the date rule moved out of `NewEntry` into exported `diary.CheckDate`, used by `NewProgram` and by the usecase's delete (M6). `diary.WeekDays = 7`. `parseDecimal` returns `(string, decimalFault)`; entry messages and tests unchanged.
- Messages: zero or over 10 000 000 is "Норма должна быть больше нуля и не больше 10 000 000 г."; `fail` gives 404 `not_found` "Запись не найдена: возможно, её уже удалили в другом окне. Обновите страницу." and 409 `already_exists` "Запись с такой датой уже есть. Обновите страницу и проверьте данные." The page checks a taken start date itself first, with the specific message "Версия с ДД.ММ.ГГГГ уже есть. Чтобы изменить её, удалите эту версию и сохраните заново."
- M2 tightened: `programsGeneration` moves when a write starts and again when it ends, so a reload started during the write is dropped too.
- `request()` in `app.js` attaches the API's `error` code to the thrown error (used to offer "Загрузить заново" on `conflict`/`not_found`).
- UI wording and layout: the versions list is newest first, with full dates (`с 15.12.2026 по 21.12.2026`); a start more than 60 days ahead asks "Начать с …? Версия начнёт действовать только через N дней." (the past wording is as in R1); the form prefill stops once a value is edited; day-form hints are not coloured and say "ровно норма" when equal; a footnote under the history explains the differences and colours; the today strip's columns size to the number of stats (4 or 5).
- Judgement call, kept by the user on 2026-12-21: a failed *quiet* reload of programs keeps the norms already loaded and shows the error with a retry; only a failed first load hides comparisons. Same rule as the entries' quiet refresh.
- e2e: the migration count check expects 2.
