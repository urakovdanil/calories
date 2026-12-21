package httpapi

import (
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"calorie_tracker/internal/app/usecase/auth"
)

//go:embed login.html login.css
var loginFS embed.FS

var loginTmpl = template.Must(template.ParseFS(loginFS, "login.html"))

type gate struct {
	auth           *auth.Authenticator
	log            *slog.Logger
	proxyHops      int
	insecureCookie bool
	cookie         string
	proxyWarn      sync.Once
}

func newGate(o Options, log *slog.Logger) *gate {
	g := &gate{auth: o.Auth, log: log, proxyHops: o.ProxyHops, insecureCookie: o.InsecureCookie, cookie: "__Host-session"}
	if o.InsecureCookie {
		g.cookie = "session"
	}
	return g
}

// session verifies the request's cookie.
func (g *gate) session(r *http.Request) (auth.Claims, bool) {
	c, err := r.Cookie(g.cookie)
	if err != nil {
		return auth.Claims{}, false
	}
	return g.auth.Authenticate(c.Value)
}

// requireSession lets a request through only with a valid session, renewing
// the cookie once half its lifetime has passed. Unauthenticated page loads go
// to /login with the original path in ?next=; API calls get 401.
func (g *gate) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Cookie")
		claims, ok := g.session(r)
		if !ok {
			if _, err := r.Cookie(g.cookie); err == nil {
				g.clearCookie(w)
			}
			g.unauthenticated(w, r)
			return
		}
		if tok, exp, renew := g.auth.Renew(claims); renew {
			g.setCookie(w, tok, exp)
		}
		next.ServeHTTP(w, r)
	})
}

func isPageLoad(r *http.Request) bool {
	return !strings.HasPrefix(r.URL.Path, "/api/") && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

func (g *gate) unauthenticated(w http.ResponseWriter, r *http.Request) {
	if isPageLoad(r) {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	jsonError(w, http.StatusUnauthorized, "unauthenticated", "Сессия истекла. Войдите снова.")
}

func (g *gate) setCookie(w http.ResponseWriter, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: g.cookie, Value: token, Path: "/", Expires: exp, MaxAge: int(exp.Sub(g.auth.Now()).Seconds()),
		HttpOnly: true, Secure: !g.insecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (g *gate) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: g.cookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: !g.insecureCookie, SameSite: http.SameSiteLaxMode})
}

type loginView struct{ Error, User, Next string }

func (g *gate) renderLogin(w http.ResponseWriter, code int, v loginView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := loginTmpl.Execute(w, v); err != nil {
		g.log.Error("render login", "err", err)
	}
}

func (g *gate) loginPage(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	if _, ok := g.session(r); ok {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	g.renderLogin(w, http.StatusOK, loginView{Next: next})
}

func (g *gate) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		g.renderLogin(w, http.StatusBadRequest, loginView{Error: "Некорректный запрос.", Next: "/"})
		return
	}
	next := safeNext(r.PostForm.Get("next"))
	ip := g.clientIP(r)
	token, exp, err := g.auth.Login(r.Context(), ip, r.PostForm.Get("user"), r.PostForm.Get("password"))
	if err != nil {
		code, msg := loginFailure(err)
		// Never log the attempted user name: people paste passwords into it.
		g.log.Warn("login failed", "ip", ip, "reason", err.Error())
		g.renderLogin(w, code, loginView{Error: msg, User: r.PostForm.Get("user"), Next: next})
		return
	}
	g.setCookie(w, token, exp)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// loginFailure is the status and message the login page shows for err.
func loginFailure(err error) (int, string) {
	switch {
	case errors.Is(err, auth.ErrTooManyAttempts):
		return http.StatusTooManyRequests, "Слишком много неудачных попыток. Попробуйте через 10 минут."
	case errors.Is(err, auth.ErrBusy):
		return http.StatusServiceUnavailable, "Сервер занят. Попробуйте ещё раз через несколько секунд."
	}
	return http.StatusUnauthorized, "Неверное имя пользователя или пароль."
}

func (g *gate) logout(w http.ResponseWriter, r *http.Request) {
	g.clearCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// clientIP returns the address added by the trusted reverse proxy: the
// proxyHops-th entry from the right of X-Forwarded-For.
func (g *gate) clientIP(r *http.Request) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	if g.proxyHops <= 0 {
		return remote
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for _, p := range strings.Split(v, ",") {
			hops = append(hops, strings.TrimSpace(p))
		}
	}
	if len(hops) < g.proxyHops || hops[len(hops)-g.proxyHops] == "" {
		g.proxyWarn.Do(func() {
			g.log.Warn("TRUSTED_PROXY_HOPS looks wrong: request has fewer X-Forwarded-For entries than trusted hops; rate limiting falls back to the connection address",
				"hops", g.proxyHops, "xff_entries", len(hops))
		})
		return remote
	}
	return hops[len(hops)-g.proxyHops]
}

// safeNext accepts only a local path (with query) to return to after login;
// anything that could leave the site falls back to "/".
func safeNext(v string) string {
	if v == "" || len(v) > 2048 || !strings.HasPrefix(v, "/") || strings.ContainsAny(v, "\\\r\n\t") ||
		strings.HasPrefix(v, "//") {
		return "/"
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return "/"
	}
	if p := u.Path; strings.HasPrefix(p, "//") || strings.Contains(p, "\\") || p == "/login" || p == "/logout" {
		return "/"
	}
	out := u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}
