package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Migrations are forward-only SQL files named NNN_name.sql, applied in order
// in one transaction under an advisory lock. Statements are unqualified: they
// land in the store's schema via search_path. (Same scheme as the real-estate service.)
//
//go:embed migrations/*.sql
var migrationFS embed.FS

// MigrateLockSuffix makes the advisory-lock key schema+suffix that serialises
// migrations across instances. Changing it lets an old and a new instance
// migrate at the same time during a deploy.
const MigrateLockSuffix = ".migrate"

var schemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var ms []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || !strings.HasSuffix(e.Name(), ".sql") {
			return nil, fmt.Errorf("store: bad migration file name %q", e.Name())
		}
		body, err := fs.ReadFile(migrationFS, "migrations/"+e.Name())
		if err != nil {
			return nil, err
		}
		ms = append(ms, migration{version: v, name: e.Name(), sql: string(body)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	for i, m := range ms {
		if m.version != i+1 {
			return nil, fmt.Errorf("store: migrations must be numbered 1..n without gaps (got %s)", m.name)
		}
	}
	return ms, nil
}

func (c *Client) migrate(ctx context.Context) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, c.schema+MigrateLockSuffix); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `create table if not exists migrations (
			version int primary key, name text not null, applied_at timestamptz not null default now())`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `alter table migrations enable row level security`); err != nil {
			return err
		}
		var have int
		if err := tx.QueryRow(ctx, `select coalesce(max(version), 0) from migrations`).Scan(&have); err != nil {
			return err
		}
		if have > len(ms) {
			return fmt.Errorf("store: database schema is version %d, newer than this build (%d)", have, len(ms))
		}
		for _, m := range ms[have:] {
			if _, err := tx.Exec(ctx, m.sql); err != nil {
				return fmt.Errorf("store: migration %s: %w", m.name, err)
			}
			if _, err := tx.Exec(ctx, `insert into migrations (version, name) values ($1, $2)`, m.version, m.name); err != nil {
				return err
			}
		}
		return nil
	})
}
