package interlude

import (
	"bytes"
	"testing"
	"time"
)

// Called with the actual inventory and an isolated PostgreSQL connection.
func checkMovingBowCombat(t *testing.T, s *play, now time.Time) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.selected.PosZ = 0
	start := position(s.selected)
	n := runningTarget(t, s, now)
	n.damage = map[*participant]int64{}
	from := n.location()
	mp := s.mp
	arrows := func() int32 {
		t.Helper()
		v := s.bag().arrowFor("")
		if v == nil {
			t.Fatal("missing arrow stack")
		}
		return v.Quantity
	}
	initial := arrows()
	stats, _, weapon := s.attributes()
	must(s.attackOrFollow(now, n, stats, weapon, nil))
	if s.closingOn != n {
		t.Fatal("no pursuit")
	}
	at := now
	for i := 0; i < 12 && len(s.pending) == 0; i++ {
		if s.mp != mp || arrows() != initial {
			t.Fatal("paid during pursuit")
		}
		at = at.Add(500 * time.Millisecond)
		s.advance(at)
		must(s.tick(at))
	}
	if position(s.selected) == start || n.location() == from || s.closingOn != nil || len(s.pending) != 1 || s.mp != mp-1 || arrows() != initial-1 {
		t.Fatal("moving shot", position(s.selected), n.location(), len(s.pending), s.mp, mp, arrows())
	}
	period := time.Duration(500000/stats.pSpeed) * time.Millisecond
	cycle := period + time.Duration(1500*333/stats.pSpeed)*time.Millisecond
	if s.autoNext != at.Add(cycle) || s.bowReady != at.Truncate(100*time.Millisecond).Add(cycle.Truncate(100*time.Millisecond)) {
		t.Fatal("incorrect reuse", cycle, s.autoNext.Sub(at), s.bowReady.Sub(at))
	}
	// The pursuit uses normal random rolls. The second shot fixes the rolls
	// to guarantee a successful hit even when the first shot misses.
	impact := func(launch time.Time) {
		t.Helper()
		h := s.pending[0]
		if h.target != n || !h.at.Equal(launch.Add(period)) {
			t.Fatal("impact time")
		}
		hp := n.hp
		sink := &s.Conn.(*packetSink).buf
		sink.Reset()
		// This target regenerates one HP per tick between shots.
		before := h.at.Add(-time.Nanosecond)
		if hp < n.maxHP && !n.regen.IsZero() && !before.Before(n.regen) {
			hp = min(n.maxHP, hp+1+int32(before.Sub(n.regen)/regenPeriod))
		}
		must(s.tick(before))
		if n.hp != hp || len(s.pending) != 1 {
			t.Fatal("before impact", n.hp, hp, len(s.pending))
		}
		sink.Reset()
		must(s.tick(h.at))
		if n.hp != hp-h.damage || len(s.pending) != 0 {
			t.Fatal("impact damage", hp, n.hp, h.damage)
		}
		want := packet{0x64}.ints(35, 1, 1, h.damage)
		if h.flags&0x80 != 0 {
			want = packet{0x64}.ints(43, 0)
		}
		count := 0
		for sink.Len() > 0 {
			header := sink.Next(2)
			if len(header) != 2 {
				t.Fatal("short header")
			}
			size := int(le.Uint16(header)) - 2
			if size < 1 || size > sink.Len() {
				t.Fatal("invalid packet")
			}
			if bytes.Equal(sink.Next(size), want) {
				count++
			}
		}
		if count != 1 {
			t.Fatal("impact message count", count)
		}
	}
	impact(at)
	ready := s.bowReady
	roll := func(int32) int32 { return 0 }
	must(s.beginWithRoll(ready.Add(-time.Nanosecond), n, stats, weapon, nil, roll))
	if len(s.pending) != 0 || s.mp != mp-1 || arrows() != initial-1 {
		t.Fatal("early retry")
	}
	must(s.beginWithRoll(ready, n, stats, weapon, nil, roll))
	if len(s.pending) != 1 || s.pending[0].damage <= 0 || s.mp != mp-2 || arrows() != initial-2 {
		t.Fatal("retry at reuse boundary")
	}
	impact(ready)
}
