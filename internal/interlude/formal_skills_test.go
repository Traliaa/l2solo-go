package interlude

import (
	"bytes"
	"testing"
)

func TestFormalSkillFlags(t *testing.T) {
	s, _, _ := animationFixture(t)
	cls := s.game.classes[0]
	cls.skills = []skillDefinition{
		{ID: 1322, DisplayID: 1322, DisplayLevel: 1},
		{ID: 1177, DisplayID: 1177, DisplayLevel: 2, MagicKind: "1"},
		{ID: 1216, DisplayID: 1216, DisplayLevel: 1, MagicKind: "1"},
		{ID: 5, DisplayID: 5, DisplayLevel: 1, Mode: "P"},
		{ID: 6, DisplayID: 6, DisplayLevel: 1, Mode: "P", disabled: true},
		{ID: 7, DisplayID: 7, DisplayLevel: 1, disabled: true},
	}
	// Exceptions for cursed weapons and mounts do not apply to ALLDRESS.
	exceptions := []int32{3630, 3631, 325, 4289, 327}
	for _, id := range exceptions {
		cls.skills = append(cls.skills, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1})
	}
	s.game.classes[0] = cls
	gear := bag{{def: itemDef{mask: formalMask}}}
	gear[0].ItemID = 6408
	s.bags[s.selected.ObjectID] = gear
	for _, slot := range []int32{-1, 10, -1} {
		gear[0].EquippedSlot = slot
		if err := s.process(s.ctx, packet{0x3f}); err != nil {
			t.Fatal(err)
		}
		got := peerPackets(t, s, 0x58)[0]
		var flag byte
		if slot == 10 {
			flag = 1
		}
		want := packet{0x58}.ints(11).ints(0, 1, 1322).bytes(flag).ints(0, 2, 1177).bytes(flag).ints(0, 1, 1216).bytes(flag).
			ints(1, 1, 5).bytes(0).ints(1, 1, 6).bytes(1).ints(0, 1, 7).bytes(1)
		for _, id := range exceptions {
			want = want.ints(0, 1, id).bytes(flag)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("slot %d: SkillList %x want %x", slot, got, want)
		}
	}
}

// Consume the real stream, including unrelated login and inventory frames.
func formalSkillFrame(t *testing.T, s *play, disabled byte) {
	t.Helper()
	buf := &s.Conn.(*packetSink).buf
	count := 0
	for buf.Len() > 0 {
		if buf.Len() < 3 {
			t.Fatal("truncated packet")
		}
		size := int(le.Uint16(buf.Next(2))) - 2
		if size < 1 || size > buf.Len() {
			t.Fatal("invalid packet length", size)
		}
		p := buf.Next(size)
		if p[0] != 0x58 {
			continue
		}
		count++
		if len(p) < 5 || len(p) != 5+13*int(le.Uint32(p[1:])) {
			t.Fatal("invalid SkillList")
		}
		seen := map[uint32]bool{}
		for r := p[5:]; len(r) > 0; r = r[13:] {
			id := le.Uint32(r[8:])
			switch id {
			case 1322, 1177, 1216:
				if le.Uint32(r) != 0 || r[12] != disabled {
					t.Errorf("skill %d disabled %d want %d", id, r[12], disabled)
				}
				seen[id] = true
			}
		}
		if len(seen) != 3 {
			t.Fatalf("missing mage skills %v", seen)
		}
	}
	if count != 1 {
		t.Errorf("received %d SkillList packets", count)
	}
}

func checkFormalRefusal(t *testing.T, s *play) {
	t.Helper()
	got := peerPackets(t, s, 0x64)[0]
	if !bytes.Equal(got, packet{0x64}.ints(1604, 0)) {
		t.Fatalf("formal refusal %x", got)
	}
}

func TestFormalCastRefusal(t *testing.T) {
	s, _, _ := animationFixture(t)
	cls := s.game.classes[0]
	cls.skills = []skillDefinition{
		{ID: 1177, DisplayID: 1177},
		{ID: 1419, DisplayID: 1420},
		{ID: 318, DisplayID: 5, Mode: "T"},
		{ID: 5, DisplayID: 5, Mode: "P"},
	}
	s.game.classes[0] = cls
	gear := bag{{def: itemDef{mask: formalMask}}}
	gear[0].ItemID, gear[0].EquippedSlot = 6408, 10
	s.bags[s.selected.ObjectID] = gear
	s.mp = 57
	normal := func(id int32) packet { return packet{0x2f}.ints(id, 0).bytes(0) }
	ground := func(id int32) packet { return packet{0xd0}.short(0x2f).ints(11, 12, 13, id, 0).bytes(0) }
	send := func(b packet) {
		t.Helper()
		if err := s.process(s.ctx, b); err != nil {
			t.Fatal(err)
		}
		if s.mp != 57 || !s.ready.IsZero() || len(s.skillReuse) != 0 {
			t.Fatal("cast state changed")
		}
	}
	for _, b := range []packet{normal(1177), normal(1420), ground(1419)} {
		send(b)
		checkFormalRefusal(t, s)
		if len(s.pending) != 0 {
			t.Fatal("queued blocked cast")
		}
	}
	for _, b := range []packet{normal(5), normal(99999), ground(1177), ground(1420), normal(1177)[:9], append(normal(1177), 0)} {
		send(b)
		peerPackets(t, s, 37)
	}
	if err := s.process(s.ctx, ground(1419)[:23]); err != errPacket {
		t.Fatal("ground length", err)
	}
	peerPackets(t, s)
	s.mount = 12621
	send(normal(318))
	peerPackets(t, s, 37)
	s.mount = 0
	s.health = 0
	send(normal(1177))
	peerPackets(t, s, 37)
	s.health = 100
	s.pending = []impact{{}}
	send(ground(1419))
	peerPackets(t, s, 37)
	if len(s.pending) != 1 {
		t.Fatal("interrupted pending cast")
	}
}
