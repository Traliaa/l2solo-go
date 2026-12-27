package siegepreview

import (
	"encoding/json"
	"testing"
)

type marchFloor struct {
	ground
	calls int
	wall  bool
}

func (f *marchFloor) QuestRoute(a, b Point, _ float64) []Point {
	f.calls++
	var route []Point
	for a.X+80 < b.X {
		a.X += 80
		route = append(route, a)
	}
	return append(route, b)
}
func (f *marchFloor) Straight(a, b Point) bool { return !f.wall || a.Y == b.Y }

func TestMarchQueue(t *testing.T) {
	w, tr := highScene(12211)
	tr.RegionIndex = highIndex(t)
	floor := &marchFloor{}
	for tick := 1; tick <= 3; tick++ {
		e, err := w.encounter(int64(tick*1000), tr)
		if err != nil {
			t.Fatal(err)
		}
		e.geo = floor
		e.prepareMarch()
		for key := int64(7); key <= 15; key++ {
			c := e.byID[key]
			to := highEpics[12211].gate
			to.X += float64(key * 500)
			if !e.questWalk(c, to, 80, "walk") {
				t.Fatal(key, tick)
			}
			if key > int64(6+tick*walkSearchLimit) && (c.Bag.Route.WaitSince != 1000 || c.Bag.Route.Retry != 0) {
				t.Fatal("lost queue position", key)
			}
		}
		if e.march.stats.Searches > walkSearchLimit || floor.calls != min(9, tick*walkSearchLimit) {
			t.Fatal(tick, floor.calls, e.march.stats)
		}
		if tick == 1 {
			data, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			w = World{}
			if err = json.Unmarshal(data, &w); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, u := range w.Squads[7].Units {
		if u.Actor.Position.X <= highEpics[12211].gate.X {
			t.Fatal("starvation")
		}
	}
}

func TestMarchCorridor(t *testing.T) {
	floor := &marchFloor{}
	e := encounter{geo: floor, at: 1000}
	goal := Point{X: 2400}
	for i, a := range []Point{{}, {Y: 20}, {Y: 20, Z: 200}, {Y: 42}, {X: 900}} {
		if i == 3 {
			floor.wall = true
		}
		p := &QuestPath{}
		if !e.planMarch(floor, questLeg{a, goal, 100}, p) {
			t.Fatal(i)
		}
		if i == 1 && (p.Steps[0].Y != 0 || p.Steps[0].X > partyRadius) {
			t.Fatal("unsafe join")
		}
	}
	if floor.calls != 4 || e.march.stats.Shared != 1 {
		t.Fatal(e.march.stats)
	}
}

func TestMarchFormation(t *testing.T) {
	w, tr := highScene(12211)
	tr.RegionIndex = highIndex(t)
	e, err := w.encounter(1001, tr)
	if err != nil {
		t.Fatal(err)
	}
	a, b := e.byID[7], e.byID[8]
	goal := Point{X: 2000}
	a.Actor.Position = Point{X: 600}
	b.Actor.Position = Point{}
	a.Bag.Route = &QuestPath{Goal: goal, Steps: []Point{{X: 700}, goal}}
	b.Bag.Route = &QuestPath{Goal: goal, Steps: []Point{{X: 100}, {X: 700}, goal}}
	if e.marchSpeed(a, a.Bag.Route, 250) != 0 || e.marchSpeed(b, b.Bag.Route, 100) != 100 {
		t.Fatal("lost rear member")
	}
	b.Actor.Position.X = 260
	if e.marchSpeed(a, a.Bag.Route, 250) != 100 {
		t.Fatal("pace")
	}
	b.Actor.Position.Z = 120
	if e.marchSpeed(a, a.Bag.Route, 250) != 250 {
		t.Fatal("other floor blocked the party")
	}
}

func TestMarchThreatIndex(t *testing.T) {
	w, tr := raidScene()
	e := calendarStep(t, &w, tr, 20000)
	a := e.byID[7]
	boss := e.byID[-bossSlot(10001)]
	for n, o := range e.all {
		if o.id >= 0 {
			continue
		}
		switch n % 3 {
		case 0:
			a.Aggressor = o.id
			a.HitAt = e.at
		case 1:
			o.LastVictim = a.id
			o.LastStrike = e.at
		case 2:
			o.Focus = a.id
			o.FocusUntil = e.at
		}
	}
	boss.Focus = a.id
	boss.FocusUntil = e.at
	index := e.threats()
	for _, c := range e.all {
		if c.id > 0 && e.pressure(c, index[c.id]) != e.pressure(c, e.all) {
			t.Fatal("changed threat order", c.id)
		}
	}
	boss.Focus = 0
	if e.pressure(a, index[a.id]) != e.pressure(a, e.all) {
		t.Fatal("stale focus")
	}
}

// Sixty independent destinations must finish in FIFO order even when all
// 3,000 actors retry on every tick. No private data pack is required.
func TestMarchBurst(t *testing.T) {
	const destinations = 60
	const actors = 3000
	var all []*combatant
	plan := &RaidPlan{Stage: "approach"}
	for i := range actors {
		c := &combatant{Fighter: soldier(float64(i % 50)), id: int64(i + 1), raid: plan}
		c.Bag = &RaidBag{}
		all = append(all, c)
	}
	floor := &marchFloor{}
	for tick := 1; tick <= destinations/walkSearchLimit; tick++ {
		e := encounter{all: all, used: map[int64]bool{}, geo: floor, at: int64(tick * 1000), elapsed: 1000}
		e.prepareMarch()
		for i, c := range all {
			goal := Point{X: 10000 + float64(i%destinations)}
			if !e.questWalk(c, goal, 40, "walk") {
				t.Fatal("failed", tick, i)
			}
			if (i%destinations < tick*walkSearchLimit) != (c.Bag.Route.WaitSince == 0) {
				t.Fatal("out of order", tick, i)
			}
		}
		if e.march.stats.Searches != walkSearchLimit || e.march.stats.Moving != tick*walkSearchLimit*(actors/destinations) {
			t.Fatal(tick, e.march.stats)
		}
	}
	if floor.calls != destinations {
		t.Fatal(floor.calls)
	}
}
