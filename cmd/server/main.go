// Command server serves the food and activity diary: JSON API, login and the
// embedded frontend, with the data in Postgres (Supabase).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"calorie_tracker/internal/app/adapter/store"
	"calorie_tracker/internal/app/api/httpapi"
	"calorie_tracker/internal/app/infrastructure/postgres"
	"calorie_tracker/internal/app/usecase/auth"
	"calorie_tracker/internal/app/usecase/diary"
	"calorie_tracker/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// JSON logging from the start, so configuration errors are JSON too.
	var level slog.LevelVar
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: &level}))
	slog.SetDefault(log)
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	level.Set(cfg.logLevel)

	octx, ocancel := context.WithTimeout(context.Background(), 30*time.Second)
	pg, err := postgres.Open(octx, cfg.dbURL, "", cfg.allowLocal)
	ocancel()
	if err != nil {
		return err
	}
	defer pg.Close()
	db, err := store.New(context.Background(), store.Settings{DB: pg})
	if err != nil {
		return err
	}
	uc, err := diary.New(context.Background(), diary.Settings{Store: db, Log: log})
	if err != nil {
		return err
	}
	// A first read before listening: a broken schema or connection stops
	// startup instead of serving errors.
	fctx, fcancel := context.WithTimeout(context.Background(), 10*time.Second)
	snap, err := uc.List(fctx)
	fcancel()
	if err != nil {
		return err
	}
	sessions, err := auth.NewSessions(cfg.sessionKey, auth.Policy{TTL: cfg.sessionTTL, MaxAge: sessionMaxAge})
	if err != nil {
		return err
	}
	authn, err := auth.New(context.Background(), auth.Settings{Users: cfg.users, Sessions: sessions, Login: auth.DefaultLoginConfig()})
	if err != nil {
		return err
	}
	if cfg.insecureCookie {
		log.Warn("session cookie without Secure flag: local development only")
	}
	h, err := httpapi.New(web.Static, log, httpapi.Options{Auth: authn, Diary: uc, ProxyHops: cfg.proxyHops, InsecureCookie: cfg.insecureCookie})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.host, cfg.port),
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", srv.Addr, "entries", len(snap.Entries), "users", len(cfg.users),
		"session_ttl", cfg.sessionTTL.String(), "proxy_hops", cfg.proxyHops)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// healthcheck probes the local server; used by the image HEALTHCHECK (distroless has no curl).
func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return 1
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
