//go:build localdev && botworldtest

package interlude

import (
	"testing"
	"time"
)

func TestLocalSquad(t *testing.T) {
	checkLiveHunt(t, false)
}
func TestLocalPopulation(t *testing.T) { checkLiveHunt(t, true) }
func checkLiveHunt(t *testing.T, pool bool) {
	env, size := "TEST_SQUAD_DB", 2
	if pool {
		env, size = "TEST_POPULATION_DB", 1000
	}
	db := botWorldDB(t, env)
	ctx := t.Context()
	g := huntFixture(t, db, size, false)()
	configureHunt(g, 1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Potions are consumed in combat. Use a separate material to audit loot.
	g.defs[1870] = itemDef{slot: -1, stackable: true}
	n := g.mobiles[0]
	n.data.Stats.Attack.Power = 3
	n.point = point{spawnX + 140, spawnY, spawnZ}
	n.maxHP, n.hp, n.respawn = 1400, 1400, time.Hour
	n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 40, Max: 40, Chance: 100}}}, {Chance: 100, Items: []dropEntry{{ID: 1870, Min: 1, Max: 1, Chance: 100}}}}
	g.mobiles = g.mobiles[:1]
	g.npcs = cells{cellID(n.point): {n}}
	user := "localbot2dps"
	if pool {
		user = populationFixture(t, g)
	}
	player := &play{ctx: ctx, game: g, user: user, stream: &stream{Conn: &packetSink{}}}
	must(player.list(ctx))
	must(player.process(ctx, packet{13}.ints(0)))
	defer player.leave()
	must(player.process(ctx, packet{3}))
	player.watchAnimations()
	player.publishPeer()
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, 1)}
	if pool {
		w.population = &localPopulation{}
	}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	tank, dps, healer := w.owned[1], w.owned[0], w.owned[2]
	if pool {
		tank, dps, healer = w.owned[0], w.owned[2], w.owned[1]
		t.Log("selected", len(w.population.candidates), tank.user, dps.user, healer.user)
		if len(w.population.candidates) != 3000 || tank.user != "localbot1dps" || dps.user != "localbot1tank" || healer.user != "localbot999healer" {
			t.Fatal("bad composition")
		}
	}
	r := tank.actor.roster()
	if r == nil || len(r.members) != 3 || r.members[0] != tank.actor || dps.actor.roster() != r || healer.actor.roster() != r || player.actor.roster() != nil {
		t.Fatal("autonomous composition")
	}
	syncPlayers(t, player)
	if len(player.peers) != 3 {
		t.Fatal("visible bots", len(player.peers))
	}
	now := time.Now()
	tick := func() {
		now = now.Add(100 * time.Millisecond)
		must(w.pulse(now))
		player.advance(now)
		must(player.syncNPCs())
		must(player.tick(now))
		syncPlayers(t, player)
		must(player.flushAnimations())
	}
	if !g.match(player.actor, 0x6f, packet{}.ints(1, 0, 0), now, false) {
		t.Fatal("waiting list")
	}
	tick()
	if offer := player.actor.invite; offer == nil || offer.leader != tank.actor || player.actor.roster() != nil {
		t.Fatal("missing invitation")
	}
	must(player.process(ctx, packet{0x2a}.ints(1)))
	if pool {
		cursor := player.actor.roster().cursor
		for _, slot := range []**play{&dps, &healer, &tank} {
			old := *slot
			oldID := old.actor.id
			old.leave()
			tick()
			if r := player.actor.roster(); r != nil && r.members[0] == player.actor {
				if len(r.members) != 3 || len(w.owned) != 2 || player.actor.pendingInvite.Load() {
					t.Fatal("bot acted as visitor")
				}
				must(player.process(ctx, packet{0xd0}.short(4).text(dps.actor.name)))
				tick()
			}
			if player.actor.roster() == nil || player.actor.roster().cursor != cursor || len(player.actor.roster().members) != 4 || w.owners[oldID] != nil || g.active[old.user] || len(w.owned) != 3 {
				t.Fatal("replacement broke party", old.user)
			}
			*slot = w.owned[len(w.owned)-1]
			if (*slot).user == old.user || (*slot).selected.ClassID != old.selected.ClassID || (*slot).actor.roster() != player.actor.roster() {
				t.Fatal("wrong substitute")
			}
			t.Log("replaced", old.user, (*slot).user)
		}
		if player.actor.roster().members[0] != tank.actor || healer.user == "localbot1healer" || healer.user == "localbot2healer" {
			t.Fatal("leadership or unsuitable replacement")
		}
	}
	player.health = 40
	player.publishPeer()
	for range 12 {
		tick()
	}
	t.Log("player hp, healer mp", player.health, healer.mp)
	if player.shown == nil || len(player.shown.members) != 4 || player.health < 58 || healer.mp != 80 {
		t.Fatal("heal or roster")
	}
	all := []*play{tank, dps, healer, player}
	before := map[*play]int32{}
	for _, s := range all {
		before[s] = s.count(1870)
	}
	attacked := false
	for range 800 {
		tick()
		if !attacked && n.damage[dps.actor] > 0 {
			if n.damage[tank.actor] <= 0 {
				t.Fatal("dps before tank")
			}
			must(player.engage(now, n, true))
			attacked = true
		}
		if n.hp == 0 && len(g.ground.items) == 0 {
			tick()
			break
		}
	}
	t.Log("damage tank dps healer player", n.damage[tank.actor], n.damage[dps.actor], n.damage[healer.actor], n.damage[player.actor], "remaining", n.hp, len(g.ground.items))
	if !attacked || n.hp != 0 || n.damage[healer.actor] != 0 || n.damage[player.actor] <= 0 || len(g.ground.items) != 0 {
		t.Fatal("hunt")
	}
	items := int32(0)
	for _, s := range all {
		var xp, sp, coins, materials int64
		must(db.QueryRowContext(ctx, `SELECT c.xp,c.sp,sum(i.quantity) FILTER(WHERE i.item_id=57),coalesce(sum(i.quantity) FILTER(WHERE i.item_id=1870),0) FROM interlude_characters c JOIN interlude_items i ON i.character_id=c.object_id WHERE c.object_id=$1 GROUP BY c.object_id`, s.actor.id).Scan(&xp, &sp, &coins, &materials))
		t.Log(s.user, xp, sp, coins, materials-int64(before[s]))
		if xp != 325 || sp != 33 || coins != 10 || xp != s.selected.Xp || sp != int64(s.selected.Sp) || coins != int64(s.count(57)) || materials != int64(s.count(1870)) {
			t.Fatal("rewards")
		}
		items += s.count(1870) - before[s]
		if s != player {
			memory := w.squad[s].memory.Snapshot(int64(s.actor.id), int64(player.actor.id), now, nil)
			if memory.Counts["hunted_together"] != 1 {
				t.Fatal("missing shared memory", s.user)
			}
		}
	}
	if items != 1 {
		t.Fatal("lost or duplicated item", items)
	}
	// After reuse, treat an injured tank too.
	now = now.Add(time.Minute)
	player.health = 100
	player.publishPeer()
	tick()
	// Even a critically wounded player cannot absorb the heal from out of range.
	oldX := player.selected.PosX
	player.selected.PosX += 1000
	player.health = 25
	player.publishPeer()
	tank.regen = time.Time{}
	tank.health = 45
	mpBefore := healer.mp
	for range 10 {
		tick()
	}
	t.Log("tank hp, healer mp", tank.health, healer.mp)
	if tank.health != 63 || healer.mp != mpBefore-20 || player.health != 25 {
		t.Fatal("tank not healed")
	}
	player.selected.PosX = oldX
	// At 70 percent no heal. Below that, leaving during the cast must cancel it.
	now = now.Add(time.Minute)
	tank.health = 100
	player.health = 100
	player.publishPeer()
	tick()
	player.health = 70
	player.publishPeer()
	tick()
	if len(healer.pending) != 0 {
		t.Fatal("unnecessary healing")
	}
	player.health = 30
	player.publishPeer()
	tick()
	if len(healer.pending) == 0 || healer.target != player.actor.id {
		t.Fatal("no emergency cast")
	}
	leftMP := healer.mp
	must(player.process(ctx, packet{0x2b}))
	for range 10 {
		tick()
	}
	if healer.mp != leftMP || player.health != 30 || player.actor.roster() != nil || len(tank.actor.roster().members) != 3 {
		t.Fatal("stale heal after departure", player.health, healer.mp)
	}
	must(w.close(ctx))
	if player.actor.roster() != nil || len(g.active) != 0 {
		t.Fatal("incomplete departure")
	}
	if pool {
		checkConcurrentGroups(t, g)
	}
}
