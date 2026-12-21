package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testSessions(t *testing.T) *Sessions {
	t.Helper()
	s, err := NewSessions([]byte(strings.Repeat("k", 32)), Policy{TTL: 2 * time.Hour, MaxAge: 24 * time.Hour})
	require.NoError(t, err)
	return s
}

func TestSessionsVerify(t *testing.T) {
	t.Parallel()
	users := Users{"dan": "hash-1"}
	tok, _ := testSessions(t).Issue("dan", "hash-1", testNow)
	tests := []struct {
		name  string
		token string
		users Users
		at    time.Time
		ok    bool
	}{
		{name: "fresh", token: tok, users: users, at: testNow.Add(time.Hour), ok: true},
		{name: "expired", token: tok, users: users, at: testNow.Add(2 * time.Hour)},
		{name: "password changed", token: tok, users: Users{"dan": "hash-2"}, at: testNow},
		{name: "user removed", token: tok, users: Users{"eve": "hash-1"}, at: testNow},
		{name: "tampered", token: "x" + tok, users: users, at: testNow},
		{name: "garbage", token: "abc", users: users, at: testNow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, ok := testSessions(t).Verify(tt.token, tt.users, tt.at)

			require.Equal(t, tt.ok, ok)
			if ok {
				require.Equal(t, "dan", c.Name)
			}
		})
	}
}

func TestSessionsOtherKeyRefused(t *testing.T) {
	t.Parallel()
	tok, _ := testSessions(t).Issue("dan", "h", testNow)
	other, err := NewSessions([]byte(strings.Repeat("o", 32)), Policy{TTL: time.Hour, MaxAge: time.Hour})
	require.NoError(t, err)

	_, ok := other.Verify(tok, Users{"dan": "h"}, testNow)

	require.False(t, ok)
}

func TestSessionsRenew(t *testing.T) {
	t.Parallel()
	s := testSessions(t)
	users := Users{"dan": "h"}
	tok, _ := s.Issue("dan", "h", testNow)
	c, ok := s.Verify(tok, users, testNow)
	require.True(t, ok)

	_, _, due := s.Renew(c, testNow.Add(59*time.Minute))
	require.False(t, due, "not before half the TTL")

	tok2, exp, due := s.Renew(c, testNow.Add(time.Hour))
	require.True(t, due)
	require.Equal(t, testNow.Add(3*time.Hour), exp)
	c2, ok := s.Verify(tok2, users, testNow.Add(150*time.Minute))
	require.True(t, ok, "the renewed token outlives the first")

	// Near the max age the expiry is capped at issued+MaxAge.
	late := testNow.Add(23 * time.Hour)
	c2.Expiry = late.Add(30 * time.Minute)
	_, exp, due = s.Renew(c2, late)
	require.True(t, due)
	require.True(t, testNow.Add(24*time.Hour).Equal(exp), "capped at the max age, got %s", exp)
}

func TestNewSessionsChecks(t *testing.T) {
	t.Parallel()
	_, err := NewSessions([]byte("short"), Policy{TTL: time.Hour, MaxAge: time.Hour})
	require.Error(t, err)
	_, err = NewSessions([]byte(strings.Repeat("k", 32)), Policy{TTL: 2 * time.Hour, MaxAge: time.Hour})
	require.Error(t, err)
}
