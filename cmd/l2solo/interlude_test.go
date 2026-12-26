package main

import (
	"database/sql"
	"errors"
	"l2solo/internal/login"
	"l2solo/internal/storage"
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
	q := storage.New(db)
	a := storage.CreateInterludeCharacterParams{OwnerName: "arrival", Name: "TestHero"}
	if n, err := q.CreateInterludeCharacter(ctx, a); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	a.Name = "testhero"
	a.Slot = 1
	if n, err := q.CreateInterludeCharacter(ctx, a); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if rows, err := q.InterludeCharacters(ctx, "arrival"); err != nil || len(rows) != 1 || rows[0].Name != "TestHero" {
		t.Fatal(rows, err)
	}
	if rows, err := q.InterludeCharacters(ctx, "another"); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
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
