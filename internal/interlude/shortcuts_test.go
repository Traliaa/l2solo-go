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
