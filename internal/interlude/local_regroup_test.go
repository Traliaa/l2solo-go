//go:build localdev && botworldtest

package interlude

import (
	"runtime"
	"slices"
	"testing"
	"time"

	pop "l2solo/internal/bots/population"
)

func TestLocalParallelExits(t *testing.T) {
	old := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(old)
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	g := new(Game)
	g.geo = geo
	w := localWorld{game: g, parties: make([]botParty, 32)}
	requests := make([]relief, len(w.parties))
	for i := range w.parties {
		s := sightSession(w.game, int32(i+1))
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX+int32(i), spawnY, spawnZ
		id := int64(i + 1)
		p := &w.parties[i]
		p.roster = pop.Party{{Hunter: pop.Hunter{ID: id}}}
		p.members = map[int64]*play{id: s}
		at := position(s.selected)
		at.x -= 10
		requests[i] = relief{party: p, ally: s, enemy: &npc{point: at, data: &npcData{Type: "Monster"}}}
	}
	w.prepareExits(requests)
	for _, r := range requests {
		plan := w.exits[r.party]
		want, ok := r.party.safeExit(r.ally, r.enemy, nil)
		if !ok || plan == nil || plan.dest != want || !slices.Equal(plan.paths[0], geo.segment(position(r.ally.selected), want)) {
			t.Fatal("parallel route differs from serial")
		}
	}
	w.exits = nil
	geo.lookup = func([2]int32) *region { panic("must not call dynamic loader from workers") }
	w.prepareExits(requests)
	if w.exits != nil {
		t.Fatal("unsafe parallel plan")
	}
}

func TestLocalRegroupChoice(t *testing.T) {
	g := new(Game)
	var err error
	g.geo, err = parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	a, b := sightSession(g, 1), sightSession(g, 2)
	now := time.Now()
	w := localWorld{game: g, parties: make([]botParty, 2), claims: map[*npc]*botParty{}}
	p, other := &w.parties[0], &w.parties[1]
	p.roster = pop.Party{{Hunter: pop.Hunter{ID: 1}}, {Hunter: pop.Hunter{ID: 2}}}
	p.members = map[int64]*play{1: a, 2: b}
	p.danger = point{spawnX - 500, spawnY, spawnZ}
	p.recoverUntil = now.Add(time.Second)
	var targets []huntTarget
	for i, offset := range []point{{x: -100}, {y: -120}, {x: 200}, {x: 400}, {y: 600}, {y: 500}} {
		at := point{spawnX + offset.x, spawnY + offset.y, spawnZ}
		n := &npc{id: int32(i + 10), point: at, data: &npcData{Type: "Monster"}}
		targets = append(targets, huntTarget{n: n, at: at})
	}
	for _, s := range p.members {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		s.visible = make(map[int32]*npc)
		for _, st := range targets {
			s.visible[st.n.id] = st.n
		}
	}
	// Old pack, reserved target, aggressive guard, exposed route,
	// available camp and one monster only visible to the leader.
	w.claims[targets[1].n] = other
	guard := targets[2].n
	guard.data.AI.Aggressive = true
	guard.data.AI.AggroRange = 80
	targets[2].enemy = &participant{id: 10}
	delete(b.visible, targets[5].n.id)
	w.sight.targets = huntCells{a.cell: targets}
	want := targets[4].n
	if got := w.nextCamp(p, a); got != want {
		t.Fatalf("wrong camp %p", got)
	}
	p.camp = want
	w.sight.states = map[*npc]huntTarget{want: targets[4]}
	w.reserveCamps(now)
	if w.claims[want] != p || w.nextCamp(p, a) != nil {
		t.Fatal("reservation ignored")
	}
	w.claims[want] = other
	w.reserveCamps(now)
	if p.camp != nil || w.claims[want] != other {
		t.Fatal("stole combat target")
	}
	delete(w.claims, want)
	p.camp = want
	w.reserveCamps(p.recoverUntil)
	if p.camp != nil || w.claims[want] != nil {
		t.Fatal("stale reservation")
	}
}
