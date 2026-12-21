package auth

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *fakeClock) set(t time.Time) { c.mu.Lock(); defer c.mu.Unlock(); c.now = t }

// testHash is the hash of "correct horse" with the cheapest allowed argon2
// parameters, so the tests stay fast.
var testHash = func() string {
	h, err := hashWith("correct horse", 1024, 1)
	if err != nil {
		panic(err)
	}
	return h
}()

func newTestAuth(t *testing.T, clock *fakeClock) *Authenticator {
	t.Helper()
	s, err := NewSessions([]byte(strings.Repeat("k", 32)), Policy{TTL: 2 * time.Hour, MaxAge: 24 * time.Hour})
	require.NoError(t, err)
	cfg := DefaultLoginConfig()
	cfg.Now = clock.Now
	a, err := New(context.Background(), Settings{Users: Users{"dan": testHash}, Sessions: s, Login: cfg})
	require.NoError(t, err)
	a.dummy = testHash // keep unknown-user checks cheap too
	return a
}

func TestLogin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, user, password string
		wantErr              error
	}{
		{name: "right password", user: "dan", password: "correct horse"},
		{name: "name is case- and space-insensitive", user: " Dan ", password: "correct horse"},
		{name: "wrong password", user: "dan", password: "wrong", wantErr: ErrInvalidCredentials},
		{name: "unknown user with the right password of another", user: "eve", password: "correct horse", wantErr: ErrInvalidCredentials},
		{name: "too long password", user: "dan", password: strings.Repeat("x", maxPasswordBytes+1), wantErr: ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := newTestAuth(t, &fakeClock{now: testNow})

			tok, exp, err := a.Login(context.Background(), "1.2.3.4", tt.user, tt.password)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Empty(t, tok)
				return
			}
			require.NoError(t, err)
			require.Equal(t, testNow.Add(2*time.Hour), exp)
			c, ok := a.Authenticate(tok)
			require.True(t, ok)
			require.Equal(t, "dan", c.Name)
		})
	}
}

// Five wrong logins for one name from one IP: the sixth is refused even with
// the right password, another IP is not, and the refusal ends with the window.
func TestLoginThrottle(t *testing.T) {
	t.Parallel()
	clock := &fakeClock{now: testNow}
	a := newTestAuth(t, clock)
	ctx := context.Background()

	for i := 1; i <= 5; i++ {
		_, _, err := a.Login(ctx, "6.6.6.6", "dan", "wrong")
		require.ErrorIs(t, err, ErrInvalidCredentials, "attempt %d", i)
	}
	_, _, err := a.Login(ctx, "6.6.6.6", "dan", "correct horse")
	require.ErrorIs(t, err, ErrTooManyAttempts)
	_, _, err = a.Login(ctx, "7.7.7.7", "dan", "correct horse")
	require.NoError(t, err, "another IP is not blocked")

	clock.set(testNow.Add(10 * time.Minute))
	_, _, err = a.Login(ctx, "6.6.6.6", "dan", "correct horse")
	require.NoError(t, err, "allowed again once the window has passed")
}

// A successful login takes back its reserved failure, so a user who logs in
// often is never throttled.
func TestLoginSuccessReleasesItsReservation(t *testing.T) {
	t.Parallel()
	a := newTestAuth(t, &fakeClock{now: testNow})

	for range 10 {
		_, _, err := a.Login(context.Background(), "1.1.1.1", "dan", "correct horse")
		require.NoError(t, err)
	}
}

func TestNewRequiresUsersAndSessions(t *testing.T) {
	t.Parallel()

	_, err := New(context.Background(), Settings{Login: DefaultLoginConfig()})

	require.EqualError(t, err, "auth: Settings.Users and Sessions are required")
}
