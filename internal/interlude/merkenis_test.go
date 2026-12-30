package interlude

import (
	"bytes"
	"errors"
	"testing"
)

func TestMerkenisCommittedSpeech(t *testing.T) {
	g := &Game{}
	n := &npc{id: 71, data: &npcData{ID: 27022}}
	makePlayer := func(id, x int32, visible bool) (*play, *kreedSink) {
		w := &kreedSink{}
		p := &play{game: g, stream: &stream{Conn: w}}
		p.actor = &participant{id: id}
		p.actor.here.Store(&presence{point{x, 0, 0}, 21})
		p.joinChat()
		if visible {
			p.visible = map[int32]*npc{n.id: n}
		}
		return p, w
	}
	killer, self := makePlayer(1, 0, true)
	peer, other := makePlayer(2, 1800, true)
	hidden, none := makePlayer(3, 10, false)
	far, _ := makePlayer(4, 8192, true)
	killer.journal[170] = 1
	failure := errors.New("rollback")
	grant := func(x *dwarfStep) error {
		x.stage = 1
		x.delta = map[int32]int32{}
		x.resolve()
		if failure != nil {
			return failure
		}
		killer.journal[170] = x.stage
		return nil
	}
	if err := killer.merkenisKill(n, grant); err != failure || len(self.frames) != 0 || len(peer.inbox) != 0 {
		t.Fatal("speech before commit", err)
	}
	failure = nil
	for range 2 {
		if err := killer.merkenisKill(n, grant); err != nil {
			t.Fatal(err)
		}
	}
	if len(far.inbox) != 0 || len(killer.inbox) != 0 {
		t.Fatal("wrong recipients")
	}
	for _, p := range []*play{peer, hidden} {
		if err := p.socialTick(); err != nil {
			t.Fatal(err)
		}
	}
	if len(none.frames) != 0 {
		t.Fatal("unknown NPC")
	}
	want := packet{2}.ints(71, 0, 1027022).text("Send my soul to Lich King Icarus...")
	for _, w := range []*kreedSink{self, other} {
		if len(w.frames) != 1 || len(w.frames[0]) != len(want)+2 || !bytes.Equal(w.frames[0][2:], want) {
			t.Fatal(w.frames)
		}
	}
}

func TestMerkenisFilterLeavesOtherNpcSayUntouched(t *testing.T) {
	s, _ := peerPair(t)
	other := packet{2}.ints(71, 0, 1000000+27021).text("other")
	s.inbox <- packet{2}.ints(72, 0, 1000000+27022).text("hidden")
	s.inbox <- other
	if err := s.socialTick(); err != nil {
		t.Fatal(err)
	}
	if got := peerPackets(t, s, 2); !bytes.Equal(got[0], other) {
		t.Fatal(got)
	}
}
