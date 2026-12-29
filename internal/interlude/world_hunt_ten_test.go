package interlude

import (
	"os"
	"testing"
	"time"
)

// Called only after TestWorldOneTrio verified an empty loopback database.
func testTenHunts(t *testing.T, g *Game, home point, spawn func(int32, point) *npc) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := g.db.ExecContext(ctx, `UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"30"}' WHERE server_id=1;
 SELECT ensure_world_one_starters(9,24);
 SELECT ensure_world_one_starters(25,30);
 UPDATE interlude_characters SET xp=0,sp=0,pos_x=-71354,pos_y=258267,pos_z=-3104 WHERE object_id IN (SELECT actor FROM world_one_population_ready);
 INSERT INTO interlude_bags(character_id) SELECT actor FROM world_one_starters WHERE slot>8;`)
	must(err)
	for id, c := range g.classes {
		// Career fixtures include non-combat training templates with zero attack.
		c.pAtk, c.pDef, c.pSpeed, c.reach = 50, 50, 450, 60
		c.points = []point{home}
		g.classes[id] = c
	}
	travel := os.Getenv("TEST_HUNT_TRAVEL") == "1"
	fields := 1
	if travel {
		fields = 2
	}
	for i := range 40 * fields {
		at := home
		at.x += int32(i%8-4) * 64
		at.y += int32(i%40/8-2) * 64
		if i >= 40 {
			at.x += 1500
		}
		n := spawn(20101, at)
		n.data.Level = 1
		n.data.Reward.XP = 12
		n.data.Stats.HP.Value = 80
		n.hp, n.maxHP = 80, 80
		n.respawn = 4 * time.Second
		if travel && i < 40 {
			n.respawn = 3 * time.Minute
		}
	}
	c, err := g.db.Conn(ctx)
	must(err)
	defer func() { must(c.Close()) }()
	w := worldTrio{g: g, conn: c}
	defer func() { must(w.close()) }()
	must(w.refresh(ctx))
	must(w.refresh(ctx))
	if len(w.members) != 30 || len(w.parties) != 10 {
		t.Fatal("population", len(w.members), len(w.parties))
	}
	var stats huntWindow
	var xp [10]int64
	var crossed [10]bool
	var last [10]time.Time
	start := time.Now()
	for i := range last {
		last[i] = start
	}
	next := start.Add(2 * time.Second)
	sample := start.Add(30 * time.Second)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var gap time.Duration
	ticks, contested := 0, 0
	ready, quick := 0, 0
	for range ticker.C {
		now := time.Now()
		ticks++
		if !now.Before(next) {
			must(w.refresh(ctx))
			next = now.Add(2 * time.Second)
		}
		must(w.olympiad(ctx, now))
		must(w.market(now))
		if len(w.parties) != 10 {
			t.Fatal("parties", len(w.parties))
		}
		w.beginHunts()
		seen := map[*npc]bool{}
		for i, p := range w.parties {
			if len(p.members) != 3 {
				t.Fatal("team size", i)
			}
			// Count only new assignments to an idle, in-range fighter with clear sight.
			var free [3]bool
			for j, s := range p.members {
				free[j] = s.partyReady(now) && !s.controlled(now, false) && s.auto == nil && s.closingOn == nil && len(s.move.path) == 0 && len(s.move.remaining) == 0 && !now.Before(s.bowReady)
			}
			must(w.hunt(p, now))
			for j, s := range p.members {
				n := p.focus
				if !free[j] || n == nil || s.huntWatch.target == n || s.visible[n.id] != n {
					continue
				}
				at := position(s.selected)
				if distance3(at, n.location()) > float64(s.base().reach) || !g.geo.canSeeTarget(at, n.location()) {
					continue
				}
				ready++
				if s.auto == n || len(s.pending) > 0 && s.pending[0].target == n {
					quick++
				}
			}
			stats.observe(p, now)
			if p.focus != nil {
				if seen[p.focus] {
					contested++
				}
				seen[p.focus] = true
			}
			var total int64

			for _, s := range p.members {
				if r := s.actor.roster(); r == nil || len(r.members) != 3 || r != p.members[0].actor.roster() {
					t.Fatal("roster", i, s.user)
				}
				total += s.selected.Xp
			}
			gap = max(gap, now.Sub(last[i]))
			if total > xp[i] {
				if distance3(home, p.home) > 900 && distance3(home, position(p.members[0].selected)) > 900 {
					crossed[i] = true
				}
				last[i] = now
				xp[i] = total
			}
		}
		if !now.Before(sample) || now.Sub(start) >= 2*time.Minute {
			t.Logf("ten hunts elapsed=%v ticks=%d xp=%v max_gap=%v starts=%d same=%d lost=%d dead=%d live=%d idle=%v contested=%d quick=%d/%d", now.Sub(start), ticks, xp, gap, stats.started, stats.immediate, stats.lost, stats.lostDead, stats.lostLive, stats.longest, contested, quick, ready)
			sample = sample.Add(30 * time.Second)
		}
		if now.Sub(start) >= 2*time.Minute {
			break
		}
	}
	if travel {
		t.Log("gained XP on second field", crossed)
		for i, ok := range crossed {
			if !ok {
				t.Errorf("group %d did not resume", i)
			}
		}
	}
	if stats.lostLive != 0 || stats.lost != stats.lostDead+stats.lostLive || ready == 0 || quick*100 < 95*ready || contested != 0 || gap > 30*time.Second || stats.longest > 2*time.Second || stats.started == 0 || ticks < 540 {
		t.Fatal("unstable hunt")
	}
}
