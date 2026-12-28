package interlude

import (
	"testing"
	"time"
)

// A fresh click starts a pursuit even inside the extra 100 units. On
// reevaluation only the pursuing bow may stop in that band. No arrows
// are supplied here; the accepted shot is covered by TestBowGearPostgres.
func TestBowFollowWindow(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		bow      bool
		distance int32
		follow   bool
	}{
		{"inside", true, 499, false},
		{"tolerance", true, 599, false},
		{"strict edge", true, 600, true},
		{"retreat", true, 800, true},
		{"sword", false, 599, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			n := &npc{id: 71, data: &npcData{Type: "Monster"}, point: point{regionX + 8 + 550, regionY + 8, 0}, maxHP: 30, hp: 30}
			p := gamePack{geo: geo, classes: fixtureRoster()}
			s := testFighter(p, 0, n)
			defer s.leave()
			s.selected.PosX = regionX + 8
			s.health = 100
			s.target = n.id
			equipTestWeapon(s, itemDef{bow: tc.bow, stats: map[string]int32{"pAtkRange": 500}})
			stats, _, weapon := s.attributes()

			if err := s.attackOrFollow(now, n, stats, weapon, nil); err != nil || s.closingOn != n || len(s.move.path) == 0 {
				t.Fatal("initial approach", err)
			}
			moved := point{s.selected.PosX + tc.distance, s.selected.PosY, 0}
			n.moved.Store(&moved)
			if err := s.followTick(now.Add(499 * time.Millisecond)); err != nil || s.closingOn != n || s.destination != n.point {
				t.Fatal("early check", err)
			}
			if err := s.followTick(now.Add(500 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if (s.closingOn != nil) != tc.follow || (len(s.move.path) > 0) != tc.follow || len(s.pending) != 0 {
				t.Fatal("unexpected pursuit", s.closingOn != nil, len(s.move.path), tc.distance)
			}
			if tc.follow && distance2(s.move.path[len(s.move.path)-1], moved) > s.attackLimit(stats, n, nil) {
				t.Fatal("pursuit allowance changed path endpoint")
			}
		})
	}
}

// TestBowGearPostgres reloads the bag on a fresh connection after each case.
func checkBowPursuit(t *testing.T, s *play, now time.Time, distance int32, blocked, accept bool) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if blocked {
		b := []byte{1}
		for i := range 64 {
			var z int16
			if i/8 == 1 {
				z = 56
			}
			b = cell(b, z, 15)
		}
		geo, err := parseRegion(append(b, flatMap(0)[3:]...))
		must(err)
		s.game.geo = geo
	}
	from := position(s.selected)
	n := &npc{id: 71, point: point{from.x, from.y + 900, from.z}, data: &npcData{Type: "Monster", Level: 11}, hp: 100, maxHP: 100}
	n.data.Radius.Value = 11.8
	n.data.Stats.Defence.Physical = 76
	s.target = n.id
	s.visible = map[int32]*npc{n.id: n}
	mp := s.mp
	stats, _, weapon := s.attributes()
	must(s.attackOrFollow(now, n, stats, weapon, nil))
	if s.closingOn != n || len(s.move.path) == 0 {
		t.Fatal("failed to pursue")
	}
	tick := now.Add(500 * time.Millisecond)
	s.advance(tick.Add(-time.Millisecond))
	current := position(s.selected)
	if current == from {
		t.Fatal("archer did not advance")
	}
	// The monster briefly enters range before the scheduled follow check.
	near := point{current.x, current.y + 450, current.z}
	n.moved.Store(&near)
	must(s.followTick(tick.Add(-time.Millisecond)))
	if s.closingOn != n || len(s.pending) != 0 || s.mp != mp {
		t.Fatal("early shot")
	}
	s.advance(tick)
	current = position(s.selected)
	moved := point{current.x + distance, current.y, current.z}
	n.moved.Store(&moved)
	if s.game.geo.canSeeTarget(current, moved) == blocked {
		t.Fatal("invalid visibility fixture", current, moved)
	}
	must(s.followTick(tick))
	if accept {
		if len(s.pending) != 1 || s.mp != mp-1 || s.bowReady.IsZero() || len(s.move.path) != 0 || s.closingOn != nil {
			t.Fatal("expected one accepted shot", distance, s.mp, mp)
		}
	} else if len(s.pending) != 0 || s.mp != mp || !s.bowReady.IsZero() || s.auto != nil || !s.ready.IsZero() {
		t.Fatal("rejected shot spent resources", distance)
	}
}

// closingOn also represents a queued attack while the weapon is busy.
// That wait must never qualify as a pursuit.
func TestBowReuseIsNotPursuit(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	n := &npc{id: 71, data: &npcData{Type: "Monster"}, point: point{regionX + 8 + 450, regionY + 8, 0}, maxHP: 30, hp: 30}
	s := testFighter(gamePack{geo: geo, classes: fixtureRoster()}, 0, n)
	defer s.leave()
	s.selected.PosX = regionX + 8
	s.health = 100
	s.target = n.id
	s.ready = now.Add(time.Second)
	equipTestWeapon(s, itemDef{bow: true, stats: map[string]int32{"pAtkRange": 500}})
	stats, _, weapon := s.attributes()
	if err := s.attackOrFollow(now, n, stats, weapon, nil); err != nil || s.closingOn != n || len(s.move.path) != 0 {
		t.Fatal("expected queued shot", err)
	}
	moved := point{s.selected.PosX + 550, s.selected.PosY, 0}
	n.moved.Store(&moved)
	if err := s.followTick(s.ready); err != nil || s.closingOn != n || len(s.move.path) == 0 {
		t.Fatal("waiting granted extra range", err)
	}
}
