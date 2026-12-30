package interlude

import (
	"os"
	"strconv"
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
	groups := 10
	if os.Getenv("TEST_HUNT_THIRTY") == "1" {
		groups = 30
	}
	population := groups * 3
	_, err := g.db.ExecContext(ctx, `UPDATE bot_profile SET settings=jsonb_build_object('BotPopulation.enabled','true','BotPopulation.maxPlayingPopulation',$1::text) WHERE server_id=1`, strconv.Itoa(population))
	must(err)
	for i := 9; i <= population; i += 18 {
		_, err = g.db.ExecContext(ctx, "SELECT ensure_world_one_starters($1,$2)", i, min(population, i+17))
		must(err)
	}
	_, err = g.db.ExecContext(ctx, `
 UPDATE interlude_characters SET xp=0,sp=0,pos_x=-71354,pos_y=258267,pos_z=-3104 WHERE object_id IN (SELECT actor FROM world_one_population_ready);
 INSERT INTO interlude_bags(character_id) SELECT actor FROM world_one_starters WHERE slot>8;`)
	must(err)
	for id, c := range g.classes {
		// Career fixtures include non-combat training templates with zero attack.
		c.pAtk, c.pDef, c.pSpeed, c.reach = 50, 50, 450, 60
		c.points = []point{home}
		g.classes[id] = c
	}
	if os.Getenv("TEST_HUNT_ECONOMY") == "1" {
		testGroupEconomy(t, g, home, spawn)
		return
	}
	ridge := os.Getenv("TEST_HUNT_RIDGE") == "1"
	if ridge {
		g.geo = huntRidge(t, home)
	}
	travel := ridge || os.Getenv("TEST_HUNT_TRAVEL") == "1"
	fields := 1
	if travel {
		fields = 2
	}
	perField := groups * 4
	for i := range perField * fields {
		at := home
		at.x += int32(i%8-4) * 64
		at.y += int32(i%40/8-2) * 64
		at.y += int32(i%perField/40) * 16
		if i >= perField {
			at.x += 1500
			if ridge {
				at.z += 128
			}
		}
		n := spawn(20101, at)
		n.data.Level = 1
		n.data.Reward.XP = 12
		n.data.Stats.HP.Value = 80
		n.hp, n.maxHP = 80, 80
		n.respawn = 4 * time.Second
		if travel && i < perField {
			n.respawn = 3 * time.Minute
		}
	}
	c, err := g.db.Conn(ctx)
	must(err)
	defer func() { must(c.Close()) }()
	w := worldTrio{g: g, conn: c}
	defer func() { must(w.close()) }()
	// Admission may be deferred by the normal two-second database deadline.
	for attempt := 0; attempt < 12 && len(w.members) < population; attempt++ {
		must(w.refresh(ctx))
	}
	if len(w.members) != population || len(w.parties) != groups {
		t.Fatal("population", len(w.members), len(w.parties))
	}
	if ridge {
		for _, p := range w.parties {
			p.members[2].walking = true
		}
	}
	var switches, waitTicks int
	var maxLocalWait time.Duration
	var maxWait time.Duration
	var spread float64
	var peakAt time.Duration
	var split int
	climbed := make(map[*play]bool)
	var stats huntWindow
	xp := make([]int64, groups)
	crossed := make([]bool, groups)
	last := make([]time.Time, groups)
	t.Log("hunt population", population, "groups", groups)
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
		if len(w.parties) != groups {
			t.Fatal("parties", len(w.parties))
		}
		w.beginHunts()
		seen := map[*npc]bool{}
		for i, p := range w.parties {
			if len(p.members) != 3 {
				t.Fatal("team size", i)
			}
			// Count only new assignments to an idle, in-range fighter with clear sight.
			var modes [3]bool
			var free [3]bool
			for j, s := range p.members {
				modes[j] = s.walking
				free[j] = s.partyReady(now) && !s.controlled(now, false) && s.auto == nil && s.closingOn == nil && len(s.move.path) == 0 && len(s.move.remaining) == 0 && !now.Before(s.bowReady)
			}
			must(w.hunt(p, now))
			if !p.formation.pullSince.IsZero() {
				waitTicks++
				maxWait = max(maxWait, now.Sub(p.formation.pullSince))
				if distance3(position(p.members[0].selected), p.home) <= 240 && !p.scattered() {
					maxLocalWait = max(maxLocalWait, now.Sub(p.formation.pullSince))
				}
			}
			for j, s := range p.members {
				if modes[j] != s.walking {
					switches++
				}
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
				if ridge {
					at := position(s.selected)
					if at.x > home.x+1050 && at.z == home.z+128 {
						climbed[s] = true
					}
					d := distance3(at, position(p.members[0].selected))
					if d > spread {
						spread = d
						peakAt = now.Sub(start)
					}
					if d > 300 {
						split++
					}
					if floor, ok := g.geo.nearest(at); !ok || floor.mask == 0 || absDelta(floor.z, at.z) > maxStep {
						t.Fatal("invalid position", s.user, at)
					}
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
			t.Logf("group hunts elapsed=%v ticks=%d xp=%v max_gap=%v starts=%d same=%d lost=%d dead=%d live=%d idle=%v contested=%d quick=%d/%d", now.Sub(start), ticks, xp, gap, stats.started, stats.immediate, stats.lost, stats.lostDead, stats.lostLive, stats.longest, contested, quick, ready)
			sample = sample.Add(30 * time.Second)
		}
		if now.Sub(start) >= 2*time.Minute {
			break
		}
	}
	if ridge {
		t.Log("ridge mode switches", switches, "pull wait ticks", waitTicks, "max observed wait", maxWait, "near field", maxLocalWait)
		if switches == 0 {
			t.Error("no pace adaptation")
		}
		t.Logf("ridge climbed=%d spread=%.1f split_ticks=%d peak_at=%v", len(climbed), spread, split, peakAt)
		// Count every separated follower on every tick, not just snapshots.
		if split > groups*20 {
			t.Error("excessive separation", split)
		}
		if len(climbed) != population {
			t.Error("incomplete climb")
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
	if ridge && groups == 10 {
		testHuntRejoin(t, &w)
	}
}

// Exercise a real departure and readmission after the timed sample.
func testHuntRejoin(t *testing.T, w *worldTrio) {
	ctx := t.Context()
	set := func(size string) {
		t.Helper()
		_, err := w.g.db.ExecContext(ctx, "UPDATE bot_profile SET revision=revision+1,settings=jsonb_set(settings,'{BotPopulation.maxPlayingPopulation}',to_jsonb($1::text)) WHERE server_id=1", size)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.refresh(ctx); err != nil {
			t.Fatal(err)
		}
	}
	gone := w.members[29]
	id := gone.selected.ObjectID
	var team *huntingParty
	for _, p := range w.parties {
		for _, s := range p.members {
			if s == gone {
				team = p
			}
		}
	}
	if team == nil {
		t.Fatal("missing party")
	}
	set("29")
	if len(w.members) != 29 || len(team.members) != 2 || len(w.parties) != 10 || !team.formation.pullSince.IsZero() || !team.regroupUntil.IsZero() {
		t.Fatal("stale roster after departure")
	}
	for _, s := range team.members {
		if r := s.actor.roster(); r == nil || len(r.members) != 2 {
			t.Fatal("wrong reduced roster")
		}
	}
	now := time.Now()
	for range 5 {
		now = now.Add(200 * time.Millisecond)
		w.beginHunts()
		if err := w.hunt(team, now); err != nil {
			t.Fatal(err)
		}
	}
	set("30")
	if len(w.members) != 30 || len(team.members) != 3 || len(w.parties) != 10 || w.members[29] == gone || w.members[29].selected.ObjectID != id {
		t.Fatal("failed to restore member")
	}
	for _, s := range team.members {
		if r := s.actor.roster(); r == nil || len(r.members) != 3 || r != w.members[29].actor.roster() {
			t.Fatal("wrong restored roster")
		}
	}
	t.Log("ridge roster 3 -> 2 -> 3, same character")
}
