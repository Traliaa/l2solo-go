package interlude

import (
	"testing"
	"time"
)

func TestHuntStairs(t *testing.T) {
	// Two stacked floors. A one-way stair leaves the lower east exit,
	// turns south, then returns west at the top.
	b := []byte{2}
	for i := range 64 {
		x, y := i/8, i%8
		switch {
		case x >= 1 && x <= 3 && y == 2:
			b = cell(append(b, 2), -3872, 2)
			b = cell(b, -4000, 1)
		case x == 4 && y == 2:
			b = cell(append(b, 1), -3968, 4)
		case x == 4 && y == 3:
			b = cell(append(b, 1), -3936, 2)
		case x == 3 && y == 3:
			b = cell(append(b, 1), -3904, 8)
		default:
			b = cell(append(b, 1), -4000, 0)
		}
	}
	r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 24, regionY + 40, -4000}
	to := point{from.x, from.y, -3872}
	if r.huntSight(from, to) || r.canMoveToTarget(from, to, geoPolicy{}) {
		t.Fatal("floor bypass")
	}
	path := r.huntPath(from, to)
	if len(path) < 3 || path[len(path)-1] != to {
		t.Fatal("stairs", path)
	}
	var w huntWalk
	if step, ok := w.waypoint(r, from, to, time.Now()); !ok || step != path[0] {
		t.Fatal("walk", step)
	}
	if _, ok := w.waypoint(r, from, to, time.Now()); ok {
		t.Fatal("retry before movement")
	}
	if len(w.remaining) != len(path)-1 {
		t.Fatal("missing route suffix")
	}
	if next, ok := w.waypoint(r, path[0], to, time.Now()); !ok || next != path[1] || len(w.remaining) != len(path)-2 {
		t.Fatal("failed to resume saved stair route")
	}
	if next, ok := w.waypoint(r, path[1], path[1], time.Now()); ok || next != (point{}) || len(w.remaining) > 0 {
		t.Fatal("stale route after destination change")
	}
	s, n := responseFighter(t, r, to)
	s.selected.PosZ = from.z
	now := time.Now()
	if err = s.engageMob(n, now); err != nil || s.closingOn != n || len(s.pending) != 0 {
		t.Fatal("stair approach", err)
	}
	for range 20 {
		now = now.Add(time.Second)
		s.advance(now)
		if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
			s.nextSegment(now)
		}
		if s.closingOn == nil {
			break
		}
		if err = s.followTick(now); err != nil {
			t.Fatal(err)
		}
	}
	if s.auto != n || len(s.pending) != 1 || !r.huntSight(position(s.selected), to) {
		t.Fatal("no attack after climb", position(s.selected), s.move)
	}
}

func TestHuntDepleted(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	now := time.Now()
	p := huntingParty{home: n.point, members: []*play{s}, fieldLevel: 1}
	if p.depleted(now) {
		t.Fatal("living spawn")
	}
	n.hp = 0
	n.revive = now.Add(4 * time.Second)
	if p.depleted(now) {
		t.Fatal("short respawn")
	}
	n.revive = now.Add(time.Minute)
	if !p.depleted(now) {
		t.Fatal("missed empty field")
	}
	delete(s.visible, n.id)
	if p.depleted(now) {
		t.Fatal("visibility gap")
	}
}

func TestHuntTravelIntercept(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX + 32, spawnY, spawnZ})
	s.selected.PosX = spawnX
	now := time.Now()
	s.move = motion{start: now, path: r.segment(position(s.selected), point{spawnX + 500, spawnY, spawnZ})}
	p := huntingParty{members: []*play{s}, home: n.point}
	if err = p.pulse(now); err != nil || s.auto != n || len(s.move.path) != 0 || len(s.pending) != 1 {
		t.Fatal("walked past focus", err)
	}
}

func TestHuntMovingIntercept(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX + 500, spawnY, spawnZ})
	s.selected.PosX = spawnX
	now := time.Now()
	if err = s.engageMob(n, now); err != nil || s.closingOn != n {
		t.Fatal("approach", err)
	}
	moved := point{spawnX + 500, spawnY + 300, spawnZ}
	n.moved.Store(&moved)
	if err = s.followTick(now.Add(600 * time.Millisecond)); err != nil || s.destination != moved {
		t.Fatal("reroute", err, s.destination)
	}
	near := point{spawnX + 32, spawnY, spawnZ}
	n.moved.Store(&near)
	if err = s.followTick(now.Add(800 * time.Millisecond)); err != nil || s.closingOn != nil || len(s.move.path) != 0 || s.auto != n || len(s.pending) != 1 {
		t.Fatal("missed intercept", err)
	}
}
