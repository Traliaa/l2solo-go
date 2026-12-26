package main

import (
	"database/sql"
	"errors"
	"l2solo/internal/login"
	"testing"
)

func testInterlude(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	s, err := login.New(db)
	if err != nil {
		t.Fatal(err)
	}
	pw := []byte("only-fixture")
	if err := s.Register(ctx, "arrival", pw); err != nil {
		t.Fatal(err)
	}
	d, err := s.OpenDirectory(ctx, "Arrival", pw)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := d.Servers(ctx)
	if err != nil || len(rows) == 0 {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE player_accounts SET revision=revision+1 WHERE username='arrival'"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Servers(ctx); !errors.Is(err, login.ErrDenied) {
		t.Fatal("revoked directory", err)
	}
}
