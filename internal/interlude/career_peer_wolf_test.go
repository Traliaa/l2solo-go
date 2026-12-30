package interlude

import (
	"context"
	"testing"
	"time"

	"l2solo/internal/storage"
)

var hatchlingCases = map[string]struct{ flute, before, after int32 }{
	"wind":     {3500, 2923598, 2908983},
	"stars":    {3501, 2467742, 2456050},
	"twilight": {3502, 1571632, 1569440},
}

func expectedPetXP(control int32) (int32, int32) {
	for _, c := range hatchlingCases {
		if c.flute == control {
			return c.before, c.after
		}
	}
	return 127158, 125126
}
func TestWolfDeathPenalty(t *testing.T) {
	w := &petTemplate{npc: &npcData{Level: 15}, stats: map[string]int32{"exp": 127158, "next": 164436}, previous: map[string]int32{"exp": 96636}}
	for _, test := range []struct{ initial, after, level int32 }{{127158, 125126, 14}, {129190, 127158, 15}, {140000, 137968, 15}} {
		x := petExperience{current: test.initial}
		x.lose(w)
		x.lose(w)
		if l, _ := x.stats(w); l != test.level || x.current != test.after {
			t.Fatal("loss", l, x)
		}
		x.restore(100)
		x.restore(100)
		if x.current != test.initial || x.before != 0 {
			t.Fatal("restore", x)
		}
	}
}

func checkPeerWolfRevival(t *testing.T, a *play, relogin func() *play) {
	t.Helper()
	g := a.game
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id, pos := a.pet.id, a.pet.pos
	before, after := expectedPetXP(a.pet.template.controlID)
	a.selected.PosX, a.selected.PosY, a.selected.PosZ = pos.x, pos.y, pos.z
	a.actor.here.Store(&presence{pos, a.base().level})
	a.publishPeer()
	// Locate a walkable approach to the actual duel site, outside cast range.
	var start point
	for _, d := range []point{{560, 0, 0}, {-560, 0, 0}, {0, 560, 0}, {0, -560, 0}, {448, 320, 0}, {-448, -320, 0}} {
		b := point{pos.x + d.x, pos.y + d.y, pos.z}
		h, ok := g.geo.nearest(b)
		if !ok || h.mask == 0 {
			continue
		}
		b.z = h.z
		if g.geo.canMoveToTarget(b, pos, geoPolicy{}) && g.geo.canSeeTarget(b, pos) {
			start = b
			break
		}
	}
	if start == (point{}) {
		t.Fatal("no route", pos)
	}
	helper := func() *play {
		ctx, _, db, c := quest404Database(t)
		_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=11,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, g.experience.ToLevel[40], start.x, start.y, start.z)
		must(err)
		s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, wolfScroll, 4) }))
		return s
	}
	b, c := helper(), helper()
	defer b.leave()
	defer c.leave()
	choose := packet{4}.ints(id, 0, 0, 0).bytes(0)
	accept := packet{0xc5}.ints(1510, 1, 0)
	use := func(s *play) {
		t.Helper()
		item := s.findItem(wolfScroll)
		if item == nil {
			t.Fatal("missing scroll")
		}
		must(s.process(s.ctx, packet{0x14}.ints(item.ObjectID, 0)))
	}
	approach := func(s *play) {
		t.Helper()
		must(s.syncPeers())
		must(s.process(s.ctx, choose))
		if s.target != id {
			t.Fatal("foreign wolf targeting")
		}
		use(s)
		r := &s.career.revival
		if len(s.move.path) == 0 || !r.due.IsZero() || s.count(wolfScroll) != 4 {
			t.Fatal("premature spend", position(s.selected), start, pos)
		}
	}
	arrive := func(s *play) {
		t.Helper()
		now := time.Now()
		for range 64 {
			now = now.Add(10 * time.Second)
			s.advance(now)
			if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
				s.nextSegment(now)
			}
			must(s.careerTick(now))
			if !s.career.revival.due.IsZero() {
				break
			}
		}
		if s.career.revival.due.IsZero() || distance2(position(s.selected), pos) >= s.wolfReach(a.career.pet.body) || s.count(wolfScroll) != 3 {
			t.Fatal("arrival", position(s.selected), pos, s.count(wolfScroll))
		}
	}
	approach(b)
	must(b.process(b.ctx, packet{0x37}.short(0)))
	if b.count(wolfScroll) != 4 || len(b.move.path) > 0 || b.career.revival.body != nil {
		t.Fatal("cancel walk")
	}
	approach(b)
	a = relogin()
	if a.career.pet.xp.current != after || a.career.pet.xp.before != before {
		t.Fatal("XP after relog", a.career.pet.xp)
	}
	must(b.careerTick(time.Now()))
	if b.career.revival.body != nil || b.count(wolfScroll) != 4 {
		t.Fatal("stale session")
	}
	// The owner reappears near the same corpse for the visibility test.
	a.selected.PosX, a.selected.PosY, a.selected.PosZ = pos.x, pos.y, pos.z
	a.actor.here.Store(&presence{pos, a.base().level})
	a.publishPeer()
	approach(b)
	arrive(b)
	approach(c)
	arrive(c)
	done := make(chan error, 1)
	go func() { done <- b.careerTick(b.career.revival.due) }()
	otherErr := c.careerTick(c.career.revival.due)
	must(<-done)
	must(otherErr)
	must(b.process(b.ctx, accept))
	must(c.process(c.ctx, accept))
	if !a.petDead() || a.career.pet.offered {
		t.Fatal("foreign mutation")
	}
	must(a.careerTick(time.Now()))
	p := &a.career.pet
	req := p.body.offer.Load()
	if !p.offered || req == nil || req.name != b.selected.Name && req.name != c.selected.Name {
		t.Fatal("owner confirmation")
	}
	use(b)
	if b.count(wolfScroll) != 3 {
		t.Fatal("duplicate proposal")
	}
	must(a.process(a.ctx, packet{0xc5}.ints(1510, 0, int32(p.reviveRequest))))
	if !a.petDead() || p.xp.current != after || p.body.offer.Load() != nil {
		t.Fatal("decline")
	}
	use(b)
	must(b.careerTick(b.career.revival.due))
	must(a.careerTick(time.Now()))
	accept = packet{0xc5}.ints(1510, 1, int32(p.reviveRequest))
	must(a.process(a.ctx, accept))
	must(a.process(a.ctx, accept))
	checkPetXPStatus(t, a, a.pet.template.npc.Level, before)
	if a.petDead() || p.xp.current != before || p.xp.before != 0 || !p.until.IsZero() || a.count(wolfScroll) != 0 || b.count(wolfScroll) != 2 || c.count(wolfScroll) != 3 {
		t.Fatal("peer resurrection", p.xp)
	}
	must(b.syncPeers())
	use(b)
	if b.count(wolfScroll) != 2 {
		t.Fatal("live target")
	}
}

func checkPetXPStatus(t *testing.T, s *play, level, xp int32) {
	t.Helper()
	msg := s.wolfStatus()
	tail := msg[len(msg)-28:]
	if msg[0] != 0xb5 || int32(le.Uint32(tail)) != level || le.Uint64(tail[4:]) != uint64(xp) || le.Uint64(tail[12:]) > uint64(xp) || le.Uint64(tail[20:]) <= uint64(xp) {
		t.Fatal("wrong pet XP status", tail)
	}
}
