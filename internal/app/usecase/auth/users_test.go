package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseUsers(t *testing.T) {
	t.Parallel()

	h1, h2 := mustHash(t, "a"), mustHash(t, "b")
	u, err := ParseUsers(" alice:" + h1 + " ;\nbob.k:" + h2 + "\n")
	require.False(t, err != nil || len(u) != 2 || u["alice"] != h1 || u["bob.k"] != h2, "users=%v err=%v", u, err)
	bad := []string{"", "alice", "Alice:" + h1, "alice:notahash", "alice:" + h1 + ";alice:" + h2, "a|b:" + h1}
	for _, s := range bad {
		_, err := ParseUsers(s)
		require.Error(t, err, "ParseUsers(%q) accepted", s)
	}
}

func TestValidUserName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want bool
	}{
		{name: "lowercase", in: "alice", want: true},
		{name: "dots, dashes and digits", in: "bob.k-2", want: true},
		{name: "upper case rejected", in: "Alice", want: false},
		{name: "space rejected", in: "a b", want: false},
		{name: "empty rejected", in: "", want: false},
		{name: "too long rejected", in: strings.Repeat("a", 33), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, ValidUserName(tt.in))
		})
	}
}

func TestParseUsers_Edges(t *testing.T) {
	t.Parallel()

	h := mustHash(t, "a")
	tests := []struct {
		name    string
		in      string
		wantLen int
		wantErr string
	}{
		{name: "blank entry between separators is skipped", in: "a:" + h + "; ;b:" + h, wantLen: 2},
		{name: "CRLF separators", in: "a:" + h + "\r\nb:" + h, wantLen: 2},
		{name: "duplicate name", in: "a:" + h + ";a:" + h, wantErr: "duplicate user"},
		{name: "bad hash", in: "a:notahash", wantErr: "USERS entry 1 (a)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			users, err := ParseUsers(tt.in)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, users, tt.wantLen)
		})
	}
}
