//go:build localdev && botworldtest

package interlude

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	pop "l2solo/internal/bots/population"
)

func TestLocalSharedSegment(t *testing.T) {
	g := new(Game)
	var err error
	g.geo, err = parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	writes := new(pulseWrites)
	start := point{spawnX, spawnY, spawnZ}
	end := point{spawnX + 500, spawnY - 44, spawnZ}
	move := func(id int32, dest point, batch *pulseWrites) *play {
		s := sightSession(g, id)
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = start.x, start.y, start.z
		s.writes = batch
		s.move.remaining = []point{dest}
		if s.nextSegment(now) == nil || !slices.Equal(s.move.path, g.geo.segment(start, dest)) {
			t.Fatal("incorrect segment", id)
		}
		return s
	}
	a, b := move(1, end, writes), move(2, end, writes)
	if &a.move.path[0] != &b.move.path[0] {
		t.Fatal("duplicate local segment")
	}
	a.move.path = a.move.path[12:]
	c := move(3, end, nil)
	if &b.move.path[0] == &c.move.path[0] || !slices.Equal(b.move.path, c.move.path) {
		t.Fatal("shared progress or network alias")
	}
	end.y++
	move(4, end, writes)
	if !slices.Equal(b.move.path, c.move.path) {
		t.Fatal("replacing cache changed active route")
	}
}

func TestLocalEscapeFlank(t *testing.T) {
	g := new(Game)
	var err error
	g.geo, err = parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	a, b := sightSession(g, 1), sightSession(g, 2)
	a.selected.PosX, a.selected.PosY, a.selected.PosZ = spawnX, spawnY, spawnZ
	b.selected.PosX, b.selected.PosY, b.selected.PosZ = spawnX, spawnY+500, spawnZ
	p := botParty{members: map[int64]*play{1: a, 2: b}, roster: pop.Party{{Hunter: pop.Hunter{ID: 1}}, {Hunter: pop.Hunter{ID: 2}}}}
	threat := &npc{point: point{spawnX - 10, spawnY, spawnZ}, data: &npcData{Type: "Monster"}}
	dest, ok := p.safeExit(a, threat, nil)
	if !ok || dest.x != spawnX+1100 {
		t.Fatal(dest)
	}
	p.escape = &dest
	guard := &npc{data: &npcData{Type: "Monster"}}
	guard.data.AI.Aggressive = true
	guard.data.AI.AggroRange = 100
	nearby := []huntTarget{{n: guard, at: point{spawnX + 550, spawnY + 250, spawnZ}}}
	if p.routeRisk(position(a.selected), dest, nearby) != 0 || !p.routeBlocked(nearby) {
		t.Fatal("missed flank")
	}
	next, ok := p.safeExit(a, threat, nearby)
	p.escape = &next
	if !ok || next == dest || p.routeBlocked(nearby) {
		t.Fatal(next)
	}
}

func TestLocalAidRelease(t *testing.T) {
	g := new(Game)
	s := sightSession(g, 1)
	p := &botParty{members: map[int64]*play{1: s}}
	w := localWorld{aid: map[*botParty]relief{p: {}}, sight: localSight{threats: map[*participant][]*npc{s.actor: {{}}}}}
	w.assignRelief()
	if len(w.aid) != 0 {
		t.Fatal("rescue retained under attack")
	}
}

func TestBotRelief(t *testing.T) {
	runRelief(t, "TEST_BOT_RELIEF_DB", os.Getenv("TEST_BOT_RELIEF") == "5000", 1, false)
}

func TestBotReliefWaves(t *testing.T) {
	runRelief(t, "TEST_BOT_WAVES_DB", os.Getenv("TEST_BOT_WAVES") == "5000", 12, false)
}

func TestBotRoam(t *testing.T) {
	runRelief(t, "TEST_BOT_ROAM_DB", os.Getenv("TEST_BOT_ROAM") == "5000", 1, true)
}

func runRelief(t *testing.T, key string, large bool, waves int, roam bool) {
	bots := 24
	if large {
		bots = 5000
	}
	lag := roam && os.Getenv("TEST_BOT_ROAM_SLOW") == "1"
	groups := bots / 3
	pairs := groups / 2
	db := botWorldDB(t, key)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	center := func(i int) point {
		if waves > 1 {
			return point{-96700 + 1150*int32(i/2%26), 230900 + 1750*int32(i/52) + 260*int32(i%2), spawnZ}
		}
		return point{-96700 + 600*int32(i%49), 230900 + 1750*int32(i/49), spawnZ}
	}
	g := huntFixture(t, db, groups+bots%3, false)()
	// Place nearby parties, without registering a link or issuing any
	// orders. The two extra fighters start with the first two parties.
	_, err := db.ExecContext(ctx, `WITH roster AS (
        SELECT object_id, (substring(owner_name from '[0-9]+')::int-1)%$1::int AS team
        FROM interlude_characters)
        UPDATE interlude_characters c SET
        pos_x=-96700+600*((team/2)%49)+CASE WHEN team%2=1 THEN 36 WHEN owner_name LIKE '%healer' THEN 0 ELSE -36 END,
        pos_y=230900+1750*(team/98)
        FROM roster WHERE c.object_id=roster.object_id`, groups)
	must(err)
	for id, tpl := range g.classes {
		tpl.pDef, tpl.pAtk, tpl.pSpeed = 50, 50, 600
		tpl.gains = map[int]levelGain{1: {HPRegen: 12, MPRegen: 12}}
		if id == 10 {
			if lag {
				tpl.run = 80
			}
			tpl.skills = []skillDefinition{{ID: 1011, DisplayLevel: 7, Bonus: 100, Cost: 20, Hit: 300, Delay: 30000, RawRange: "600"}}
		}
		g.classes[id] = tpl
	}
	g.npcs = cells{}
	camps := make([][4]*npc, pairs)
	for i := range pairs {
		for j, d := range []point{{x: 12}, {x: -6, y: 10}, {x: -6, y: -10}, {x: -300}} {
			pos := center(i)
			pos.x += d.x
			pos.y += d.y
			n := &npc{id: 900000 + int32(4*i+j), point: pos, hp: 10000, maxHP: 10000, data: &npcData{Type: "Monster", Level: 1}}
			n.data.AI.Aggressive = true
			n.data.AI.AggroRange = 100
			if j == 3 {
				n.data.AI.AggroRange = 150
			}
			stats := &n.data.Stats
			stats.Defence.Physical = 50
			stats.Run.Speed, stats.Walk.Speed = 125, 130
			stats.Attack.Power, stats.Attack.Speed, stats.Attack.Reach = 1, 350, 40
			g.npcs[cellID(pos)] = append(g.npcs[cellID(pos)], n)
			g.mobiles = append(g.mobiles, n)
			camps[i][j] = n
		}
		if roam {
			at := center(i)
			at.x -= 36
			at.y -= 760
			n := &npc{id: 950000 + int32(i), point: at, hp: 10000, maxHP: 10000, data: &npcData{Type: "Monster", Level: 1}}
			n.data.Stats = camps[i][0].data.Stats
			g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
			g.mobiles = append(g.mobiles, n)
		}
	}
	w := localWorld{game: g, parties: make([]botParty, groups)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	for i := 0; i < bots%3; i++ {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", groups+1+i), "dps"))
	}
	if len(w.owned) != bots || len(g.active) != bots {
		t.Fatal("missing sessions")
	}
	now := time.Now()
	ticks := 100
	if roam {
		ticks = 400
	}
	prev := make([]point, bots)
	for i, s := range w.owned {
		prev[i] = position(s.selected)
	}
	reunited, resumed := make([]bool, pairs), make([]bool, pairs)
	waited, reserved := make([]bool, pairs), make([]bool, pairs)
	var first time.Duration
	if waves > 1 {
		ticks = 330
	}
	var times []time.Duration
	var peak uint64
	slow := 0
	var m runtime.MemStats
	totalSaves, totalCasts, totalBlocks := 0, 0, 0
	campID := make(map[*botParty]int, pairs)
	for i := range pairs {
		campID[&w.parties[2*i]] = i
	}
	previous := make([]*botParty, pairs)
	for wave := range waves {
		if waves > 1 {
			// Controlled arena rounds. Keep sessions, skill reuse and AI history.
			// Return parties to their marks and reset NPC encounters only.
			// HP, MP, reuse and the simulation clock carry over.
			for i := range w.parties {
				p := &w.parties[i]
				p.escape, p.focus, p.resting = nil, nil, false
				for _, b := range p.roster {
					s := p.members[b.ID]
					at := center(i / 2)
					if i%2 == 1 {
						at.x += 36
						if i/2%2 == 0 {
							at.y += 118
						} else {
							at.y -= 118
						}
					} else if b.Role != "healer" {
						at.x -= 36
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
					s.actor.here.Store(&presence{point: at})
					s.move, s.auto, s.closingOn, s.target, s.pending = motion{dirty: true}, nil, nil, 0, nil
				}
			}
			clear(w.sight.pursuing)
			for _, n := range g.mobiles {
				n.battle = battle{}
				n.moved.Store(nil)
				n.hp = n.maxHP
			}
		}
		for i := range pairs {
			h := w.owned[6*i+2]
			n := &npc{data: &npcData{Type: "Monster"}, hp: 1}
			n.hate = map[*participant]int64{h.actor: 1}
			n.victim, n.amount, n.hit, n.ready = h.actor, 80, now, now.Add(time.Hour)
			must(h.respond(n, now))
		}
		healed, blocked, safe := make([]bool, pairs), make([]bool, pairs), make([]bool, pairs)
		helpers := make([]relief, pairs)
		swaps := 0
		slowBefore := slow
		var longest time.Duration
		worst := 0
		for tick := range ticks {
			now = now.Add(100 * time.Millisecond)
			start := time.Now()
			must(w.pulse(now))
			elapsed := time.Since(start)
			if tick == 0 {
				first = elapsed
			}
			if roam {
				for i, s := range w.owned {
					at := position(s.selected)
					if distance3(at, prev[i]) > float64(s.speed())/10+3 {
						t.Fatal("position jump", i, tick, prev[i], at)
					}
					prev[i] = at
				}
			}
			if elapsed > longest {
				longest, worst = elapsed, tick
			}
			times = append(times, elapsed)
			if tick == 0 {
				for src, r := range w.aid {
					id, found := campID[r.party]
					if !found || id >= pairs || helpers[id].party != nil {
						t.Fatal("duplicate rescue", id)
					}
					helpers[id] = r
					if previous[id] != nil && previous[id] != src {
						swaps++
					}
					previous[id] = src
				}
			}
			if elapsed > 100*time.Millisecond {
				slow++
			}
			if tick%10 == 0 {
				runtime.ReadMemStats(&m)
				peak = max(peak, m.HeapAlloc)
			}
			for i, c := range camps {
				p := &w.parties[2*i]
				h, helper, medic := w.owned[6*i+2], helpers[i].tank, helpers[i].medic
				if tick == 0 {
					if len(w.sight.threats[h.actor]) != 3 || p.escape == nil || helpers[i].ally != h || medic == nil || medic.target != h.actor.id || len(medic.pending) != 1 {
						t.Fatal("missing relief", i, len(w.aid), len(w.sight.threats[h.actor]), p.escape, medic != nil)
					}
				}
				if tick == 3 && h.health > 90 && medic.mp == 80 {
					healed[i] = true
				}
				for _, n := range c[:3] {
					if n.damage[helper.actor] > 0 && botEnemy(n) == helper.actor {
						blocked[i] = true
					}
				}
				clearOfDanger := true
				for _, s := range p.members {
					if !safe[i] && distance3(position(s.selected), c[3].point) <= 150 {
						t.Fatal("entered danger", tick, i)
					}
					if distance3(position(s.selected), c[0].point) < 950 || len(w.sight.threats[s.actor]) != 0 {
						clearOfDanger = false
					}
				}
				if clearOfDanger {
					safe[i] = true
				}
				if roam {
					tank := w.owned[6*i+1]
					if p.escape != nil && len(tank.move.path) == 0 && distance3(position(h.selected), position(tank.selected)) > 150 {
						waited[i] = true
					}
					if p.camp != nil {
						if w.claims[p.camp] != p || p.camp.id < 950000 {
							t.Fatal("incorrect camp reservation", i, tick)
						}
						reserved[i] = true
					}
					if p.focus != nil && p.focus.id >= 950000 && !reunited[i] {
						t.Fatal("pull before regroup", i, tick)
					}
				}
				if roam && safe[i] {
					tank := w.owned[6*i+1]
					together := true
					for _, s := range p.members {
						if distance3(position(s.selected), position(tank.selected)) > 100 {
							together = false
						}
					}
					if together && p.escape == nil {
						reunited[i] = true
					}
					if n := p.focus; n != nil && n.id >= 950000 && n.damage[tank.actor] > 0 && n.damage[w.owned[6*i].actor] > 0 && together && reunited[i] {
						resumed[i] = true
					}
				}
			}
			for _, s := range w.owned {
				if s.health <= 0 || len(s.pending) > 1 {
					t.Fatal("death or duplicate action", s.user)
				}
			}
		}
		count := func(a []bool) int {
			n := 0
			for _, ok := range a {
				if ok {
					n++
				}
			}
			return n
		}
		saves, casts, intercepts := count(safe), count(healed), count(blocked)
		if saves != pairs || casts != pairs || intercepts < (pairs+1)/2 {
			t.Fatal("incomplete", saves, casts, intercepts)
		}
		if roam {
			t.Logf("reunited=%d resumed=%d waited=%d reserved=%d first=%v", count(reunited), count(resumed), count(waited), count(reserved), first)
			if count(reserved) != pairs || lag && count(waited) != pairs {
				t.Fatal("missing approach or wait")
			}
			if count(resumed) != pairs {
				for i, ok := range resumed {
					if !ok {
						p := &w.parties[2*i]
						id := int32(0)
						if p.focus != nil {
							id = p.focus.id
						}
						t.Fatalf("camp %d focus %d at %v start %v resting %t", i, id, position(w.owned[6*i].selected), center(i), p.resting)
					}
				}
			}
		}
		totalSaves += saves
		totalCasts += casts
		totalBlocks += intercepts
		if wave > 0 && swaps != pairs-pairs%2 {
			t.Fatalf("wave %d changed %d rescuers", wave+1, swaps)
		}
		t.Logf("wave=%d swaps=%d heals=%d saves=%d intercepts=%d worstTick=%d max=%v heap=%d first_us=%d over100=%d", wave+1, swaps, casts, saves, intercepts, worst, longest, m.HeapAlloc, times[wave*ticks].Microseconds(), slow-slowBefore)
	}
	users := w.owned
	must(w.close(ctx))
	for _, s := range users {
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		if len(rows) != 1 || position(&rows[0]) != position(s.selected) {
			t.Fatal("position", s.user)
		}
	}
	if len(g.active)+len(g.chat)+len(w.aid)+db.Stats().InUse != 0 {
		t.Fatal("retained resources")
	}
	runtime.GC()
	runtime.ReadMemStats(&m)
	slices.Sort(times)
	ms := func(i int) float64 { return float64(times[i]) / 1e6 }
	t.Logf("relief bots=%d groups=%d pairs=%d monsters=%d saves=%d heals=%d intercepts=%d pulses=%d p50=%.3f p95=%.3f p99=%.3f max=%.3f over100=%d sampled=%d closed=%d", bots, groups, pairs, len(g.mobiles), totalSaves, totalCasts, totalBlocks, len(times), ms(len(times)/2-1), ms(len(times)*95/100-1), ms(len(times)*99/100-1), ms(len(times)-1), slow, peak, m.HeapAlloc)
}
