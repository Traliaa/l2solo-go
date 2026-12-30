package interlude

import (
	"context"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkFarmPet(t *testing.T, owner, login func() *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, a := owner(), login()
	defer s.leave()
	defer func() { a.leave() }()
	for _, id := range []int32{collarID, 2505} {
		must(a.exchange(func(ctx context.Context, q *storage.Queries) error { return a.give(ctx, q, id, 1) }))
	}
	must(a.process(a.ctx, packet{0x14}.ints(a.findItem(collarID).ObjectID, 0)))
	must(a.process(a.ctx, packet{0x8b}.ints(a.findItem(2505).ObjectID, 1)))
	must(a.process(a.ctx, packet{0x8a}.ints(a.career.pet.bag[0].ObjectID)))
	a.publishPeer()
	s.publishPeer()
	must(s.syncPeers())
	now := time.Now()
	s.spawnFarm(16013, a.pet.pos, now)
	b := s.career.trained
	must(a.syncNPCs())
	must(s.syncNPCs())
	// onOwnerGotAttacked requires an exact active skill, not a matching
	// stack group or the owner's selected target.
	mob := s.spawnCareer(631, 21824, a.pet.pos, time.Time{})
	group := b.n.data.farm.attacks[0].group
	mob.curses = map[string]appliedCurse{group: {npcCurse: &npcCurse{group: group}, until: now.Add(time.Minute)}}
	s.target = a.actor.id
	s.health = s.base().hp
	before := b.mana.mp
	s.damageFrom(mob, 1, now, func(int32) int32 { return 0 })
	s.startFight(mob, b.n, now)
	if s.health != s.base().hp-1 || b.spell.id != 0 || b.mana.mp != before || s.career.fights[mob].target != nil {
		t.Fatal("unrelated NPC triggered defence")
	}
	s.removeCareerNPC(mob)
	if err := a.landFrom(b.n, now, 1, false, nil, a.pet.id+1); err != errRefused || b.n.farmAggressor != nil {
		t.Fatal("stale pet id")
	}
	a.target = b.n.id
	must(a.process(a.ctx, packet{0x45}.ints(16, 0).bytes(0)))
	hit := a.career.attack.hit
	if hit.IsZero() || a.career.attack.damage <= 0 {
		t.Fatal("missing wolf attack", a.career.attack)
	}
	must(a.duelTick(hit))
	pet := a.career.pet.actor
	if b.n.hate[pet] <= 0 || b.n.damage[a.actor] <= 0 {
		t.Fatal("wolf credit")
	}
	if !a.visibleFarmPet(pet) || !s.visibleFarmPet(pet) {
		t.Fatal("pet hidden")
	}
	known := s.peers[a.actor.id]
	delete(s.peers, a.actor.id)
	if s.visibleFarmPet(pet) || s.farmVictim(*b.n.farmAggressor) != nil {
		t.Fatal("unseen pet")
	}
	s.peers[a.actor.id] = known
	base := a.petStats(hit)
	mp := b.mana.mp
	must(s.tickFarm(hit))
	w := b.n.data.farm.attacks[0]
	if b.spell.id != w.id || b.victim.actor != pet {
		t.Fatal("wrong response to wolf", b.spell.id, b.victim.actor == a.actor)
	}
	must(s.tickFarm(b.ready))
	must(s.tickFarm(b.ready))
	if b.mana.mp != mp-float64(w.initial+w.cost) || len(s.farmDefend(b, b.ready)) != 0 {
		t.Fatal("MP/reuse")
	}
	if _, out := a.actor.shields.take(); len(out) != 0 {
		t.Fatal("master hit")
	}
	must(a.tickPetArea(b.ready))
	if a.career.pet.ailments[w.group].id != w.id {
		t.Fatal("missing pet penalty", w.id)
	}
	old := *b.n.farmAggressor
	a.leave()
	a = login()
	if s.farmVictim(old) != nil || s.visibleFarmPet(pet) {
		t.Fatal("stale wolf")
	}
	a.publishPeer()
	must(s.syncPeers())
	if a.career.pet.ailments[w.group].id != w.id || !a.career.pet.effects[w.id].IsZero() {
		t.Fatal("lost pet penalty on relogin")
	}

	pet = a.career.pet.actor
	for id := int32(16013); id <= 16018; id++ {
		for slot := 0; slot < 2; slot++ {
			s.spawnFarm(id, a.pet.pos, now)
			b = s.career.trained
			w = b.n.data.farm.attacks[slot]
			if a.career.pet.ailments[w.group].id != 0 {
				continue
			}
			must(a.landFrom(b.n, now, 1, false, nil, a.pet.id))
			s.pathDraw = func(n int) int {
				if n == 2 {
					return slot
				}
				return 0
			}
			must(s.tickFarm(now))
			if b.spell.id != w.id {
				t.Fatal("no response", id, w.id)
			}
			must(s.tickFarm(b.ready))
			must(a.tickPetArea(b.ready))
		}
	}
	stats := a.petStats(now)
	if stats.speed >= base.speed || stats.defence >= base.defence || stats.run >= base.run || stats.mDef >= base.mDef {
		t.Fatal("missing wolf penalties", len(a.career.pet.ailments), stats, base)
	}
	must(a.tickPetArea(now.Add(time.Hour)))
	if len(a.career.pet.ailments) != 0 || a.petStats(now) != base {
		t.Fatal("wolf expiry")
	}
	for _, reason := range []string{"protected", "resist", "replacement", "owner death", "hidden", "disconnect"} {
		s.pathDraw = func(int) int { return 0 }
		s.spawnFarm(16013, a.pet.pos, now)
		b = s.career.trained
		must(a.landFrom(b.n, now, 1, false, nil, a.pet.id))
		must(s.tickFarm(now))
		if b.victim.actor != pet {
			t.Fatal("pet setup", reason)
		}
		current, master := pet.view.Load(), a.actor.view.Load()
		changed, m := *current, *master
		switch reason {
		case "protected":
			changed.farmProtected = true
		case "resist":
			changed.mDef = 100000
			s.pathDraw = func(n int) int { return n - 1 }
		case "replacement":
			m.companion = &participant{id: pet.id, master: a.actor}
		case "owner death":
			m.dead = true
		case "hidden":
			delete(s.peers, a.actor.id)
		case "disconnect":
			a.leave()
		}
		if reason != "disconnect" {
			pet.publishView(&changed)
			a.actor.publishView(&m)
		}
		must(s.tickFarm(b.ready))
		if _, out := pet.shields.take(); len(out) != 0 || b.victim.actor != nil || b.spell.id != 0 {
			t.Fatal("invalid impact", reason)
		}
		if reason == "disconnect" {
			break
		}
		pet.publishView(current)
		a.actor.publishView(master)
		must(s.syncPeers())
	}
}
