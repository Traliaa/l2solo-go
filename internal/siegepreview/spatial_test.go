package siegepreview

import (
	"encoding/json"
	p "l2solo/internal/bots/population"
	"math"
	"slices"
	"testing"
	"time"
)

// Each front has two hostile clans of ten. Spread fronts across negative
// and positive coordinates and across cell boundaries.
func battleCrowd(n int) World {
	w := skirmish()
	w.Squads = map[int64]*Squad{}
	for i := range n / 10 {
		clan := int64(i + 100)
		leader := clan * 100
		s := &Squad{Clan: p.SiegeClan{ID: clan, Leader: leader, Level: 4, Autonomous: true}, Units: map[int64]*Fighter{}}
		order := p.SiegeOrder{Castle: 1, Start: 1, End: w.Battle.End, Leader: leader, Clan: clan}
		for j := range 10 {
			id := leader + int64(j)
			s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Bot: true, Level: 78})
			if j%9 == 0 {
				order.Parties = append(order.Parties, nil)
			}
			order.Parties[j/9] = append(order.Parties[j/9], id)
			u := soldier(float64((i/2%25-12)*3072 + (i%2)*180 - 90))
			u.Actor.Position.Y = float64((i/50-10)*3072 + j*21)
			u.HP, u.MaxHP = 100000, 100000
			s.Units[id] = u
		}
		w.Squads[clan] = s
		w.Battle.Orders[clan] = order
		w.Battle.Registrations[clan] = "attacker"
	}
	return w
}

func TestSpatialParity(t *testing.T) {
	var baseline []CombatEvent
	for _, indexed := range []bool{false, true} {
		w := battleCrowd(1000)
		e, err := w.encounter(1001, ground{})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if indexed {
			e.indexCombat()
		}
		e.attacks()
		t.Logf("indexed=%t attacks=%d elapsed=%s stats=%+v", indexed, len(e.events), time.Since(start), e.ai)
		if len(e.events) < 1000 {
			t.Fatal("missing attacks")
		}
		if indexed && !slices.Equal(e.events, baseline) {
			t.Fatal("combat order changed")
		}
		baseline = e.events
	}
}

func TestSpatialMassBattle(t *testing.T) {
	for _, n := range []int{5000, 10000} {
		w := battleCrowd(n)
		var times []time.Duration
		events := 0
		for i := range 7 {
			start := time.Now()
			r := turn(t, &w, int64(1001+i*1000))
			times = append(times, time.Since(start))
			if len(r.Combat) < n || r.AI.Scans != n || r.AI.Candidates > n*40 || r.AI.Deferred != 0 {
				t.Fatal(n, i, len(r.Combat), r.AI)
			}
			events += len(r.Combat)
		}
		slices.Sort(times)
		t.Logf("bots=%d fronts=%d events=%d median=%s max=%s", n, n/20, events, times[3], times[6])
	}
}

func TestSpatialDense(t *testing.T) {
	w := battleCrowd(1000)
	for _, s := range w.Squads {
		for _, u := range s.Units {
			u.Actor.Position.X = math.Mod(u.Actor.Position.X, 256)
			u.Actor.Position.Y = math.Mod(u.Actor.Position.Y, 256)
			u.Reach = 900
		}
	}
	start := time.Now()
	r := turn(t, &w, 1001)
	t.Logf("dense actors=1000 elapsed=%s events=%d stats=%+v", time.Since(start), len(r.Combat), r.AI)
	if len(r.Combat) != 1000 || r.AI.Scans != 1000 || r.AI.Deferred != 0 {
		t.Fatal(r.AI)
	}
}

func TestSpatialIdleTicks(t *testing.T) {
	w := battleCrowd(3000)
	for _, s := range w.Squads {
		for id, u := range s.Units {
			u.Actor.Position = Point{X: float64(id%1000) * 3000, Y: float64(id/1000) * 3000}
		}
	}
	for tick := range 7 {
		e, err := w.encounter(int64(1000+tick*1000), ground{})
		if err != nil {
			t.Fatal(err)
		}
		e.indexCombat()
		for _, c := range e.all {
			if e.target(c) != nil {
				t.Fatal("unexpected target")
			}
		}
		expected := 1000
		if tick == 0 {
			expected = 3000
		}
		if e.ai.Scans != expected || e.ai.Deferred != 3000-expected {
			t.Fatal(tick, e.ai)
		}
	}
}

func TestSpatialMoveAndWake(t *testing.T) {
	w := battleCrowd(300)
	e, err := w.encounter(1000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	e.indexCombat()
	a, b := e.all[0], e.all[10]
	e.place(a, Point{X: -1025})
	if e.target(a) != nil || a.NextScan <= e.at {
		t.Fatal("expected idle")
	}
	e.place(b, Point{X: -1023})
	if e.target(a) != nil || e.ai.Deferred != 1 {
		t.Fatal("idle phase")
	}
	raw, err := json.Marshal(a.Fighter)
	var restored Fighter
	if err != nil || json.Unmarshal(raw, &restored) != nil || restored.NextScan != a.NextScan {
		t.Fatal("lost deadline")
	}
	a.Aggressor, a.HitAt = b.id, e.at
	if e.target(a) != b || a.NextScan != 0 {
		t.Fatal("missed threat")
	}
	e.place(b, Point{X: -1023, Z: 1000})
	if e.target(a) != nil {
		t.Fatal("wrong floor")
	}
	e.place(b, Point{X: 6000})
	if slices.Contains(e.nearby(a.Actor.Position, 950), b) {
		t.Fatal("stale cell")
	}
	var groups [3]int
	for _, c := range e.all {
		e.emptyScan(c)
		if c.NextScan > 0 {
			groups[c.NextScan/1000%3]++
		}
	}
	for _, n := range groups {
		if n < 90 {
			t.Fatal(groups)
		}
	}
}
