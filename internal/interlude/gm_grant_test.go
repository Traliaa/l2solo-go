package interlude

import (
	"bytes"
	"testing"
	"time"
)

func testGMGrants(t *testing.T, s *play, sink *packetSink) {
	t.Helper()
	send := func(cmd string) {
		t.Helper()
		sink.buf.Reset()
		if err := s.process(s.ctx, packet{0x21}.text("admin_grant "+cmd)); err != nil {
			t.Fatal(err)
		}
	}
	prepare := func(cmd string) string {
		t.Helper()
		send(cmd)
		if s.gmPending == nil {
			t.Fatalf("no preview for %s: %x", cmd, sink.buf.Bytes())
		}
		confirm := "confirm " + s.gmPending.token
		b := packet{}.text(confirm)
		if !bytes.Contains(sink.buf.Bytes(), b[:len(b)-2]) {
			t.Fatal("missing confirmation")
		}
		return confirm
	}
	for _, cmd := range []string{"item", "level", "skill"} {
		send(cmd)
		if len(sink.buf.Bytes()) < 3 || sink.buf.Bytes()[2] != 15 {
			t.Fatal(cmd)
		}
	}
	for _, cmd := range []string{"item target 57 1", "item self 57 0", "item self 57 -1", "item self 57 2147483648", "item self 99999999 1", "skill self 99999999 1", "level self 0", "level self 999", "level self 2 3"} {
		send(cmd)
		if s.gmPending != nil {
			t.Fatal(cmd)
		}
	}
	old := prepare("item self 57 100")
	s.gmPending.until = time.Now()
	send(old)
	send(prepare("item self 57 100") + "x")
	if s.count(57) != 123 {
		t.Fatal("stale confirmation")
	}
	cmd := prepare("item self 57 100")
	send(cmd)
	send(cmd)
	send(prepare("item self 57 2147483647"))
	if s.count(57) != 223 {
		t.Fatal("gold", s.count(57))
	}
	send(prepare("item self 1 2"))
	n := 0
	for _, h := range s.bag() {
		if h.ItemID == 1 && h.Quantity == 1 {
			n++
		}
	}
	if n != 2 {
		t.Fatal("separate weapons", n)
	}
	send(prepare("level self 20"))
	if s.base().level != 20 {
		t.Fatal("level", s.base().level)
	}
	send(prepare("level self 1"))
	if s.base().level != 1 || s.actor.progress.Load().Xp != s.selected.Xp {
		t.Fatal("level down")
	}
	send(prepare("skill self 3 2"))
	send(prepare("skill self 3 1"))
	s.learned = nil
	if err := s.resumeTraining(s.ctx); err != nil {
		t.Fatal(err)
	}
	if len(s.learned) != 1 || s.learned[0].ID != 3 || s.learned[0].DisplayLevel != 2 || s.selected.Sp != 17 {
		t.Fatal("skill persistence", len(s.learned), s.selected.Sp, s.game.teachers == nil)
	}
	t.Logf("GM catalog %d skill ranks", len(s.game.gmSkills))
	_, _, _, key := quest404Database(t)
	login := func() *play {
		other := &play{game: s.game, ctx: s.ctx, user: key.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}

		if err := other.list(s.ctx); err != nil {
			t.Fatal(err)
		}
		for _, b := range []packet{packet{13}.ints(0), {3}} {
			if err := other.process(s.ctx, b); err != nil {
				t.Fatal(err)
			}
		}
		return other
	}
	other := login()
	defer func() { other.leave() }()
	other.publishPeer()
	s.publishPeer()
	s.target = key.id
	s.peers = map[int32]knownPeer{key.id: {actor: other.actor, view: other.actor.view.Load()}}
	cmd = prepare("item target 57 50")
	s.target = 0
	send(cmd)
	if other.count(57) != 123 {
		t.Fatal("changed target")
	}
	s.target = key.id
	for _, op := range []string{"item target 57 50", "level target 10", "skill target 3 2"} {
		cmd = prepare(op)
		done := make(chan error, 1)
		go func() { done <- s.process(s.ctx, packet{0x21}.text("admin_grant "+cmd)) }()
	wait:
		for {
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
				break wait
			case <-time.After(time.Millisecond):
				if err := other.gmTick(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if other.count(57) != 173 || other.base().level != 10 || len(other.learned) != 1 {
		t.Fatal("recipient not updated")
	}
	other.leave()
	other = login()
	if other.count(57) != 173 || other.base().level != 10 || len(other.learned) != 1 || s.count(57) != 223 || s.base().level != 1 {
		t.Fatal("target isolation")
	}
	s.target = 0
	s.peers = nil
}

func TestGMUnlock(t *testing.T) {
	d := skillDefinition{ID: 239, DisplayID: 239, DisplayLevel: 2}
	tmpl := template{skills: []skillDefinition{d}, level: 20, unlocks: []unlock{{20, d}}}
	if got := tmpl.shownSkills(); len(got) != 1 {
		t.Fatal("duplicate automatic skill")
	}
}
