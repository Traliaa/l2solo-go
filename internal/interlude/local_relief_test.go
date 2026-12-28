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
	bots := 24
	if os.Getenv("TEST_BOT_RELIEF") == "5000" {
		bots = 5000
	}
	groups := bots / 3
	pairs := groups / 2
	db := botWorldDB(t, "TEST_BOT_RELIEF_DB")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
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
			tpl.skills = []skillDefinition{{ID: 1011, DisplayLevel: 7, Bonus: 100, Cost: 20, Hit: 300, Delay: 30000, RawRange: "600"}}
		}
		g.classes[id] = tpl
	}
	g.npcs = cells{}
	camps := make([][4]*npc, pairs)
	for i := range pairs {
		for j, d := range []point{{x: 12}, {x: -6, y: 10}, {x: -6, y: -10}, {x: -300}} {
			pos := point{-96700 + 600*int32(i%49) + d.x, 230900 + 1750*int32(i/49) + d.y, spawnZ}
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
	for i := range pairs {
		h := w.owned[6*i+2]
		n := &npc{data: &npcData{Type: "Monster"}, hp: 1}
		n.hate = map[*participant]int64{h.actor: 1}
		n.victim, n.amount, n.hit, n.ready = h.actor, 80, now, now.Add(time.Hour)
		must(h.respond(n, now))
	}
	healed, blocked, safe := make([]bool, pairs), make([]bool, pairs), make([]bool, pairs)
	var times []time.Duration
	var peak uint64
	slow := 0
	var m runtime.MemStats
	for tick := range 100 {
		now = now.Add(100 * time.Millisecond)
		start := time.Now()
		must(w.pulse(now))
		elapsed := time.Since(start)
		times = append(times, elapsed)
		if elapsed > 100*time.Millisecond {
			slow++
		}
		if tick%10 == 0 {
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapAlloc)
		}
		for i, c := range camps {
			p := &w.parties[2*i]
			h, helper, medic := w.owned[6*i+2], w.owned[6*i+4], w.owned[6*i+5]
			if tick == 0 {
				if len(w.sight.threats[h.actor]) != 3 || p.escape == nil || w.aid[&w.parties[2*i+1]].ally != h || medic.target != h.actor.id || len(medic.pending) != 1 {
					t.Fatal("missing relief", i, len(w.aid), len(w.sight.threats[h.actor]), p.escape, medic.target)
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
				if distance3(position(s.selected), c[3].point) <= 150 {
					t.Fatal("entered danger", tick, i)
				}
				if distance3(position(s.selected), c[0].point) < 950 || len(w.sight.threats[s.actor]) != 0 {
					clearOfDanger = false
				}
			}
			if clearOfDanger {
				safe[i] = true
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
	t.Logf("relief bots=%d groups=%d pairs=%d monsters=%d saves=%d heals=%d intercepts=%d pulses=%d p50=%.3f p95=%.3f p99=%.3f max=%.3f over100=%d sampled=%d closed=%d", bots, groups, pairs, len(g.mobiles), saves, casts, intercepts, len(times), ms(49), ms(94), ms(98), ms(99), slow, peak, m.HeapAlloc)
}
