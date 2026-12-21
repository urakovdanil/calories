-- The diary: one row per date. Numbers are kept exactly as entered
-- (numeric, normalised by the entity before insert). Nutrition values are
-- null exactly when the day's nutrition is unknown (restaurant or delivery).
create table entries (
  date             date primary key,
  weight           numeric not null check (weight > 0 and weight <= 10000000),
  calories         numeric check (calories >= 0 and calories <= 10000000),
  protein          numeric check (protein >= 0 and protein <= 10000000),
  fat              numeric check (fat >= 0 and fat <= 10000000),
  carbs            numeric check (carbs >= 0 and carbs <= 10000000),
  steps            integer not null check (steps >= 0),
  training         text not null check (char_length(training) between 1 and 160 and training !~ '[|\r\n]'),
  nutrition_status text not null check (nutrition_status in ('tracked', 'missing')),
  updated_at       timestamptz not null default now(),
  check (
    (nutrition_status = 'tracked' and calories is not null and protein is not null and fat is not null and carbs is not null)
    or (nutrition_status = 'missing' and calories is null and protein is null and fat is null and carbs is null)
  )
);
alter table entries enable row level security;

-- The previous version of a day, written before every overwrite. Kept forever.
create table entry_history (
  id          bigint generated always as identity primary key,
  date        date not null,
  old         jsonb not null,
  replaced_at timestamptz not null default now()
);
create index entry_history_date on entry_history (date);
alter table entry_history enable row level security;

-- One counter for the whole diary, bumped in the transaction of every write
-- to entries. A save names the version it was based on; a mismatch is a
-- conflict (the history changed in another window).
create table data_version (
  id      int primary key check (id = 1),
  version bigint not null check (version >= 0)
);
insert into data_version (id, version) values (1, 0);
alter table data_version enable row level security;

-- The order of the key-metric tiles, with its own version for the same
-- conflict check.
create table preferences (
  id           int primary key check (id = 1),
  metric_order jsonb not null check (jsonb_typeof(metric_order) = 'array'),
  version      bigint not null check (version >= 0)
);
insert into preferences (id, metric_order, version)
values (1, '["weight", "tdee", "deficit", "macros", "training", "goal"]', 0);
alter table preferences enable row level security;
