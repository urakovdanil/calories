# Calorie tracker (Go)

Go service: a personal food and activity diary. HTTP API + embedded web page -> Postgres (pgx) on the shared Supabase project, schema `calorie`, role `calorie_app`.
Layout: clean architecture under `internal/app/{entity,usecase,adapter,api,infrastructure}`; `internal/app/arch_test.go` enforces the layer rules.
The frontend is plain HTML/JS/CSS in `web/static`, embedded as is (no build step, no npm). Its CSP allows no inline script or style.

## Skill routing

- Any code change: follow `karpathy-guidelines` (state assumptions, surgical diffs, verifiable goals).
- New or changed Go code: use `clean-architecture-go`, including its layout, dependency rule, file conventions and naming.
  Exceptions: HTTP+JSON transport, not gRPC/proto; no `vN` directories; no validator library (constructors check `Settings` by hand); no read/write role pools; `log/slog`, not a logger wrapper; ignore `make lint`.
- Go tests: use `unit-testing-go` for table-driven tests, `t.Parallel()` and fixed times.
  This repo uses stdlib `testing` with expected output written inline in the test table (no golden files). Mocks are mockery v2.53.8 (`.mockery.yaml`, `make mocks`) with testify `require`/`mock`; generated `mocks/` folders are committed and never edited by hand.
- Feature requests, architecture proposals or `*-PLAN.md` drafts: use `feature-planning` (`/plan`): product interview, prior-art research, engineering interview, draft, critics, resolution (`/plan arch` skips the product interview for purely technical changes).

## Database

- All SQL lives in `internal/app/adapter/store`; each method is one transaction (`withTx`). Usecases see only small interfaces.
- Schema changes are forward-only migrations in `internal/app/infrastructure/postgres/migrations` (`NNN_name.sql`, unqualified names, RLS on every new table), applied by the app at startup.
- Every write to `entries` bumps `data_version` in the same transaction; a save names the version it was based on (409 when it moved).
- Production is queried by hand only read-only (see README).

## Reading code

- Default: read directly. `grep`/`go list` to locate, then `Read` with `offset`/`limit`; don't re-read files just written.
- Use the `Explore` agent only for broad sweeps where just the conclusion matters, never for code about to be edited.

## Verify

`go build ./... && go vet ./... && go test ./...`.
Store or migration changes also need `make e2e` against a local `postgres:17` (`TEST_DATABASE_URL`, see README). Code behind the `e2e` build tag: `go vet -tags e2e ./...`.
