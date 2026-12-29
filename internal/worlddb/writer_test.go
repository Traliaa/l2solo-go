package worlddb

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestWriter(t *testing.T) {
	for _, tc := range []struct {
		hosts string
		multi bool
	}{{"127.0.0.1:5551", false}, {"127.0.0.1:5551,127.0.0.1:5552", true}} {
		base, e := pgx.ParseConfig("postgres://solo@" + tc.hosts + "/postgres?sslmode=prefer&target_session_attrs=any")
		if e != nil {
			t.Fatal(e)
		}
		cfg := Writer(base)
		if (cfg.ValidateConnect != nil) != tc.multi || base.ValidateConnect != nil {
			t.Fatal("incorrect writer policy", tc.hosts)
		}
		sentinel := errors.New("explicit validation")
		base.ValidateConnect = func(context.Context, *pgconn.PgConn) error { return sentinel }
		if err := Writer(base).ValidateConnect(t.Context(), nil); !errors.Is(err, sentinel) {
			t.Fatal("lost custom policy")
		}
	}
}
