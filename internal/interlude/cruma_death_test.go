package interlude

import (
	"database/sql"
	"testing"
	"time"
)

// Reuse the same CT0 spawn and its real 35s respawn clock. Only the town
// destination is local to this flat tile. No combat target is injected.
func checkCrumaQADeath(t *testing.T, first *play, n *npc, reader *sql.DB, now time.Time, xp int64) {
	t.Helper()
	g, ctx := first.game, first.ctx
	path := qaPaths[4]
	id := trioID{user: first.user, name: path.name, id: first.actor.id, class: path.second}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(kills, scrolls int) {
		t.Helper()
		var saved int64
		var sp, count, stacks int
		must(reader.QueryRowContext(ctx, `SELECT xp,sp,(SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=c.object_id AND item_id=1805),
 (SELECT count(*) FROM interlude_items WHERE character_id=c.object_id AND item_id=1805)
 FROM interlude_characters c WHERE object_id=$1 AND owner_name=$2`, id.id, id.user).Scan(&saved, &sp, &count, &stacks))
		if saved != xp+int64(kills)*4056 || sp != 17+kills*264 || count != scrolls || stacks != 1 || len(g.ground.items) != 0 || len(g.ground.pending) != 0 {
			t.Fatal("death rewards", kills, scrolls, saved-xp, sp, count, stacks)
		}
	}
	check(1, 1)
	g.active = map[string]bool{id.user: true}
	g.npcs = cells{cellID(n.point): {n}}
	g.mobiles = []*npc{n}
	town := n.point
	town.x -= 250
	g.restart.towns = map[string][]point{"talking_island_town": {town}}
	parent := starterFor(id.class)
	base := g.classes[parent]
	base.points = []point{town}
	g.classes[parent] = base
	campus := courseMap{racial: true, qaEquipment: true, knight: true, populationSecond: true}
	a := qaActor{path: path, id: id}
	a.session = worldTrio{g: g, qa: true, campus: campus, members: []*play{first}, ids: []trioID{id}}
	defer func() {
		if len(a.session.members) > 0 {
			if err := a.session.close(); err != nil {
				t.Error(err)
			}
		}
	}()
	s := first
	connect := func() {
		t.Helper()
		must(a.session.open(ctx, []trioID{id}))
		s = a.session.members[0]
		s.combatRoll = first.combatRoll
		a.party = huntingParty{members: a.session.members, campus: &campus}
		a.party.qaAnchor(s)
		s.qaResumeIvory()
		a.snapshot()
	}
	tick := func() {
		t.Helper()
		cursor, trip := a.party.response.cursor, a.party.trip
		must(a.party.pulse(now))
		a.snapshot()
		a.observeHunt(now, cursor, trip)
		if reason, stop := a.watch.observe(now, a.path, a.current); stop {
			t.Fatal("QA watch", reason)
		}
		now = now.Add(200 * time.Millisecond)
	}
	for round := 1; round <= 2; round++ {
		s.takeDamageAt(s.health, now)
		if s.health != 0 {
			t.Fatal("death", round)
		}
		must(a.session.close())
		connect()
		if !s.ownsSessionCharacter() || s.ownsCharacter() || s.health != 0 || s.actor.here.Load() != nil {
			t.Fatal("dead admission", round)
		}
		// Admission must not grant a second session or allow an attack while dead.
		other := worldTrio{g: g, qa: true, campus: campus}
		if err := other.open(ctx, []trioID{id}); err == nil || len(other.members) != 0 {
			t.Fatal("duplicate session", round)
		}
		must(s.processAt(ctx, packet{4}.ints(n.id, 0, 0, 0).bytes(0), now))
		if s.target != 0 || s.auto != nil || len(s.pending) != 0 || s.health != 0 {
			t.Fatal("dead command", round)
		}
		check(round, 1)
		tick()
		pos := position(s.selected)
		if s.health != s.base().hp*.65 || !s.ownsCharacter() || a.party.home != pos || a.party.focus != nil || distance3(pos, town) > 75 {
			t.Fatal("scheduler revival", round, s.health, pos, a.party.home)
		}
		var persisted point
		must(reader.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=$1", id.id).Scan(&persisted.x, &persisted.y, &persisted.z))
		if persisted != pos {
			t.Fatal("town position", pos, persisted)
		}
		must(a.session.close())
		connect()
		// RequestRestartPoint puts the actor five units above the floor.
		// CharacterSelected reprojects the persisted position onto that floor.
		floor, ok := g.geo.entrySurface(persisted)
		if !ok || persisted.z != floor.z+5 {
			t.Fatal("restart surface", persisted, floor.z)
		}
		entry := point{persisted.x, persisted.y, floor.z}
		if position(s.selected) != entry || s.health != s.base().hp*.65 || a.party.home != entry {
			t.Fatal("second admission", round, s.health)
		}
		check(round, 1)
		// First respawn misses the recipe. Only the next one earns a second scroll.
		draws := 0
		s.dropRoll = func() float64 {
			draws++
			if draws == 10 && round == 2 {
				return 0.000392
			}
			return 0.999999
		}
		deadline := n.revive
		if !now.Before(deadline) {
			t.Fatal("early respawn", round)
		}
		for now.Before(deadline) {
			tick()
			if n.hp != 0 || s.auto != nil || len(s.pending) > 0 {
				t.Fatal("attacked corpse", round)
			}
		}
		check(round, 1)
		hits := 0
		for i := 0; i < 450; i++ {
			before := n.hp
			tick()
			if n.hp < before {
				hits++
			}
			if hits > 0 && n.hp == 0 {
				break
			}
		}
		if hits < 2 || n.hp != 0 || draws < 10 || !n.revive.After(now) {
			t.Fatal("hunt after revival", round, hits, n.hp, draws, s.health, s.target, len(s.visible), a.party.trip != nil)
		}
		for i := 0; i < 60; i++ {
			tick()
		}
		if s.count(1805) != int32(round) || s.auto != nil || len(s.pending) != 0 || a.party.focus != nil {
			t.Fatal("resumed loot", round, s.count(1805), s.picking)
		}
		check(round+1, round)
	}
	must(a.session.close())
	connect()
	check(3, 2)
	if s.selected.Xp != xp+3*4056 || s.selected.Sp != 17+3*264 || s.count(1805) != 2 {
		t.Fatal("final admission")
	}
}
