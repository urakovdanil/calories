// Package postgres connects to Postgres (Supabase), schema calorie, as
// role calorie_app (see db/setup.sql), and applies the migrations.
// Connection rules are copied from the real-estate service: Session pooler only, TLS
// verify-full against the embedded Supabase root, never as postgres.
package postgres

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Supabase's root CA (CN=Supabase Root 2021 CA). SHA-256 fingerprint:
// 80:70:25:AD:50:D4:ED:21:9D:2C:9C:7D:29:9C:00:4F:82:4E:B0:0C:F7:F6:5A:FE:F6:07:D0:7B:72:E6:CA:FA
//
//go:embed supabase-root-2021.pem
var supabaseRootPEM []byte

const (
	DefaultSchema  = "calorie"
	connectTimeout = 5 * time.Second
	maxConns       = 3
)

// ParseURL validates DATABASE_URL and returns hardened pool settings. Errors
// never contain the password.
func ParseURL(raw string, allowLocal bool) (*pgxpool.Config, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return nil, errors.New("DATABASE_URL: expected postgresql://user:password@host:5432/postgres")
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = "5432"
	}
	user := u.User.Username()
	pw, hasPW := u.User.Password()
	if user == "" || !hasPW || pw == "" {
		return nil, errors.New("DATABASE_URL: user and password are required")
	}
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	supabase := strings.HasSuffix(host, ".pooler.supabase.com")
	switch {
	case local && !allowLocal:
		return nil, errors.New("DATABASE_URL: localhost is allowed only with DATABASE_ALLOW_LOCAL=1")
	case strings.HasSuffix(host, ".supabase.co"):
		return nil, errors.New("DATABASE_URL: the direct db.<ref>.supabase.co host is IPv6-only on the free plan; use the Session pooler")
	case supabase && port != "5432":
		return nil, errors.New("DATABASE_URL: use the Supabase Session pooler on port 5432 (6543 is the transaction pooler)")
	case supabase && !strings.HasPrefix(user, "calorie_app."):
		return nil, errors.New("DATABASE_URL: connect as calorie_app.<project-ref> (db/setup.sql), not " + strings.SplitN(user, ".", 2)[0])
	case !local && !supabase && u.Query().Get("sslmode") != "verify-full":
		return nil, errors.New("DATABASE_URL: non-Supabase hosts need sslmode=verify-full")
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, errors.New("DATABASE_URL: can't parse the connection settings")
	}
	if supabase {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(supabaseRootPEM) {
			return nil, errors.New("store: embedded Supabase root CA is invalid")
		}
		cfg.ConnConfig.TLSConfig = &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12}
		cfg.ConnConfig.Fallbacks = nil // never retry without TLS
	}
	cfg.MaxConns = maxConns
	cfg.ConnConfig.ConnectTimeout = connectTimeout
	cfg.ConnConfig.RuntimeParams["application_name"] = "calorie_tracker"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "3000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	return cfg, nil
}

// Client is a migrated connection pool. Errors it hands out never contain
// the password: see Wrap.
type Client struct {
	pool   *pgxpool.Pool
	schema string
	secret string
}

// Open connects, then applies pending migrations. schema "" means calorie.
func Open(ctx context.Context, rawURL, schema string, allowLocal bool) (*Client, error) {
	if schema == "" {
		schema = DefaultSchema
	}
	if !schemaRe.MatchString(schema) {
		return nil, errors.New("store: bad schema name")
	}
	cfg, err := ParseURL(rawURL, allowLocal)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	u, _ := url.Parse(rawURL)
	secret, _ := u.User.Password()
	c := &Client{schema: schema, secret: secret}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("store: can't create the connection pool")
	}
	c.pool = pool
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: connect: %w", c.Wrap(err))
	}
	if err := c.migrate(ctx); err != nil {
		pool.Close()
		return nil, c.Wrap(err)
	}
	return c, nil
}

// Close closes the pool.
func (c *Client) Close() { c.pool.Close() }

// Pool is the connection pool. Only adapter/store may use it: everything
// else reaches the database through its methods.
func (c *Client) Pool() *pgxpool.Pool { return c.pool }

// Schema is the schema the pool's search_path points at.
func (c *Client) Schema() string { return c.schema }

// Wrap returns err with the password removed from its text, keeping the
// original for errors.Is/As. nil stays nil. Log only err.Error(): the
// unwrapped original may still contain the password.
func (c *Client) Wrap(err error) error {
	if err == nil {
		return nil
	}
	return &scrubbedError{msg: scrub(err.Error(), c.secret), err: err}
}

func scrub(msg, secret string) string {
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[redacted]")
		msg = strings.ReplaceAll(msg, url.QueryEscape(secret), "[redacted]")
	}
	return msg
}

type scrubbedError struct {
	msg string
	err error
}

func (e *scrubbedError) Error() string { return e.msg }
func (e *scrubbedError) Unwrap() error { return e.err }

// BeginTx starts a transaction on the pool. The store uses it through its own
// interface, so it never needs the concrete pool type.
func (c *Client) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return c.pool.BeginTx(ctx, opts)
}
