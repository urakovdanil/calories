package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestParseURL(t *testing.T) {
	good := "postgresql://calorie_app.abc:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres"
	if _, err := ParseURL(good, false); err != nil {
		t.Errorf("good URL refused: %v", err)
	}
	for _, bad := range []string{
		"postgresql://postgres.abc:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres",
		"postgresql://tgweb_app.abc:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres",
		"postgresql://realestate_app.abc:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres",
		"postgresql://calorie_app.abc:pw@aws-0-eu-central-1.pooler.supabase.com:6543/postgres",
		"postgresql://calorie_app:pw@db.abc.supabase.co:5432/postgres",
		"postgresql://u:pw@localhost:5432/postgres",
		"postgresql://u:pw@example.com:5432/postgres",
		"postgresql://calorie_app.abc@aws-0-eu-central-1.pooler.supabase.com:5432/postgres",
	} {
		if _, err := ParseURL(bad, false); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestWrapScrubsPassword(t *testing.T) {
	t.Parallel()
	const secret = "p@ss/w:rd"
	c := &Client{secret: secret}
	cause := fmt.Errorf("dial postgres://u:%s@h and ?password=%s: %w", secret, url.QueryEscape(secret), pgx.ErrNoRows)
	err := c.Wrap(cause)
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), url.QueryEscape(secret)) {
		t.Fatalf("password in %q", err)
	}
	if strings.Count(err.Error(), "[redacted]") != 2 {
		t.Errorf("want both forms redacted, got %q", err)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Error("errors.Is lost the cause")
	}
	if c.Wrap(nil) != nil {
		t.Error("Wrap(nil) must be nil")
	}
}

// A failed connect must not leak the password, whatever pgconn puts in its error.
func TestOpenConnectErrorScrubbed(t *testing.T) {
	t.Parallel()
	const secret = "s3cr@t/pw"
	raw := "postgresql://u:" + url.QueryEscape(secret) + "@127.0.0.1:1/postgres?sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := Open(ctx, raw, "", true)
	if err == nil {
		t.Fatal("connect to port 1 succeeded")
	}
	if !strings.HasPrefix(err.Error(), "store: connect: ") {
		t.Errorf("message changed: %q", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), url.QueryEscape(secret)) {
		t.Fatalf("password in %q", err)
	}
}

// The lock key is shared with instances still running the previous build.
func TestMigrateLockSuffix(t *testing.T) {
	t.Parallel()
	if MigrateLockSuffix != ".migrate" {
		t.Fatalf("MigrateLockSuffix = %q: old and new instances would stop serialising migrations", MigrateLockSuffix)
	}
}
