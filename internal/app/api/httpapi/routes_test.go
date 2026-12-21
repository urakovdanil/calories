package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"calorie_tracker/internal/app/api/httpapi/mocks"
	"calorie_tracker/internal/app/entity"
	"calorie_tracker/internal/app/entity/diary"
	"calorie_tracker/internal/app/usecase/auth"
)

const testPassword = "correct horse battery"

var static = fstest.MapFS{
	"index.html": {Data: []byte("<!doctype html><title>diary</title>")},
	"app.js":     {Data: []byte("console.log(1)")},
}

func newTestHandler(t *testing.T, d *mocks.IDiary) http.Handler {
	t.Helper()
	hash, err := auth.HashPassword(testPassword)
	require.NoError(t, err)
	s, err := auth.NewSessions([]byte(strings.Repeat("k", 32)), auth.Policy{TTL: time.Hour, MaxAge: 24 * time.Hour})
	require.NoError(t, err)
	a, err := auth.New(context.Background(), auth.Settings{Users: auth.Users{"dan": hash}, Sessions: s, Login: auth.DefaultLoginConfig()})
	require.NoError(t, err)
	h, err := New(static, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{Auth: a, Diary: d, ProxyHops: 0})
	require.NoError(t, err)
	return h
}

// login signs in through the form and returns the session cookie.
func login(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	form := url.Values{"user": {"dan"}, "password": {testPassword}, "next": {"/"}}
	req := httptest.NewRequest(http.MethodPost, "https://diary.test/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://diary.test")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusSeeOther, rec.Code)
	require.Equal(t, "/", rec.Header().Get("Location"))
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__Host-session" {
			require.True(t, c.HttpOnly)
			require.True(t, c.Secure)
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func do(h http.Handler, method, path, body string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "https://diary.test"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://diary.test")
	}
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGate(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, mocks.NewIDiary(t))
	tests := []struct {
		name, method, path string
		wantCode           int
		wantLocation       string
	}{
		{name: "page goes to login", method: http.MethodGet, path: "/", wantCode: http.StatusSeeOther, wantLocation: "/login?next=%2F"},
		{name: "script goes to login", method: http.MethodGet, path: "/app.js", wantCode: http.StatusSeeOther, wantLocation: "/login?next=%2Fapp.js"},
		{name: "API is 401", method: http.MethodGet, path: "/api/entries", wantCode: http.StatusUnauthorized},
		{name: "API write is 401", method: http.MethodPut, path: "/api/preferences", wantCode: http.StatusUnauthorized},
		{name: "health is public", method: http.MethodGet, path: "/healthz", wantCode: http.StatusOK},
		{name: "login page is public", method: http.MethodGet, path: "/login", wantCode: http.StatusOK},
		{name: "login stylesheet is public", method: http.MethodGet, path: "/login.css", wantCode: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := do(h, tt.method, tt.path, "", nil)

			require.Equal(t, tt.wantCode, rec.Code)
			require.Equal(t, tt.wantLocation, rec.Header().Get("Location"))
			require.NotEmpty(t, rec.Header().Get("Content-Security-Policy"))
		})
	}
}

func TestLoginFailure(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, mocks.NewIDiary(t))
	form := url.Values{"user": {"dan"}, "password": {"wrong"}}
	req := httptest.NewRequest(http.MethodPost, "https://diary.test/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://diary.test")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Contains(t, rec.Body.String(), "Неверное имя пользователя или пароль.")
	require.Empty(t, rec.Result().Cookies())
}

func TestCrossOriginWriteRefused(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, mocks.NewIDiary(t))
	c := login(t, h)
	req := httptest.NewRequest(http.MethodPut, "https://diary.test/api/preferences", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://evil.test")
	req.AddCookie(c)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestStaticAfterLogin(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t, mocks.NewIDiary(t))
	c := login(t, h)

	rec := do(h, http.MethodGet, "/", "", c)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "<title>diary</title>")

	rec = do(h, http.MethodGet, "/app.js", "", c)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "private, no-cache", rec.Header().Get("Cache-Control"))

	rec = do(h, http.MethodGet, "/api/nothing", "", c)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

var day = diary.Entry{Date: "2026-12-20", Weight: "100.5", Calories: "2000", Protein: "150", Fat: "60", Carbs: "200",
	Steps: "10000", Training: "Кардио", Status: diary.Tracked}

func TestEntriesAPI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, method, path, body string
		setup                    func(d *mocks.IDiary)
		wantCode                 int
		wantBody                 string
	}{
		{
			name: "list", method: http.MethodGet, path: "/api/entries",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().List(mock.Anything).Return(diary.Snapshot{Entries: []diary.Entry{day}, Version: 4}, nil).Once()
			},
			wantCode: http.StatusOK,
			wantBody: `{"entries":[{"date":"2026-12-20","weight":"100.5","calories":"2000","protein":"150","fat":"60","carbs":"200","steps":"10000","training":"Кардио","nutrition_status":"tracked"}],"version":4}`,
		},
		{
			name: "save takes the date from the path", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{"date":"1999-01-01","weight":"100.5","calories":"2000","protein":"150","fat":"60","carbs":"200","steps":"10000","training":"Кардио","nutrition_status":"tracked"},"version":4}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Save(mock.Anything, diary.EntryInput(day), int64(4)).
					Return(diary.Snapshot{Entries: []diary.Entry{}, Version: 5}, true, nil).Once()
			},
			wantCode: http.StatusOK,
			wantBody: `{"entries":[],"version":5,"updated":true}`,
		},
		{
			name: "save conflict", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{},"version":4}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Save(mock.Anything, diary.EntryInput{Date: "2026-12-20"}, int64(4)).Return(diary.Snapshot{}, false, entity.ErrConflict).Once()
			},
			wantCode: http.StatusConflict,
			wantBody: `{"error":"conflict","message":"` + entriesConflict + `"}`,
		},
		{
			name: "save invalid", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{},"version":4}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Save(mock.Anything, mock.Anything, int64(4)).Return(diary.Snapshot{}, false, entity.Invalid("Заполните все числовые поля.")).Once()
			},
			wantCode: http.StatusBadRequest,
			wantBody: `{"error":"invalid_input","message":"Заполните все числовые поля."}`,
		},
		{
			name: "save without version", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{}}`, setup: func(*mocks.IDiary) {}, wantCode: http.StatusBadRequest,
			wantBody: `{"error":"bad_request","message":"Некорректный запрос. Обновите страницу и повторите."}`,
		},
		{
			name: "unknown field", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{},"version":1,"revision":"x"}`, setup: func(*mocks.IDiary) {}, wantCode: http.StatusBadRequest,
			wantBody: `{"error":"bad_request","message":"Некорректный запрос. Обновите страницу и повторите."}`,
		},
		{
			name: "too large", method: http.MethodPut, path: "/api/entries/2026-12-20",
			body: `{"entry":{"training":"` + strings.Repeat("x", maxBody) + `"},"version":1}`, setup: func(*mocks.IDiary) {},
			wantCode: http.StatusRequestEntityTooLarge,
			wantBody: `{"error":"too_large","message":"Слишком большой запрос."}`,
		},
		{
			name: "unexpected error is 500 without detail", method: http.MethodGet, path: "/api/entries",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().List(mock.Anything).Return(diary.Snapshot{}, io.ErrUnexpectedEOF).Once()
			},
			wantCode: http.StatusInternalServerError,
			wantBody: `{"error":"internal","message":"Не удалось выполнить запрос. Попробуйте ещё раз."}`,
		},
		{
			name: "preferences", method: http.MethodGet, path: "/api/preferences",
			setup: func(d *mocks.IDiary) {
				d.EXPECT().Preferences(mock.Anything).Return(diary.Preferences{MetricOrder: []string{"goal"}, Version: 0}, nil).Once()
			},
			wantCode: http.StatusOK, wantBody: `{"metric_order":["goal"],"version":0}`,
		},
		{
			name: "save preferences conflict", method: http.MethodPut, path: "/api/preferences",
			body: `{"metric_order":["goal"],"version":1}`,
			setup: func(d *mocks.IDiary) {
				d.EXPECT().SavePreferences(mock.Anything, []string{"goal"}, int64(1)).Return(diary.Preferences{}, entity.ErrConflict).Once()
			},
			wantCode: http.StatusConflict, wantBody: `{"error":"conflict","message":"` + preferencesConflict + `"}`,
		},
		{
			name: "POST is not a save", method: http.MethodPost, path: "/api/entries/2026-12-20",
			body: `{"entry":{},"version":1}`, setup: func(*mocks.IDiary) {}, wantCode: http.StatusNotFound,
			wantBody: `{"error":"not_found","message":"Не найдено."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := mocks.NewIDiary(t)
			tt.setup(d)
			h := newTestHandler(t, d)
			c := login(t, h)

			rec := do(h, tt.method, tt.path, tt.body, c)

			require.Equal(t, tt.wantCode, rec.Code)
			require.JSONEq(t, tt.wantBody, rec.Body.String())
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		})
	}
}

func TestSafeNext(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                  "/",
		"/":                 "/",
		"/?tab=metrics":     "/?tab=metrics",
		"//evil.test":       "/",
		"https://evil.test": "/",
		"/login":            "/",
		"/\\evil":           "/",
	} {
		require.Equal(t, want, safeNext(in), "safeNext(%q)", in)
	}
}

func TestJSONErrorShape(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	jsonError(rec, http.StatusTeapot, "x", "сообщение")

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, map[string]string{"error": "x", "message": "сообщение"}, body)
}
