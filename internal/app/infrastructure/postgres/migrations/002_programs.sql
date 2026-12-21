-- The trainer's БЖУ programs. A version applies from start_date until the
-- next version's start_date. norms is 7 objects, Monday first:
-- {"protein": "160", "fat": "70", "carbs": "250"} (normalised decimals).
-- (case, because SQL does not promise that and short-circuits, and
-- jsonb_array_length raises on a non-array.)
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
