// Package httpapi serves the diary's JSON API, the login page and the
// embedded frontend.
package httpapi

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	"calorie_tracker/internal/app/usecase/auth"
)

// Options configures the handler.
type Options struct {
	Auth  *auth.Authenticator
	Diary iDiary
	// ProxyHops is how many trusted reverse proxies append to X-Forwarded-For
	// (1 on Render). Entries further left are client-controlled.
	ProxyHops int
	// InsecureCookie drops the __Host- prefix and Secure flag for plain-HTTP
	// development. main only sets it when listening on loopback.
	InsecureCookie bool
}

// New returns the full application handler. static must hold index.html at
// its root. Everything except the login page, its stylesheet and /healthz
// requires a session.
func New(static fs.FS, log *slog.Logger, o Options) (http.Handler, error) {
	if _, err := fs.Stat(static, "index.html"); err != nil {
		return nil, errors.New("httpapi: static FS has no index.html")
	}
	if o.Auth == nil || o.Diary == nil || log == nil {
		return nil, errors.New("httpapi: Options.Auth, Options.Diary and a logger are required")
	}
	g := newGate(o, log)
	d := &diaryAPI{uc: o.Diary, log: log}

	gated := http.NewServeMux()
	gated.HandleFunc("GET /api/entries", d.list)
	gated.HandleFunc("PUT /api/entries/{date}", d.save)
	gated.HandleFunc("GET /api/preferences", d.preferences)
	gated.HandleFunc("PUT /api/preferences", d.savePreferences)
	gated.HandleFunc("GET /api/programs", d.programs)
	gated.HandleFunc("POST /api/programs", d.createProgram)
	gated.HandleFunc("DELETE /api/programs/{start_date}", d.deleteProgram)
	gated.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		jsonError(w, http.StatusNotFound, "not_found", "Не найдено.")
	})
	gated.Handle("/", staticFiles(static))

	public := http.NewServeMux()
	public.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok"))
	})
	public.HandleFunc("GET /login", g.loginPage)
	public.HandleFunc("POST /login", g.login)
	public.HandleFunc("POST /logout", g.logout)
	public.HandleFunc("GET /login.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, loginFS, "login.css")
	})
	public.Handle("/", g.requireSession(gated))

	return chain(public, recoverer(log), logger(log), securityHeaders, sameOrigin(log)), nil
}

// staticFiles serves the embedded frontend, to GET and HEAD only. The files
// are not fingerprinted, so the browser revalidates them on every load.
func staticFiles(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Метод не поддерживается.", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "private, no-cache")
		files.ServeHTTP(w, r)
	})
}
