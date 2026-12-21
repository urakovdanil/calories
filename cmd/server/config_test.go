package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/usecase/auth"
)

func validEnv(t *testing.T) map[string]string {
	t.Helper()
	hash, err := auth.HashPassword("pw")
	require.NoError(t, err)
	return map[string]string{
		"DATABASE_URL": "postgresql://calorie_app.ref:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres",
		"USERS":        "dan:" + hash,
		"SESSION_KEY":  strings.Repeat("k", 32),
	}
}

func TestLoadConfig(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		edit    func(env map[string]string)
		check   func(t *testing.T, c config)
		wantErr string
	}{
		{name: "defaults", edit: func(map[string]string) {}, check: func(t *testing.T, c config) {
			require.Equal(t, defaultSessionTTL, c.sessionTTL)
			require.Equal(t, 1, c.proxyHops)
			require.Equal(t, "8080", c.port)
			require.False(t, c.insecureCookie)
			require.False(t, c.allowLocal)
		}},
		{name: "local development", edit: func(env map[string]string) {
			env["HOST"], env["COOKIE_INSECURE_LOCALHOST"], env["DATABASE_ALLOW_LOCAL"], env["TRUSTED_PROXY_HOPS"] = "127.0.0.1", "1", "1", "0"
		}, check: func(t *testing.T, c config) {
			require.True(t, c.insecureCookie)
			require.True(t, c.allowLocal)
			require.Equal(t, 0, c.proxyHops)
		}},
		{name: "session ttl", edit: func(env map[string]string) { env["SESSION_TTL"] = "12h" },
			check: func(t *testing.T, c config) { require.Equal(t, 12*time.Hour, c.sessionTTL) }},
		{name: "no database", edit: func(env map[string]string) { delete(env, "DATABASE_URL") },
			wantErr: "DATABASE_URL is required (calorie_app on the Supabase Session pooler, see db/setup.sql)"},
		{name: "no users", edit: func(env map[string]string) { delete(env, "USERS") },
			wantErr: "USERS: USERS is empty (add a user with: make user NAME=<name>)"},
		{name: "short session key", edit: func(env map[string]string) { env["SESSION_KEY"] = "short" },
			wantErr: "SESSION_KEY must be a random string of at least 32 characters, got 5 (generate with: openssl rand -base64 32)"},
		{name: "ttl over max age", edit: func(env map[string]string) { env["SESSION_TTL"] = "800h" },
			wantErr: `SESSION_TTL must be a duration between 5m and 720h0m0s, got "800h"`},
		{name: "bad proxy hops", edit: func(env map[string]string) { env["TRUSTED_PROXY_HOPS"] = "9" },
			wantErr: "TRUSTED_PROXY_HOPS must be an integer between 0 and 5"},
		{name: "insecure cookie off loopback", edit: func(env map[string]string) { env["COOKIE_INSECURE_LOCALHOST"] = "1" },
			wantErr: "COOKIE_INSECURE_LOCALHOST=1 is only allowed with HOST=127.0.0.1 or ::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := validEnv(t)
			tt.edit(env)

			c, err := loadConfig(func(k string) string { return env[k] })

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.check(t, c)
		})
	}
}
