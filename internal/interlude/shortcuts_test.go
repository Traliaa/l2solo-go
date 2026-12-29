package interlude

import (
	"bytes"
	"l2solo/internal/storage"
	"testing"
)

func TestShortcutWire(t *testing.T) {
	s := &play{selected: &character{ObjectID: 9}, bags: map[int32]bag{9: {{InterludeItem: storage.InterludeItem{ObjectID: 47}}}}}
	skills := []skillDefinition{{DisplayID: 42, DisplayLevel: 2}, {DisplayID: 42, DisplayLevel: 4}, {DisplayID: 44, DisplayLevel: 7, Mode: "P"}}
	for _, tc := range []struct {
		k, slot, id int32
		init        bool
		want        packet
	}{
		{3, 0, 0, false, packet{}.ints(3, 0, 0, 1)},
		{2, 131, 42, false, packet{}.ints(2, 131, 42, 4).bytes(0).ints(1)},
		{1, 12, 47, true, packet{}.ints(1, 12, 47, 1, -1, 0, 0).short(0).short(0)},
		{1, 12, 47, false, packet{}.ints(1, 12, 47, 1)},
		{1, 0, 48, false, nil}, {3, 132, 0, false, nil}, {3, -1, 1, false, nil}, {2, 0, 44, false, nil}, {2, 0, 99, false, nil}, {99, 0, 12, false, nil},
	} {
		if got := s.shortcutEntry(tc.k, tc.slot, tc.id, tc.init, skills); !bytes.Equal(got, tc.want) {
			t.Fatalf("%+v got %x", tc, got)
		}
	}
}

func checkShortcuts(t *testing.T, s *play) {
	t.Helper()
	sink := s.Conn.(*packetSink)
	send := func(req, want packet) {
		t.Helper()
		sink.buf.Reset()
		if err := s.process(s.ctx, req); err != nil {
			t.Fatal(err)
		}
		b := sink.buf.Bytes()
		if len(b) < 3 || !bytes.Equal(b[2:], want) {
			t.Fatalf("req %x got %x want %x", req, b, want)
		}
	}
	init := func(want packet) {
		t.Helper()
		fresh := &play{game: s.game, selected: s.selected, user: s.user, bags: s.bags}
		fresh.activeSlot = s.activeSlot
		p, err := fresh.shortcutInit(s.ctx)
		if err != nil || !bytes.Equal(p, want) {
			t.Fatalf("restored %x want %x err %v", p, want, err)
		}
	}
	empty := packet{0x45}.ints(0)
	init(empty)
	send(packet{0x33}.ints(3, 0, 0, 0), packet{0x44}.ints(3, 0, 0, 1))
	send(packet{0x33}.ints(3, 0, 15, 0), packet{0x44}.ints(3, 0, 15, 1))
	send(packet{0x33}.ints(2, 0, 999999, 99), packet{0x25})
	send(packet{0x33}.ints(3, 132, 2, 0), packet{0x25})
	send(packet{0x35}, packet{0x25})
	init(packet{0x45}.ints(1, 3, 0, 15, 1))
	s.activeSlot = 1
	init(empty)
	s.activeSlot = 0
	var skill packet
	for _, v := range s.base().shownSkills() {
		if entry := s.shortcutEntry(2, 13, v.DisplayID, false, s.base().shownSkills()); entry != nil {
			skill = entry
			send(packet{0x33}.ints(2, 13, v.DisplayID, 999, 1), append(packet{0x44}, entry...))
			break
		}
	}
	if skill == nil {
		t.Fatal("missing active skill")
	}
	init(append(packet{0x45}.ints(2, 3, 0, 15, 1), skill...))
	send(packet{0x35}.ints(0), append(packet{0x45}.ints(1), skill...))
	send(packet{0x35}.ints(13), empty)
	send(packet{0x35}.ints(13), empty)
	init(empty)
}

func TestStarterBarFiltersSkills(t *testing.T) {
	got := starterShortcuts(template{skills: []skillDefinition{
		{ID: 1177, DisplayID: 1177, DisplayLevel: 1, Mode: "P"},
		{ID: 1216, DisplayID: 1216, DisplayLevel: 1, disabled: true},
		{ID: 1322, DisplayID: 1322, DisplayLevel: 1},
		{ID: 1322, DisplayID: 1322, DisplayLevel: 1},
	}})
	if len(got) != 5 || got[4].TargetID != 1322 {
		t.Fatal(got)
	}
}

func checkStarterBars(t *testing.T, s *play) {
	t.Helper()
	for _, base := range starters {
		owner := &play{game: s.game, stream: &stream{Conn: &packetSink{}}, user: s.user}
		req := packet{}.text("FirstBar").ints(0, 0, base.class).zero(36)
		if err := owner.create(s.ctx, req); err != nil || len(owner.chars) != 1 {
			t.Fatal(base.class, err)
		}
		c := owner.chars[0]
		fresh := &play{game: s.game, selected: &c, user: s.user}
		want := packet{0x45}.ints(5, 3, 0, 2, 1)
		skill := func(slot, id int32) { want = want.ints(2, slot, id, 1).bytes(0).ints(1) }
		switch base.class {
		case 10, 25, 38:
			want[1] += 2
			skill(1, 1177)
			skill(2, 1216)
		case 49:
			want[1]++
			skill(1, 1001)
		}
		want = want.ints(3, 3, 5, 1, 3, 4, 1, 1)
		if base.class == 53 {
			want[1]++
			skill(8, 1321)
		}
		skill(9, 1322)
		want = want.ints(3, 10, 0, 1)
		if got, err := fresh.shortcutInit(s.ctx); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("class %d got %x want %x error %v", base.class, got, want, err)
		}
		if _, err := s.game.db.ExecContext(s.ctx, "DELETE FROM interlude_characters WHERE object_id=$1 AND owner_name=$2", c.ObjectID, s.user); err != nil {
			t.Fatal(err)
		}
	}
}
