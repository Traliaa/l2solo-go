package interlude

import (
	"testing"
	"time"
)

func checkTrained(t *testing.T, s *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	at := position(s.selected)
	b := s.career.trained
	if b == nil || b.n.data.ID != 16018 || b.n.data.Title != s.actor.name || !b.n.monster() || b.n.combatResponder() {
		t.Fatal("trained owner")
	}
	ctx, _, db, c := quest404Database(t)
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, at.x, at.y, at.z)
	must(err)
	other := &play{game: s.game, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
	defer other.leave()
	must(other.list(ctx))
	must(other.process(ctx, packet{13}.ints(0)))
	must(other.process(ctx, packet{3}))
	must(other.syncNPCs())
	if other.visible[b.n.id] != b.n || other.careerOwns(b.n, 631, now) || other.count(6643)+other.count(6644) != 0 {
		t.Fatal("foreign observation", position(other.selected), at, other.visible[b.n.id] == b.n, other.count(6643), other.count(6644))
	}
	other.spawnFarm(16018, at, now)
	foreign := other.career.trained.n
	if foreign.data.Title == b.n.data.Title || foreign == b.n {
		t.Fatal("owner isolation")
	}
	must(other.tickFarm(now.Add(5 * time.Minute)))
	if other.career.trained == nil || b.spell.id != 0 {
		t.Fatal("no food or foreign tick")
	}
	must(other.tickFarm(now.Add(6 * time.Minute)))
	if other.career.trained != nil || !liveFarmBeast(b.n) {
		t.Fatal("foreign expiry")
	}
	s.target = b.n.id
	before := s.count(6643)
	must(s.process(s.ctx, packet{0x14}.ints(s.findItem(6643).ObjectID, 0)))
	if s.count(6643) != before-1 || s.count(7185) != 1 || s.career.trained != b {
		t.Fatal("manual feeding")
	}
	s.pathDraw = func(int) int { return 0 }
	defer func() { s.pathDraw = nil }()
	must(s.tickFarm(now.Add(time.Minute * 5)))
	if s.career.trained != b || s.count(6643) != before-1 || b.spell.id == 0 {
		t.Fatal("five minute boundary")
	}
	must(s.tickFarm(now.Add(6 * time.Minute)))
	if s.career.trained != nil || s.count(6643) != before-1 || liveFarmBeast(b.n) {
		t.Fatal("expiry")
	}
	hp, mp, part := s.health, s.mp, s.mpPart
	defer func() { s.health, s.mp, s.mpPart = hp, mp, part }()
	for id := int32(16013); id <= 16018; id++ {
		s.spawnFarm(id, at, now)
		b = s.career.trained
		if b.n.data.farm == nil || len(b.n.data.farm.buffs) != 5 {
			t.Fatal(id)
		}
		mana := b.mana.mp
		must(s.tickFarm(now.Add(5*time.Second - time.Millisecond)))
		if b.spell.id != 0 {
			t.Fatal("early cast")
		}
		must(s.tickFarm(now.Add(5 * time.Second)))
		w := b.spell
		if w.id == 0 || b.mana.mp >= mana {
			t.Fatal("missing buff", id, mana, b.mana.mp)
		}
		must(s.tickFarm(b.ready))
		if h := s.boosts[w.id]; h.level != w.level || !h.until.Equal(b.ready.Add(w.duration)) {
			t.Fatal("buff impact", id, w.id)
		}
		delete(s.boosts, w.id)
		for _, other := range b.n.data.farm.buffs[:3] {
			other.until = now.Add(time.Minute)
			s.applyModifier(now, other.herbEffect)
		}
		must(s.tickFarm(now.Add(12 * time.Second)))
		if b.spell.id != 0 {
			t.Fatal("over threshold", id)
		}
		for _, other := range b.n.data.farm.buffs {
			delete(s.boosts, other.id)
		}
		s.health = s.base().hp / 2
		if len(s.farmRescue(now.Add(13*time.Second))) != 0 {
			t.Fatal("healthy owner")
		}
		s.health = 10
		s.setMana(0)
		if out := s.farmRescue(now.Add(13 * time.Second)); len(out) != 2 || out[0][0] != 0x48 || out[1][0] != 0x76 {
			t.Fatal("rescue", id, b.mana.mp)
		}
		if len(s.farmRescue(now.Add(13*time.Second))) != 0 {
			t.Fatal("duplicate cast")
		}
		must(s.tickFarm(b.ready))
		if id%2 == 1 && s.health <= 10 || id%2 == 0 && s.mp == 0 {
			t.Fatal("recovery", id, s.health, s.mp)
		}
	}
	checkFarmRadius(t, s, now)
	checkFarmDebuffs(t, s, other, now)
	// The quest spawns in a random cell. Find a clear straight leg on the
	// loaded terrain before asserting distance rather than path length.
	from, goal := farmFollowLeg(t, s.game)
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = goal.x, goal.y, goal.z
	defer func() { s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z }()
	s.spawnFarm(16013, from, now)
	b = s.career.trained
	must(s.tickFarm(now.Add(time.Second)))
	if d := distance2(b.n.location(), goal); d >= 360 || d < 100 {
		t.Fatal("follow", d)
	}
	must(s.tickFarm(now.Add(4 * time.Second)))
	if distance2(b.n.location(), goal) != 100 {
		t.Fatal("follow offset")
	}
	s.health = 0
	must(s.tickFarm(now.Add(5 * time.Second)))
	if b.spell.id != 0 {
		t.Fatal("dead owner")
	}
	s.health = hp
	b.n.health(now, b.n.maxHP)
	must(s.tickFarm(now.Add(6 * time.Second)))
	if s.career.trained != nil {
		t.Fatal("dead beast")
	}
}

func farmFollowLeg(t *testing.T, g *Game) (point, point) {
	t.Helper()
	for _, cell := range g.npcs {
		for _, n := range cell {
			if n.data.ID != 21451 {
				continue
			}
			goal := n.location()
			ground, ok := g.geo.nearest(goal)
			if !ok || ground.mask == 0 {
				continue
			}
			goal.z = ground.z
			from := goal
			from.x += 360
			if h, ok := g.geo.nearest(from); ok && h.mask != 0 {
				from.z = h.z
				if g.geo.canMoveToTarget(from, goal, geoPolicy{avoidObstructed: true, pathfinding: true}) {
					return from, goal
				}
			}
		}
	}
	t.Fatal("missing straight farm segment")
	return point{}, point{}
}

func checkFarmDebuffs(t *testing.T, s, a *play, now time.Time) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	oldHP, oldTarget := s.health, s.target
	defer func() { s.health, s.target = oldHP, oldTarget; s.publishPeer() }()
	s.health = s.base().hp
	s.publishPeer()
	a.publishPeer()
	must(s.syncPeers())
	s.target = a.actor.id
	if s.peers[a.actor.id].actor != a.actor {
		t.Fatal("missing attacker")
	}
	at := position(s.selected)
	for id := int32(16013); id <= 16018; id++ {
		for slot := 0; slot < 2; slot++ {
			s.spawnFarm(id, at, now)
			b := s.career.trained
			w := b.n.data.farm.attacks[slot]
			if w.level != [...]int32{2, 2, 3, 3, 1, 1}[id-16013] || w.id < 5196 || w.id > 5199 {
				t.Fatal("template rank", id, w)
			}
			s.pathDraw = func(n int) int {
				if n == 2 {
					return slot
				}
				return 0
			}
			if len(s.farmRetaliate(a.actor, now)) != 0 || len(s.farmDefend(b, now)) != 0 {
				t.Fatal("unprovoked cast")
			}
			must(a.land(b.n, now, 1))
			must(s.tickFarm(now.Add(time.Second)))
			if b.spell.id != w.id || b.victim.actor != a.actor || !b.ready.After(now.Add(time.Second)) {
				t.Fatal("no direct defence", id, w.id, b.spell.id)
			}
			must(s.tickFarm(b.ready.Add(-time.Millisecond)))
			if _, out := a.actor.shields.take(); len(out) != 0 {
				t.Fatal("early impact")
			}
			must(s.tickFarm(b.ready))
			_, out := a.actor.shields.take()
			if len(out) != 1 || out[0].id != w.id || out[0].level != w.level || !out[0].until.Equal(b.ready.Add(w.duration)) || out[0].amount != w.amount {
				t.Fatal("impact", id, w.id, out)
			}
			base, _, _ := a.attributes()
			a.applyModifier(b.ready, out[0].herbEffect)
			after, _, _ := a.attributes()
			if w.id == 5196 && after.pSpeed >= base.pSpeed || w.id == 5197 && after.pDef >= base.pDef || w.id == 5198 && after.run >= base.run || w.id == 5199 && after.mDef >= base.mDef {
				t.Fatal("missing combat penalty", w.id)
			}
			a.publishPeer()
			if len(s.farmRetaliate(a.actor, b.ready)) != 0 {
				t.Fatal("reuse bypass")
			}
			end := b.mana.cooldowns[w.id]
			s.health = .79 * s.base().hp
			if len(s.farmRetaliate(a.actor, end)) != 0 {
				t.Fatal("HP gate")
			}
			s.health = s.base().hp
			s.target = 0
			s.pathDraw = func(n int) int { return n - 1 }
			if len(s.farmRetaliate(a.actor, end)) != 0 {
				t.Fatal("missed one-in-three gate")
			}
			s.pathDraw = func(int) int { return 0 }
			if id == 16013 && slot == 0 {
				s.writes = &pulseWrites{at: end}
				must(s.settlePlayerHit(a.actor, s.actor, s.actor.view.Load().generation, 1, pkContext{}))
				s.writes = nil
				if b.spell.id != w.id || b.victim.actor != a.actor {
					t.Fatal("owner hit failed to refresh attacker")
				}
				s.health = s.base().hp
			} else {
				msgs := s.farmRetaliate(a.actor, end)
				if len(msgs) != 2 || int32(le.Uint32(msgs[0][5:])) != a.actor.id || b.spell.id != w.id {
					t.Fatal("refresh", w.id)
				}
			}
			delete(a.boosts, w.id)
			a.publishPeer()
			s.health = 0
			must(s.tickFarm(b.ready))
			if _, out := a.actor.shields.take(); len(out) != 0 || b.spell.id != 0 {
				t.Fatal("dead owner")
			}
			s.health = s.base().hp
		}
	}
	s.pathDraw = func(int) int { return 0 }
	s.spawnFarm(16014, at, now)
	beast := s.career.trained
	refresh := beast.n.data.farm.attacks[0]
	refresh.until = now.Add(refresh.duration)
	a.applyModifier(now, refresh.herbEffect)
	a.publishPeer()
	endMatch, err := s.game.BeginPvP(s.actor.id, a.actor.id, false)
	must(err)
	defer endMatch()
	must(s.syncMatch())
	must(a.syncMatch())
	must(s.syncPeers())
	s.seat.hits <- matchHit{damage: 1, animation: packet{5}}
	must(s.matchTickAt(now))
	if beast.spell.id != refresh.id || beast.victim.actor != a.actor {
		t.Fatal("match refresh")
	}
	endMatch()
	must(s.syncMatch())
	must(a.syncMatch())
	must(s.syncPeers())
	must(s.tickFarm(beast.ready))
	if _, out := a.actor.shields.take(); len(out) != 0 {
		t.Fatal("cast crossed match boundary")
	}
	delete(a.boosts, refresh.id)
	a.publishPeer()
	for _, reason := range []string{"immune", "resist", "dead", "generation", "replace", "distance", "disconnect", "invincible", "beast death", "owner changed", "owner generation"} {
		s.spawnFarm(16013, at, now)
		b := s.career.trained
		must(a.land(b.n, now, 1))
		must(s.tickFarm(now.Add(time.Second)))
		if b.spell.attack == nil {
			t.Fatal("setup", reason)
		}
		current := a.actor.view.Load()
		changed := *current
		owner := s.actor.view.Load()
		switch reason {
		case "owner generation":
			fresh := *owner
			fresh.generation++
			s.actor.publishView(&fresh)
		case "owner changed":
			b.owner = a.actor
		case "invincible":
			changed.farmProtected = true
		case "beast death":
			b.n.health(now, b.n.maxHP)
		case "immune":
			changed.traits.immune = true
		case "resist":
			changed.mDef = 100000
			s.pathDraw = func(n int) int { return n - 1 }
		case "dead":
			changed.dead = true
		case "generation":
			changed.generation++
		case "replace":
			s.spawnFarm(16015, at, now)
		case "distance":
			changed.x += 1500
		case "disconnect":
			a.actor.publishView(nil)
		}
		if reason != "disconnect" {
			a.actor.publishView(&changed)
		}
		must(s.tickFarm(b.ready))
		if _, out := a.actor.shields.take(); len(out) != 0 {
			t.Fatal("unexpected debuff", reason)
		}
		a.actor.publishView(current)
		s.actor.publishView(owner)
		s.pathDraw = func(int) int { return 0 }
	}

	// Reconnect as the same character while a cast is in flight.
	s.spawnFarm(16015, at, now)
	b := s.career.trained
	must(a.land(b.n, now, 1))
	must(s.tickFarm(now.Add(time.Second)))
	if b.spell.attack == nil {
		t.Fatal("relogin setup")
	}
	old := a.actor
	a.leave()
	*a = play{game: s.game, user: a.user, ctx: a.ctx, stream: &stream{Conn: &packetSink{}}}
	must(a.list(a.ctx))
	must(a.process(a.ctx, packet{13}.ints(0)))
	must(a.process(a.ctx, packet{3}))
	a.publishPeer()
	must(s.syncPeers())
	if a.actor == old || a.actor.id != old.id {
		t.Fatal("relogin identity")
	}
	must(s.tickFarm(b.ready))
	for _, v := range []*participant{a.actor, old} {
		if _, out := v.shields.take(); len(out) != 0 {
			t.Fatal("relogin inherited cast")
		}
	}
}

func checkFarmRadius(t *testing.T, s *play, now time.Time) {
	t.Helper()
	hp, draw := s.health, s.pathDraw
	defer func() { s.health, s.pathDraw = hp, draw }()
	s.health = 1
	at := position(s.selected)
	for _, z := range []int32{1999, 2000, 2001} {
		p := at
		p.z += z
		s.spawnFarm(16013, p, now)
		b := s.career.trained
		rolls := 0
		s.pathDraw = func(int) int { rolls++; return 0 }
		if err := s.tickFarm(now.Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		s.farmRescue(now.Add(6 * time.Second))
		want := 0
		if z < 2000 {
			want = 2
		}
		if rolls != want || b.spell.id != 0 {
			t.Fatal("owner radius", z, rolls, want)
		}
	}
}
