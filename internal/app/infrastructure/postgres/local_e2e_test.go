//go:build e2e

package postgres

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalDatabase(t *testing.T) {
	t.Parallel()
	const refused = "e2e: the database must be on this machine (a loopback host)"
	tests := []struct {
		name, url string
		want      string
		wantErr   string
	}{
		{name: "ipv4 loopback", url: "postgresql://u:dummy@127.0.0.1:5432/re_e2e", want: "re_e2e"},
		{name: "localhost", url: "postgresql://u:dummy@localhost/postgres", want: "postgres"},
		{name: "ipv6 loopback", url: "postgresql://u:dummy@[::1]:5432/re_e2e", want: "re_e2e"},
		{name: "supabase", url: "postgresql://u:dummy@aws-0-eu.pooler.supabase.com:5432/postgres", wantErr: refused},
		{name: "host parameter overrides the URL", url: "postgresql://u:dummy@127.0.0.1/re_e2e?host=db.example", wantErr: refused},
		{name: "one of several hosts is remote", url: "postgresql://u:dummy@127.0.0.1,db.example/re_e2e", wantErr: refused},
		{name: "not a URL", url: "postgresql://u:dummy@127.0.0.1:port/re_e2e", wantErr: "e2e: can't parse the database URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := LocalDatabase(tt.url)

			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
