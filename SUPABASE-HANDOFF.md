# Supabase integration handoff

2026-12-21

## Purpose and scope

Use Supabase as plain managed Postgres. The app gets its own schema and its own login role in a shared Supabase project, and connects through the session pooler over verified TLS. Supabase's Data API, Auth and client SDKs are not used.

This handoff is for an engineer or agent adding a database to a Go service that kept no state between restarts. It describes the pattern used in the real-estate service (copied from tg_scraper_web), with the code paths to copy from.

End state:

- Startup connects, migrates and loads its state, or exits with a clear error that never contains the password.
- Schema changes ship as embedded, forward-only SQL migrations that the app applies at startup.
- All SQL lives in one adapter package behind interfaces, so usecases and their unit tests never touch Postgres.
- Production is reachable read-only from a laptop for debugging.

## Decisions to make first

Settle these before writing code. The right column is what the real-estate service chose and why.

| Decision | Choice in the real-estate service | Why |
| --- | --- | --- |
| Project | Share an existing Supabase project (tg_scraper_web's) | The free plan limits projects; schemas and roles give enough isolation |
| Isolation | Own schema `realestate`, owned by own role `realestate_app` | Neither app can read the other's tables; separate password and connection limit |
| Access path | Direct SQL from the Go server with pgx v5 | No Data API exposure, no RLS policies to get right, no client keys in the browser |
| Endpoint | Session pooler, `*.pooler.supabase.com:5432` | The direct `db.<ref>.supabase.co` host is IPv6-only on the free plan; the transaction pooler (6543) breaks session settings and prepared statements |
| TLS | verify-full against the embedded Supabase root CA, no fallback to plain | The pooler's certificate is signed by Supabase's own CA, not a public one |
| Row-level security | Enabled on every table, no policies | Denies everyone except the owner role, which bypasses RLS; a schema exposed by mistake still leaks nothing |
| Database down | First phase: optional, with the old stateless data as fallback. Now: `DATABASE_URL` is required and startup fails without it | A fallback is cheap while the DB holds copies; once it holds state nothing else has (accounts, sessions), failing fast is safer than serving a half-working app |
| What to store | Only what must survive a restart or be shared between instances | In-memory caches stay in memory; the DB is the source they reload from |

One open question for the new app: will it run more than one instance? If yes, every background job needs a lock or claim in the database (see "From stateless to stateful").

## Supabase project setup

One SQL script, run once by a person as `postgres` in Dashboard → SQL Editor, creates the role and schema. Commit it as `db/setup.sql` with a placeholder password. The real-estate version is the template; replace `myapp` below with the new app's name.

```sql
-- password: openssl rand -hex 24 (hex needs no URL encoding); never commit it
create role myapp_app with login noinherit nocreatedb nocreaterole
  connection limit 10   -- 2 instances during a deploy x maxConns 3, plus psql or a CLI
  password 'REPLACE_WITH_RANDOM_HEX_PASSWORD';
grant myapp_app to postgres;   -- lets postgres create a schema owned by it

create schema myapp authorization myapp_app;
revoke all on schema myapp from public, anon, authenticated;
alter default privileges for role myapp_app in schema myapp revoke all on tables    from public, anon, authenticated;
alter default privileges for role myapp_app in schema myapp revoke all on sequences from public, anon, authenticated;
alter default privileges for role myapp_app in schema myapp revoke all on functions from public, anon, authenticated;

alter role myapp_app set search_path = myapp;
alter role myapp_app set statement_timeout = '5s';
alter role myapp_app set lock_timeout = '3s';
alter role myapp_app set idle_in_transaction_session_timeout = '30s';

-- check: expect myapp | myapp_app | false | false
select n.nspname, pg_get_userbyid(n.nspowner),
       has_schema_privilege('anon', 'myapp', 'usage'),
       has_schema_privilege('authenticated', 'myapp', 'usage')
from pg_namespace n where n.nspname = 'myapp';
```

Then, in the dashboard:

1. Keep the schema out of Settings → Data API → Exposed schemas.
2. Copy the Session pooler URL (Connect → Session pooler) and change its user to `myapp_app.<project-ref>`: `postgresql://myapp_app.<ref>:<password>@aws-….pooler.supabase.com:5432/postgres`.
3. If the project hosts other apps, add their roles to the check query: each role's `usage` on the other's schema must be `false`.

Size `connection limit` from the pool size: instances running during a deploy × `maxConns`, plus headroom for one human session. The real-estate service raised it from 5 to 10 when two instances overlapped during deploys.

## Connecting from Go

Copy `internal/app/infrastructure/postgres/postgres.go` and `supabase-root-2021.pem` from the real-estate repo, then rename the schema, role prefix and `application_name`. The package checks `DATABASE_URL` before it dials, so a misconfigured URL fails at startup with a message that names the fix.

`ParseURL` refuses these URLs:

| URL | Error tells the operator |
| --- | --- |
| `db.<ref>.supabase.co` (direct host) | IPv6-only on the free plan; use the Session pooler |
| `*.pooler.supabase.com` on a port other than 5432 | 6543 is the transaction pooler; use 5432 |
| Supabase user not `myapp_app.<ref>` (e.g. `postgres`) | Connect as the app role from `db/setup.sql` |
| `localhost` without `DATABASE_ALLOW_LOCAL=1` | Local databases are opt-in, for tests and e2e only |
| Any other host without `sslmode=verify-full` | Non-Supabase hosts must verify TLS |
| Missing user or password | Both are required |

What it sets on the pgx pool:

- TLS: `RootCAs` = the embedded Supabase root (CN=Supabase Root 2021 CA), `ServerName` = the pooler host, TLS 1.2 minimum, `Fallbacks = nil` so pgx never retries without TLS.
- `MaxConns = 3`, connect timeout 5 s.
- Runtime params: `search_path` = the schema, `application_name`, `statement_timeout` 5 s, `lock_timeout` 3 s, `idle_in_transaction_session_timeout` 30 s. These repeat the role defaults, so the limits hold on any Postgres.

`postgres.Open(ctx, url, schema, allowLocal)` builds the pool, pings, runs migrations and returns a `*Client`. Every error it returns goes through `Client.Wrap`, which strips the password (plain and URL-encoded) from the text and keeps the original for `errors.Is`. Log `err.Error()` only.

Config and secrets:

- `DATABASE_URL` comes from the environment only: `.env.local` (gitignored) for local runs, the host's secret store in production.
- Check it in the server's config loader, next to the other env vars, so a missing value fails before anything starts.
- Give each app its own password. Rotate by changing the role's password in the SQL Editor, then the env var.

## Migrations

The app migrates itself at startup from SQL files embedded in the binary; there is no migration CLI and no manual step after `db/setup.sql`. Copy `internal/app/infrastructure/postgres/migrate.go` and a `migrations/` folder next to it.

Rules the code enforces:

- Files are named `NNN_name.sql` and numbered 1..n with no gaps; a bad name or a gap fails startup.
- All pending files run in one transaction, so a failed migration leaves the schema unchanged.
- The transaction first takes `pg_advisory_xact_lock(hashtext(schema + ".migrate"))`. Two instances starting during a deploy migrate one after the other, and two apps in one project never share a lock key.
- Applied versions go in a `migrations` table (version, name, applied_at), which also gets RLS enabled.
- If the database is at a higher version than the build knows, startup fails. An old instance never runs against a schema it doesn't understand.

Rules for writing them:

- Statements are unqualified (`create table runs`); `search_path` puts them in the app's schema. The same files then work in a throwaway test schema.
- Forward-only: never edit a migration that has run in production; fix it with the next number.
- Every new table gets `alter table … enable row level security;` and no policies.
- Put constraints in the schema (`check`, `unique`, foreign keys), not only in Go. They are the last guard against a bug that writes bad rows.
- A migration and the code that needs it ship together. Keep each migration compatible with the previous build for the minute both run during a deploy: add columns with defaults, drop them one release later.

The real-estate service is at migration 010; `001_init.sql` is a reasonable model for a first file.

## Code layout

All SQL lives in one adapter package, `adapter/store`; nothing else imports pgx except the infrastructure package that owns the pool. Usecases declare the store methods they need as small interfaces, so they never see Postgres types.

| Package | Holds | Depends on |
| --- | --- | --- |
| `infrastructure/postgres` | `Client{pool, schema, secret}`, `ParseURL`, `Open`, migrations, the CA file, `Wrap` | pgx |
| `adapter/store` | `Storage`; `withTx`; `queries.go` with every SQL string; one file per method, named after it (`claim_checks.go`) | `entity/*`, pgx, and the client through its own `iDB` interface |
| `usecase/*` | Business steps; an unexported interface per dependency (`iVerifierStore`) with mockery mocks | `entity/*` only |
| `entity/*` | Plain types and rules (`verify.Claim`, `ErrNotFound`) | nothing |
| `cmd/server` | Wiring: `postgres.Open` → `store.New` → usecases → workers and HTTP | everything |

Only adapter/store writes SQL, and only the pool reaches Supabase:

```
Go server process
  usecase/*                      adapter/store                    infrastructure/postgres
  small store interface    ──▶   all SQL, one tx per method ──▶   pool, TLS, timeouts,
  unit tests use mocks           pgx errors → entity errors       scrubbing, migrations
                                                                          │
                                                                          │ DATABASE_URL
                                                                          ▼
Supabase project (can be shared)
  schema myapp                                                    Session pooler :5432
  owned by myapp_app       ◀──────────────────────────────────    verify-full TLS, Supabase CA
  RLS on, no policies, no Data API                                user myapp_app.<ref>
```

A request flows left to right through the process, then down through the pooler into the app's own schema.

`internal/app/arch_test.go` enforces this: it fails if a package outside `adapter/store` calls `Client.Pool()` or if a layer imports one it shouldn't.

Transactions:

- Every `Storage` method runs in exactly one transaction through `withTx`, which rolls back on error, commits otherwise, and scrubs the error. No transaction crosses a method boundary, so usecases never hold one open across an HTTP call.
- A method that does a bulk load raises its own limit with `set local statement_timeout = '60s'`; the 5 s default stays for everything else.
- Work that must not run twice at once takes a transaction-scoped advisory lock keyed by schema + suffix, e.g. `pg_advisory_xact_lock(hashtext('realestate.import'))`. It is released at commit, so a crashed instance can't leave it held.
- Store methods map `pgx.ErrNoRows` and constraint violations to entity errors (`entity.ErrNotFound`); usecases branch on those, never on pgx errors.

## From stateless to stateful

The database becomes the one source of truth, and each instance keeps an in-memory copy it reloads from it. That keeps the request path as fast as the stateless app's. It also means every write is safe on several instances at once.

Startup order in `cmd/server/main.go`:

1. Load and check config, `DATABASE_URL` included; exit on any error.
2. `postgres.Open` with a 30 s timeout: connect, ping, migrate.
3. `store.New`, then the usecases that take the store.
4. First load of each in-memory copy (`FirstLoad`), before the HTTP server listens. A failed first load stops startup instead of serving empty data.
5. Start the background workers, then the HTTP server.

Keeping copies current:

- **Periodic reload** for bulky read-mostly data: the market dataset reloads every 10 min (`RELOAD_EVERY`, minimum 1 min) in `worker/refresh`. A failed reload keeps the last good copy and marks it stale.
- **Version poll** for small data that must change quickly, such as accounts: every write to it bumps a counter row in the same transaction, and `worker/accounts` polls that counter every 30 s and reloads when it moves. The Supabase pooler gives no LISTEN/NOTIFY to the app, so polling is the only cross-instance signal.

Writes that must be safe on several instances:

- **Idempotent imports.** A natural key with a `unique` constraint (`file_sha256`, `source_run_id`) turns a repeated import into a no-op.
- **Claims before side effects.** A worker reserves work in the database (`for update skip locked`, a status column) and commits before calling an external API. A lost response leaves the claim for a reconcile step to adopt or release later. Nothing is started twice.
- **Row locks for invariants.** Lock the parent row (`select … for update`) before checking a limit such as seats per org, so two requests can't both pass the check.
- **Advisory locks** only for whole jobs (import, migrate) with no natural row to lock.

State that should stay out of the database: request-scoped data, caches derivable from it, and secrets (env vars only).

## Testing

Two layers: fast unit tests that never touch a database, and e2e tests against a real, throwaway Postgres behind the `e2e` build tag. Supabase itself is never used by tests.

| Layer | What it covers | How | Run with |
| --- | --- | --- | --- |
| Usecase unit | Business logic, error branches | mockery mocks of the usecase's store interface | `go test ./...` |
| Store unit | SQL arguments, scanning, error mapping | mocks of `pgx.Tx`, `Rows`, `Row` (helpers `rowsOf`, `rowOf` in `adapter/store/helpers_test.go`) | `go test ./...` |
| `ParseURL` unit | Every refused URL and the pool settings | table-driven, no network | `go test ./...` |
| Store e2e | Real SQL, constraints, migrations from 001, locks | each test creates its own schema, runs `postgres.Open` on it, drops it in `t.Cleanup` | `make e2e` with `TEST_DATABASE_URL` set |

Local Postgres for e2e:

```sh
docker run -d --name pg-test -p 55432:5432 -e POSTGRES_PASSWORD=x postgres:17
export TEST_DATABASE_URL='postgresql://postgres:x@127.0.0.1:55432/postgres?sslmode=disable'
make e2e   # the tests open the pool with allowLocal=true themselves
```

Points that matter:

- A per-test schema exercises the same unqualified migrations the app runs, so the migration files get tested on every run.
- Binaries that reset or rewrite their database (the browser-suite kit) refuse any non-loopback host through `postgres.LocalDatabase`. That keeps a test from wiping production because of a wrong env var.
- Use `postgres:17` locally: the Supabase project runs 17.12.

## Operations

Production is queried by hand only read-only, from a throwaway `postgres:17` container, with the URL kept out of the terminal and shell history.

```sh
set -a && . ./.env.local && set +a      # DATABASE_URL, never echoed
docker run --rm -i -e DATABASE_URL postgres:17 sh -c 'psql "$DATABASE_URL" -X -q' <<'SQL'
begin transaction read only;
select count(*) from runs;
rollback;
SQL
```

- Wrap every ad-hoc query in `begin transaction read only; … rollback;`. A typo then cannot change production.
- The role's 5 s `statement_timeout` also applies to these sessions; raise it with `set local` inside the transaction for a heavy query.
- Count the session against the role's `connection limit` (10) when instances are deploying at the same time.
- Schema changes never go through psql: they are migrations, applied by the app.

Things to watch:

- Pool saturation: 3 connections per instance. A slow query holds one for up to 5 s before the timeout cancels it.
- Free-plan limits on database size and pausing after inactivity; check the project's Usage page.
- Backups: the free plan has no point-in-time recovery. Before a risky migration, take a `pg_dump --schema=myapp` from the same container.

## Pitfalls hit in the real-estate service

Each of these happened in this repo and cost a fix or a refactor. Avoiding them from day one is cheaper.

| Pitfall | What happened | Do instead |
| --- | --- | --- |
| Connection limit sized for one instance | The role had `connection limit 5`; a deploy runs two instances with 3 connections each, so the new one couldn't connect. Production was raised to 10 by hand on 2026-12-15 | Size it as instances during a deploy × `maxConns` + 1–2 for people |
| SQL spread outside the store | The ingest usecase and the domain package ran SQL on the pool, so their tests needed a live Postgres | Keep all SQL in `adapter/store`; enforce it with an architecture test from the first commit |
| Several statements without a transaction | A failure-recording method ran an upsert and an update separately | One transaction per store method, through `withTx` |
| Scrubbed errors as strings | `Scrub(err)` returned a string, so `errors.Is` stopped working upstream | Wrap the error: scrubbed text, original kept for `Unwrap` |
| Pool, CA and migrations in the storage type | One type mixed connection setup with queries and was hard to test | Split `infrastructure/postgres` (connection) from `adapter/store` (queries) |
| Expecting LISTEN/NOTIFY | Not available to the app through the Supabase pooler | Poll a version row for cross-instance changes |
| Heavy jobs under the dashboard timeout | Imports and dataset loads need more than 5 s | `set local statement_timeout` inside that one transaction (60 s import, 10 s dataset load) |
| Wrong pooler port or host | 6543 (transaction pooler) and the direct `db.*.supabase.co` host look valid but break later | `ParseURL` refuses both before dialling |

## Checklist

In order; each step is done when its check passes.

- [ ] Answer the decisions above, including how many instances run during a deploy.
- [ ] Write `db/setup.sql` for `myapp_app` / `myapp`, run it as `postgres` in the SQL Editor. Check: the final query returns `myapp | myapp_app | false | false`.
- [ ] Confirm the schema is not in Data API → Exposed schemas.
- [ ] Put the Session pooler URL with user `myapp_app.<ref>` in `.env.local` (gitignored) and in the host's secret store.
- [ ] Copy `infrastructure/postgres` (`postgres.go`, `migrate.go`, the PEM) and rename schema, role prefix and `application_name`. Check: `ParseURL` unit tests cover every refused URL.
- [ ] Write `migrations/001_init.sql` with RLS on every table. Check: a fresh e2e schema migrates from empty.
- [ ] Create `adapter/store` with `iDB`, `withTx` and one file per method; add the architecture test. Check: `go vet ./...` and the arch test pass.
- [ ] Add a store interface to each usecase that needs state, generate mocks, write unit tests. Check: `go test ./...` passes with no database.
- [ ] Wire startup: config → `postgres.Open` → `store.New` → first loads → workers → HTTP. Check: the server exits with a readable, password-free error when `DATABASE_URL` is wrong.
- [ ] Make every multi-instance write safe: unique keys, claims, row or advisory locks. Check: an e2e test runs the same job twice at once.
- [ ] Add e2e store tests behind the `e2e` tag. Check: `make e2e` passes against local `postgres:17`.
- [ ] Deploy. Check: a read-only psql session shows the `migrations` table at the expected version, and the app's connections appear under its `application_name` in `pg_stat_activity`.

Sources: `SUPABASE-PLAN.md`, `ARCH-PLAN.md`, `db/setup.sql`, `internal/app/infrastructure/postgres/` and `internal/app/adapter/store/` in the real-estate repo.
