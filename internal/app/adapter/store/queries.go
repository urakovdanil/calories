package store

// Every SQL statement of the store. Statements are unqualified: search_path
// points at the app's schema.

const qListEntries = `select to_char(date, 'YYYY-MM-DD'), weight::text,
  coalesce(calories::text, ''), coalesce(protein::text, ''), coalesce(fat::text, ''), coalesce(carbs::text, ''),
  steps::text, training, nutrition_status
from entries order by date desc`

const qDataVersion = `select version from data_version where id = 1`

// qBumpVersion moves the diary version on, only from the expected one. The
// row lock it takes serialises every write.
const qBumpVersion = `update data_version set version = version + 1 where id = 1 and version = $1 returning version`

// qSaveHistory keeps the day's previous version, if there is one.
const qSaveHistory = `insert into entry_history (date, old)
select date, to_jsonb(e) - 'date' from entries e where date = $1::text::date`

const qUpsertEntry = `insert into entries (date, weight, calories, protein, fat, carbs, steps, training, nutrition_status, updated_at)
values ($1::text::date, $2::text::numeric, nullif($3, '')::numeric, nullif($4, '')::numeric, nullif($5, '')::numeric,
  nullif($6, '')::numeric, $7::text::integer, $8, $9, now())
on conflict (date) do update set weight = excluded.weight, calories = excluded.calories, protein = excluded.protein,
  fat = excluded.fat, carbs = excluded.carbs, steps = excluded.steps, training = excluded.training,
  nutrition_status = excluded.nutrition_status, updated_at = excluded.updated_at`

const qInsertEntry = `insert into entries (date, weight, calories, protein, fat, carbs, steps, training, nutrition_status)
values ($1::text::date, $2::text::numeric, nullif($3, '')::numeric, nullif($4, '')::numeric, nullif($5, '')::numeric,
  nullif($6, '')::numeric, $7::text::integer, $8, $9)`

const qGetPreferences = `select metric_order, version from preferences where id = 1`

const qSavePreferences = `update preferences set metric_order = $1::text::jsonb, version = version + 1
where id = 1 and version = $2 returning version`

const qListPrograms = `select to_char(start_date, 'YYYY-MM-DD'), norms from programs order by start_date`

const qProgramVersion = `select version from program_version where id = 1`

// qBumpProgramVersion moves the programs' version on, only from the expected
// one. The row lock it takes serialises every program write.
const qBumpProgramVersion = `update program_version set version = version + 1 where id = 1 and version = $1 returning version`

const qInsertProgram = `insert into programs (start_date, norms) values ($1::text::date, $2::text::jsonb)`

// qSaveProgramHistory keeps a copy of the version about to be deleted.
const qSaveProgramHistory = `insert into program_history (start_date, old)
select start_date, to_jsonb(p) - 'start_date' from programs p where start_date = $1::text::date`

const qDeleteProgram = `delete from programs where start_date = $1::text::date`
