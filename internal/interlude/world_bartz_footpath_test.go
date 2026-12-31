package interlude

import (
	"math"
	"testing"
	"time"
)

func testBartzFootpathStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_FOOTPATH", "1")
	testBartzRouteStorage(t, g)
}

// Both menu entries have an accessible landing. The ridge is closer in
// ordinary 3D but the vertical weight puts it outside the free 1500 range.
func verifyFootpathChoice(t *testing.T, w *worldTrio, b *raidParty, now time.Time) destination {
	t.Helper()
	at := b.boss.location()
	ridge := destination{Name: "Ridge", X: at.x + 1499, Y: at.y, Z: at.z + 40, Fee: 1000, Item: 57}
	valley := destination{Name: "Valley", X: at.x - 1500, Y: at.y, Z: at.z, Fee: 1000, Item: 57}
	w.g.gates[30001] = []destination{ridge, valley}
	geo, err := parseRegion(flatMap(int16(at.z)))
	if err != nil {
		t.Fatal(err)
	}
	for dx := int32(-128); dx <= 128; dx += 128 {
		for dy := int32(-128); dy <= 128; dy += 128 {
			kind, buf, n := geo.block(point{ridge.X + dx, ridge.Y + dy, ridge.Z})
			if kind != 0 || n != 1 {
				t.Fatal("missing ridge block")
			}
			le.PutUint16(buf, uint16(ridge.Z))
		}
	}
	w.g.geo = geo
	w.beginHunts()
	seat, ok := w.massSeat(w.parties[0], now)
	if !ok {
		t.Fatal("unready trio for route selection")
	}
	start := map[*play]point{}
	for _, s := range seat.party.members {
		start[s] = position(s.selected)
	}
	t.Setenv("L2SOLO_BARTZ_FOOTPATH", "")
	first := w.raidRoute(seat, []*npc{b.boss}, now)
	t.Setenv("L2SOLO_BARTZ_FOOTPATH", "1")
	next := w.raidRoute(seat, []*npc{b.boss}, now)
	if first == nil || first.index != 0 || next == nil || next.index != 1 || first.walk >= next.walk || next.penalty != 0 {
		t.Fatal("expected ridge then valley", first, next)
	}
	for s, from := range start {
		if s.count(57) != 100000 || position(s.selected) != from || seat.party.raid.routeBoss != nil {
			t.Fatal("route selection spent funds or moved a member")
		}
	}
	t.Log("equal fares, CT0 menu switched from ridge to valley before payment")
	return valley
}

func TestBartzFootpathChoice(t *testing.T) {
	w, b, n, seat := routeHunters(t)
	now := time.Now()
	valley := verifyFootpathChoice(t, w, b, now)
	routes := w.g.gates[n.data.ID]
	check := func(index int) {
		t.Helper()
		offer := w.raidRoute(seat, []*npc{b.boss}, now)
		if offer == nil || offer.index != index {
			t.Fatal("unexpected gate", offer, index)
		}
	}
	routes[0].Fee = 999
	check(0)
	routes[0].Fee = 1000
	routes[1].Min = 42
	check(0)
	routes[1] = valley
	routes[0] = valley
	check(0)
	routes[1].X += 100
	check(1)
	other := &npc{id: n.id - 1, data: n.data, point: n.point}
	for _, s := range seat.party.members {
		s.visible[other.id] = other
	}
	if offer := w.raidRoute(seat, []*npc{b.boss}, now); offer == nil || offer.gate != other {
		t.Fatal("unstable NPC order")
	}
	seat.raid.medic.bag()[0].Quantity = 15000
	if w.raidRoute(seat, []*npc{b.boss}, now) != nil {
		t.Fatal("ignored medic reserve")
	}
}

func TestBartzFootpathRange(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_FOOTPATH", "1")
	w, b, n, seat := routeHunters(t)
	from := position(seat.raid.tank.selected)
	for _, tc := range []struct {
		direct, walk int32
		ok           bool
	}{
		{4499, 1500, false}, {4500, 849, false}, {4500, 850, true}, {4500, 2000, true}, {4500, 2001, false},
	} {
		dx := from.x - tc.direct - b.boss.x
		b.boss.x += dx
		b.guards[0].x += dx
		d := &w.g.gates[n.data.ID][0]
		d.X = b.boss.x + tc.walk
		d.Y, d.Z = b.boss.y, b.boss.z
		got := w.raidRoute(seat, []*npc{b.boss}, time.Now())
		if (got != nil) != tc.ok {
			t.Fatal(tc, got)
		}
	}
}

func TestBartzFootpathScore(t *testing.T) {
	for _, tc := range []struct {
		p            point
		direct, want float64
	}{
		{point{x: 1500}, 4500, 0},
		{point{y: 1600}, 4500, 280},
		{point{x: 1500, z: -100}, 4500, 2.8 * (math.Sqrt(1500*1500+6*100*100) - 1500)},
		{point{x: 3000}, 2599, 0},
		{point{x: 3000}, 2600, 3080},
	} {
		if got := footpathScore(tc.p, point{}, tc.direct); math.Abs(got-tc.want) > 1e-8 {
			t.Fatal(tc, got)
		}
	}
	a, b := point{z: math.MinInt32}, point{z: math.MaxInt32}
	if raidDistance(a, b) != 4294967295 || footpathScore(a, b, 6000) != 12600 {
		t.Fatal("coordinate overflow")
	}
}
