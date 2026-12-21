//go:build e2e

package postgres

import (
	"errors"
	"net"

	"github.com/jackc/pgx/v5/pgconn"
)

// LocalDatabase returns the name of the database rawURL connects to, and
// fails unless every host it may dial is this machine. It guards the
// tests that reset their database. The hosts
// are the ones pgx resolves, so a ?host= parameter cannot slip past. Errors
// never contain the URL.
func LocalDatabase(rawURL string) (string, error) {
	cfg, err := pgconn.ParseConfig(rawURL)
	if err != nil {
		return "", errors.New("e2e: can't parse the database URL")
	}
	hosts := []string{cfg.Host}
	for _, f := range cfg.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); h != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", errors.New("e2e: the database must be on this machine (a loopback host)")
		}
	}
	return cfg.Database, nil
}
