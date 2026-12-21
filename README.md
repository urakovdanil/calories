# Food and activity diary

A Go server with the diary page built into one binary. The data lives in Postgres: schema `calorie` in the Supabase project shared with tg_scraper_web and real-estate. Everything except `/login` and `/healthz` requires a login.

## Run locally

```sh
make dev-user   # once: writes .env.local with a generated user "dev" and prints its password
                # then add DATABASE_URL to .env.local (Supabase, or a local Postgres, see Tests)
make run        # builds and serves http://127.0.0.1:8080
```

With a local Postgres, also put `DATABASE_ALLOW_LOCAL=1` in `.env.local` and create the schema once: `create schema calorie;`.

## Settings

| Variable | Meaning |
|---|---|
| `DATABASE_URL` | Required. `postgresql://calorie_app.<ref>:<password>@aws-….pooler.supabase.com:5432/postgres` (Session pooler, port 5432). The server refuses the direct `db.<ref>.supabase.co` host, port 6543, any other Supabase role, and localhost unless `DATABASE_ALLOW_LOCAL=1`. |
| `USERS` | Required. `name:argon2id-hash` entries separated by `;`. Make one with `make user NAME=<name>`, which prints a generated password and the entry. |
| `SESSION_KEY` | Required. A random string of at least 32 characters that signs the session cookies. Render generates it. |
| `SESSION_TTL` | Session lifetime, `168h` by default. It renews while you use the app, and a session always ends 30 days after login. |
| `TRUSTED_PROXY_HOPS` | `1` on Render, `0` when the server is reached directly. Login rate limiting is per client IP. |
| `COOKIE_INSECURE_LOCALHOST` | `1` drops the `Secure` cookie flag for plain HTTP. Allowed only with `HOST=127.0.0.1`. |
| `LOG_LEVEL`, `HOST`, `PORT` | Optional. Defaults are `info`, all interfaces and `8080`. |

**Sign everyone out:** change `SESSION_KEY`. **Change your password:** run `make user NAME=<you>` again and replace your `USERS` entry. Both take effect on the next deploy. Logins are rate-limited in memory: 5 failures per IP and name per 10 minutes, 30 per IP, and 20 per name per hour.

## Data

- `entries`: one row per date. Numbers are stored exactly as entered. Calories and macros are null when the day is marked "no data (restaurant or delivery)".
- `entry_history`: the previous version of a day, written before every overwrite and kept forever. It replaces the old `backups/` folder.
- `data_version` and the version in `preferences` make a save from a stale window fail with a 409 ("История изменилась в другом окне") instead of overwriting.
- `preferences`: the order of the key-metric tiles.

Schema changes ship as migrations in `internal/app/infrastructure/postgres/migrations`, which the server applies at startup. Never edit a migration that has run in production; add the next number instead.

## Supabase setup (once)

1. Generate a password: `openssl rand -hex 24`.
2. Put it into `db/setup.sql` (locally only, never committed), then run the script in Dashboard → SQL Editor as `postgres`. Both check queries at the end must show `false` everywhere.
3. Keep `calorie` out of Settings → Data API → Exposed schemas.
4. Copy the Session pooler URL (Connect → Session pooler) and change its user to `calorie_app.<project-ref>`. That URL is `DATABASE_URL`.

## Deploy (Render)

`render.yaml` is a Blueprint for a Docker web service. Create it from the Blueprint, then set `USERS` and `DATABASE_URL` in the dashboard. Health check: `/healthz`. On the free plan the service sleeps when idle; the first request after that takes about a minute.

## Move the history from the old tracker (once)

The old tracker's live data is in the Docker volume `nutrition-tracker-data`, not in the `statistics.md` in this folder (that copy stops at 2026-11-06).

```sh
docker stop $(docker ps -q --filter volume=nutrition-tracker-data)   # freeze the old tracker: no more edits there
docker run --rm -v nutrition-tracker-data:/data:ro postgres:17 cat /data/statistics.md > statistics-final.md
go run ./cmd/import -dry-run -file statistics-final.md        # parse and check only; prints the number of dates
make import FILE=statistics-final.md                          # needs DATABASE_URL in .env.local
```

The import adds the dates the database lacks and skips the ones already stored with the same values, so running it again is safe. If a date is stored with different values it stops before writing anything and names the dates. The tile order is not imported; it starts from the default.

## Query production (read only)

```sh
set -a && . ./.env.local && set +a      # DATABASE_URL, never echoed
docker run --rm -i -e DATABASE_URL postgres:17 sh -c 'psql "$DATABASE_URL" -X -q' <<'SQL'
begin transaction read only;
select max(version) from migrations;
select count(*), min(date), max(date) from entries;
rollback;
SQL
```

The role's `statement_timeout` is 5 s and its `connection limit` is 8 (two instances during a deploy × 3, plus one psql). Before a risky migration, take a `pg_dump --schema=calorie` from the same container: the free plan has no point-in-time recovery.

## Tests

```sh
make test                                                    # unit tests, no database
docker run -d --rm --name pg-test -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=x postgres:17
export TEST_DATABASE_URL='postgresql://postgres:x@127.0.0.1:55432/postgres?sslmode=disable'
make e2e                                                     # store tests against real Postgres
```

Each e2e test migrates its own schema from empty and drops it afterwards. The tests refuse a database URL that isn't on this machine.
