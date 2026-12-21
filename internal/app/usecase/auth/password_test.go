package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func mustHash(t *testing.T, pw string) string {
	t.Helper()
	h, err := HashPassword(pw)
	require.NoError(t, err)
	return h
}

func TestHashVerify(t *testing.T) {
	t.Parallel()

	h := mustHash(t, "correct horse")
	require.False(t, !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$"), "unexpected format %q", h)
	require.False(t, !verifyPassword("correct horse", h) || verifyPassword("wrong", h), "verify mismatch")
	require.False(t, verifyPassword("x", "$argon2id$v=19$m=999999999,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"), "accepted hash with absurd memory parameter")
}

func TestParseHash_Rejects(t *testing.T) {
	t.Parallel()

	const salt, key = "c2FsdHNhbHQ", "aGFzaGhhc2hoYXNoaGFzaA" // 8 and 16 bytes
	tests := []struct {
		name    string
		encoded string
		wantErr string
	}{
		{name: "not PHC", encoded: "bcrypt$x", wantErr: "not an argon2id PHC string"},
		{name: "other argon variant", encoded: "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + key, wantErr: "not an argon2id PHC string"},
		{name: "unsupported version", encoded: "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + key, wantErr: "unsupported argon2 version"},
		{name: "unparseable parameters", encoded: "$argon2id$v=19$m=x,t=2,p=1$" + salt + "$" + key, wantErr: "bad argon2 parameters"},
		{name: "parameters out of range", encoded: "$argon2id$v=19$m=999999999,t=2,p=1$" + salt + "$" + key, wantErr: "out of allowed range"},
		{name: "bad salt encoding", encoded: "$argon2id$v=19$m=19456,t=2,p=1$!!!$" + key, wantErr: "bad salt"},
		{name: "short salt", encoded: "$argon2id$v=19$m=19456,t=2,p=1$c2Fs$" + key, wantErr: "bad salt"},
		{name: "bad key encoding", encoded: "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$!!!", wantErr: "bad hash"},
		{name: "short key", encoded: "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$aGFzaA", wantErr: "bad hash"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseHash(tt.encoded)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}

	t.Run("a generated hash parses", func(t *testing.T) {
		t.Parallel()

		_, err := parseHash(mustHash(t, "pw"))
		require.NoError(t, err)
	})
}

// GeneratePassword is 26 characters and differs between calls.
func TestGeneratePassword(t *testing.T) {
	t.Parallel()

	a, b := GeneratePassword(), GeneratePassword()
	require.Len(t, a, 26)
	require.NotEqual(t, a, b)
}
