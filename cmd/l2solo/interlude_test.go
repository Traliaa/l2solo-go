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
	a := storage.CreateInterludeCharacterParams{OwnerName: "arrival", Name: "TestHero", PosX: -84141, PosY: 244623, PosZ: -3729}
	invalid := a
	invalid.StarterBar = []byte(`[{"position_id":132,"kind":3,"target_id":2}]`)
	if _, err := q.CreateInterludeCharacter(ctx, invalid); err == nil {
		t.Fatal("out-of-range shortcut should roll back character creation")
	}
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
	chars, err := q.InterludeCharacters(ctx, "arrival")
	if err != nil || len(chars) != 1 || chars[0].PosX != -84141 || chars[0].PosZ != -3729 {
		t.Fatal(chars, err)
	}
	kit := storage.InitInterludeBagParams{ObjectID: chars[0].ObjectID, OwnerName: "arrival", Kit: []byte(`[{"item_id":1,"quantity":1,"equipped_slot":7},{"item_id":2,"quantity":1,"equipped_slot":7}]`)}
	if err := q.InitInterludeBag(ctx, kit); err == nil {
		t.Fatal("duplicate weapon slot")
	}
	kit.Kit = []byte(`[{"item_id":2369,"quantity":1,"equipped_slot":7}]`)
	for range 2 {
		if err := q.InitInterludeBag(ctx, kit); err != nil {
			t.Fatal(err)
		}
	}
	clear := storage.ClearInterludeSlotParams{OwnerName: "another", CharacterID: kit.ObjectID, EquippedSlot: 7}
	if n, err := q.ClearInterludeSlot(ctx, clear); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if items, err := q.ListInterludeItems(ctx, "arrival"); err != nil || len(items) != 1 || items[0].EquippedSlot != 7 {
		t.Fatal(items, err)
	}
	pos := storage.SaveInterludePositionParams{ObjectID: chars[0].ObjectID, OwnerName: "another", PosX: -84101, PosY: 244623, PosZ: -3720, Heading: 65535}
	if n, err := q.SaveInterludePosition(ctx, pos); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	pos.OwnerName = "arrival"
	if n, err := q.SaveInterludePosition(ctx, pos); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	pos.PosX = 229376
	if _, err := q.SaveInterludePosition(ctx, pos); err == nil {
		t.Fatal("position outside region accepted")
	}
	chars, err = q.InterludeCharacters(ctx, "arrival")
	if err != nil || len(chars) != 1 || chars[0].PosX != -84101 || chars[0].PosZ != -3720 || chars[0].Heading != 65535 {
		t.Fatal(chars, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	temp := q.WithTx(tx)
	for i, name := range []string{"1", "9Эльф", "9эЛЬФ", "短"} {
		a.Name = name
		a.Slot = int32(i + 1)
		want := int64(1)
		if i == 2 {
			want = 0
		}
		if n, err := temp.CreateInterludeCharacter(ctx, a); err != nil || n != want {
			t.Fatal(name, n, err)
		}
	}
	if err = tx.Rollback(); err != nil {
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
