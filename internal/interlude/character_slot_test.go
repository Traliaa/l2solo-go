package interlude

import (
	"fmt"
	"testing"

	"l2solo/internal/storage"
)

func TestCharacterSlotSubsets(t *testing.T) {
	for _, chars := range [][]character{{{Slot: -1}}, {{Slot: 7}}, {{Slot: 0}, {Slot: 0}}} {
		if freeCharacterSlot(chars) != -1 {
			t.Fatal("invalid roster accepted")
		}
	}
	for mask := 0; mask < 128; mask++ {
		var chars []character
		want := int32(-1)
		for i := 6; i >= 0; i-- {
			if mask&(1<<i) != 0 {
				chars = append(chars, character{Slot: int32(i)})
			} else {
				want = int32(i)
			}
		}
		if got := freeCharacterSlot(chars); got != want {
			t.Errorf("occupied %07b: slot %d, want %d", mask, got, want)
		}
	}
}

func TestCharacterSlotReentry(t *testing.T) {
	db := qaCartDB(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `
 CREATE TEMP TABLE interlude_characters(
 object_id integer generated always as identity primary key,owner_name text,slot integer check(slot between 0 and 6),
 name text unique,class_id integer,sex integer,hair integer,color integer,face integer,
 pos_x integer,pos_y integer,pos_z integer,heading integer default 0,xp bigint default 0,sp bigint default 0,pk_kills integer default 0,
 unique(owner_name,slot));
 CREATE TEMP TABLE interlude_shortcuts(character_id integer,class_slot integer,position_id integer,kind integer,target_id integer)`)
	if err != nil {
		t.Fatal(err)
	}
	q := storage.New(db)
	const owner = "slotprobe"
	create := func(slot int32, name string, want int64) {
		t.Helper()
		n, err := q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{
			OwnerName: owner, Slot: slot, Name: name, StarterBar: []byte(`[{"position_id":0,"kind":3,"target_id":2}]`),
		})
		if err != nil || n != want {
			t.Fatalf("slot %d: created %d, want %d, err=%v", slot, n, want, err)
		}
	}
	list := func() []character {
		t.Helper()
		chars, err := q.InterludeCharacters(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return chars
	}
	for i := int32(0); i < 3; i++ {
		create(i, fmt.Sprintf("Slot%d", i), 1)
	}
	before := list()
	if len(before) != 3 {
		t.Fatal(before)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM pg_temp.interlude_characters WHERE slot=1"); err != nil {
		t.Fatal(err)
	}
	slot := freeCharacterSlot(list())
	create(slot, "Newcomer", 1)
	create(slot, "Stale", 0)
	after := list()
	if len(after) != 3 || after[0] != before[0] || after[2] != before[2] || after[1].Name != "Newcomer" || after[1].Slot != 1 || after[1].ObjectID == before[1].ObjectID || freeCharacterSlot(after) != 3 {
		t.Fatal(after)
	}
	var count int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM pg_temp.interlude_shortcuts").Scan(&count); err != nil || count != 4 {
		t.Fatalf("shortcut inserts including original three: %d, err=%v", count, err)
	}
}
