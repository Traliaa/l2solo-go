package interlude

import (
	"testing"
	"time"
)

func checkWolfRevival(t *testing.T, s *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := &s.career.pet
	id, end := s.pet.id, p.until
	send := func(b packet) { t.Helper(); must(s.process(s.ctx, b)) }
	item := s.findItem(wolfScroll)
	if item == nil {
		t.Fatal("missing scroll")
	}
	use := packet{0x14}.ints(item.ObjectID, 0)
	choose := packet{4}.ints(id, 0, 0, 0).bytes(0)
	accept := packet{0xc5}.ints(1510, 1, 0)
	send(accept)
	send(use)
	if !s.petDead() || s.count(wolfScroll) != 4 {
		t.Fatal("wrong target")
	}
	send(choose)
	if s.target != id {
		t.Fatal("dead wolf targeting")
	}
	x := s.selected.PosX
	s.selected.PosX += 1000
	send(use)
	send(packet{0x37}.short(0))
	s.selected.PosX = x
	send(choose)
	if !s.career.revival.due.IsZero() || s.count(wolfScroll) != 4 {
		t.Fatal("out of range")
	}
	s.Conn.(*packetSink).buf.Reset()
	send(use)
	peerPackets(t, s, 0x1b, 0x48, 0x76, 0x6d)
	send(use)
	if s.career.revival.due.IsZero() || s.count(wolfScroll) != 3 {
		t.Fatal("first cast", s.count(wolfScroll), s.pet.pos, position(s.selected))
	}
	send(packet{0x37}.short(0))
	if !s.career.revival.due.IsZero() || s.count(wolfScroll) != 3 {
		t.Fatal("cancel")
	}
	send(choose)
	for i := range 2 {
		now := time.Now()
		send(use)
		due := s.career.revival.due
		if due.Sub(now) < 15*time.Second || s.count(wolfScroll) != int32(2-i) {
			t.Fatal("cast", due, s.count(wolfScroll))
		}
		send(accept)
		must(s.careerTick(due.Add(-401 * time.Millisecond)))
		if !s.petDead() || s.career.revival.launched {
			t.Fatal("early launch")
		}
		must(s.careerTick(due.Add(-400 * time.Millisecond)))
		if !s.career.revival.launched {
			t.Fatal("not launched")
		}
		must(s.careerTick(due.Add(-1)))
		if p.offered {
			t.Fatal("early confirmation")
		}
		must(s.careerTick(due))
		if !p.offered || !s.petDead() {
			t.Fatal("missing confirmation")
		}
		send(use)
		send(accept)
		accept = packet{0xc5}.ints(1510, 1, int32(p.reviveRequest))
		send(packet{0xc5}.ints(1511, 1, int32(p.reviveRequest)))
		if !p.offered || s.count(wolfScroll) != int32(2-i) {
			t.Fatal("duplicate request")
		}
		if i == 0 {
			send(packet{0xc5}.ints(1510, 0, int32(p.reviveRequest)))
			send(accept)
			if !s.petDead() || p.offered || p.until != end {
				t.Fatal("decline")
			}
		}
	}
	send(accept)
	send(accept)
	send(use)
	if p.xp.current != 127158 || p.xp.before != 0 {
		t.Fatal("owner XP", p.xp)
	}
	if s.petDead() || !p.until.IsZero() || p.hp != int32(float64(p.maxHP)*0.65) || p.actor.here.Load() == nil || s.actor.view.Load().petDead {
		t.Fatal("revive", p.hp, p.maxHP)
	}
	must(s.careerTick(end.Add(time.Second)))
	if s.pet.id != id || s.count(wolfScroll) != 1 || s.count(collarID) != 1 || s.progress(230).Vars["Almors"] != 4 {
		t.Fatal("expiry or quest outcome after revive")
	}
}

func checkExpiredOffer(t *testing.T, s *play) {
	t.Helper()
	item := s.findItem(wolfScroll)
	if item == nil {
		t.Fatal("missing scroll")
	}
	for _, cmd := range []packet{packet{4}.ints(s.pet.id, 0, 0, 0).bytes(0), packet{0x14}.ints(item.ObjectID, 0)} {
		if err := s.process(s.ctx, cmd); err != nil {
			t.Fatal(err)
		}
	}
	p := &s.career.pet
	if err := s.careerTick(s.career.revival.due); err != nil || !p.offered {
		t.Fatal("missing offer", err)
	}
	now := p.until.Add(time.Second)
	if err := s.answerWolfRevival(packet{0xc5}.ints(1510, 1, int32(p.reviveRequest)), now); err != nil || !s.petDead() {
		t.Fatal("late acceptance", err)
	}
	if err := s.careerTick(now); err != nil || s.pet.id != 0 {
		t.Fatal("late decay", err)
	}
}
