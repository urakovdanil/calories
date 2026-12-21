package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"calorie_tracker/internal/app/usecase/auth"
)

const (
	defaultSessionTTL = 7 * 24 * time.Hour
	sessionMaxAge     = 30 * 24 * time.Hour
)

// config is the server's environment, checked. It holds secrets (database
// URL, session key): never log it.
type config struct {
	logLevel       slog.Level
	dbURL          string
	allowLocal     bool
	host, port     string
	insecureCookie bool
	users          auth.Users
	sessionKey     []byte
	sessionTTL     time.Duration
	proxyHops      int
}

// loadConfig reads and checks the environment through getenv. It refuses to
// start without the database, a valid user list and a session key: there is
// deliberately no way to run the diary without login.
func loadConfig(getenv func(string) string) (config, error) {
	or := func(k, def string) string {
		if v := getenv(k); v != "" {
			return v
		}
		return def
	}
	c := config{logLevel: slog.LevelInfo}
	if err := c.logLevel.UnmarshalText([]byte(or("LOG_LEVEL", "info"))); err != nil {
		return c, err
	}
	if c.dbURL = getenv("DATABASE_URL"); c.dbURL == "" {
		return c, errors.New("DATABASE_URL is required (calorie_app on the Supabase Session pooler, see db/setup.sql)")
	}
	c.allowLocal = getenv("DATABASE_ALLOW_LOCAL") == "1"
	var err error
	if c.users, err = auth.ParseUsers(getenv("USERS")); err != nil {
		return c, fmt.Errorf("USERS: %w (add a user with: make user NAME=<name>)", err)
	}
	c.sessionKey = []byte(strings.TrimSpace(getenv("SESSION_KEY")))
	if len(c.sessionKey) < 32 {
		return c, fmt.Errorf("SESSION_KEY must be a random string of at least 32 characters, got %d (generate with: openssl rand -base64 32)", len(c.sessionKey))
	}
	c.sessionTTL = defaultSessionTTL
	if v := getenv("SESSION_TTL"); v != "" {
		if c.sessionTTL, err = time.ParseDuration(v); err != nil || c.sessionTTL < 5*time.Minute || c.sessionTTL > sessionMaxAge {
			return c, fmt.Errorf("SESSION_TTL must be a duration between 5m and %s, got %q", sessionMaxAge, v)
		}
	}
	c.proxyHops = 1
	if v := getenv("TRUSTED_PROXY_HOPS"); v != "" {
		if c.proxyHops, err = strconv.Atoi(v); err != nil || c.proxyHops < 0 || c.proxyHops > 5 {
			return c, errors.New("TRUSTED_PROXY_HOPS must be an integer between 0 and 5")
		}
	}
	c.host, c.port = getenv("HOST"), or("PORT", "8080")
	if getenv("COOKIE_INSECURE_LOCALHOST") == "1" {
		if !isLoopback(c.host) {
			return c, errors.New("COOKIE_INSECURE_LOCALHOST=1 is only allowed with HOST=127.0.0.1 or ::1")
		}
		c.insecureCookie = true
	}
	return c, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
