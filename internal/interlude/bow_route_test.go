package interlude

import (
	"testing"
	"time"
)

// Drive the monster through the ordinary chase tick before the archer clicks.
func runningTarget(t *testing.T, s *play, now time.Time) *npc {
	t.Helper()
	from := position(s.selected)
	n := &npc{id: 71, point: point{from.x, from.y + 910, from.z}, data: &npcData{Type: "Monster", Level: 11}, hp: 100, maxHP: 100}
	n.data.Stats.Defence.Physical = 76
	n.data.Stats.Run.Speed = 100
	n.hate = map[*participant]int64{s.actor: 1}
	s.target = n.id
	s.visible = map[int32]*npc{n.id: n}
	if err := s.respond(n, now.Add(-100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := s.respond(n, now); err != nil {
		t.Fatal(err)
	}
	if n.location().y >= n.y || n.location().y <= from.y+800 {
		t.Fatal("monster did not run", n.location(), from)
	}
	return n
}

func TestBowMovingRoute(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	from := point{regionX + 8, regionY + 8, 0}
	s := testFighter(gamePack{geo: geo, classes: fixtureRoster(), mods: &statMods{}}, 0, &npc{point: from})
	defer s.leave()
	s.health = 100
	equipTestWeapon(s, itemDef{bow: true, stats: map[string]int32{"pAtkRange": 500}})
	stats, _, weapon := s.attributes()
	n := runningTarget(t, s, now)
	if err := s.attackOrFollow(now, n, stats, weapon, nil); err != nil {
		t.Fatal(err)
	}
	end := func() point {
		t.Helper()
		if len(s.move.path) == 0 {
			t.Fatal("missing route")
		}
		return s.move.path[len(s.move.path)-1]
	}
	initial := end()
	if initial != (point{from.x, from.y + 505, 0}) {
		t.Fatalf("expected 395 remaining, got %v", distance2(initial, n.location()))
	}
	turn := point{from.x + 900, from.y, 0}
	n.moved.Store(&turn)
	if err := s.followTick(now.Add(500 * time.Millisecond)); err != nil || end() != initial {
		t.Fatal("early route replacement", err)
	}
	if err := s.followTick(now.Add(time.Second)); err != nil || end() != (point{from.x + 505, from.y, 0}) {
		t.Fatal("turn", err, end())
	}
	delete(s.visible, n.id)
	if err := s.followTick(now.Add(1500 * time.Millisecond)); err != nil || len(s.move.path) > 0 || s.closingOn != nil || len(s.pending) > 0 {
		t.Fatal("lost target", err)
	}
}

func TestBowRouteStoppedAndLost(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	from := point{regionX + 8, regionY + 8, 0}
	s := testFighter(gamePack{geo: geo, classes: fixtureRoster(), mods: &statMods{}}, 0, &npc{point: from})
	defer s.leave()
	s.health = 100
	equipTestWeapon(s, itemDef{bow: true, stats: map[string]int32{"pAtkRange": 500}})
	stats, _, weapon := s.attributes()
	n := runningTarget(t, s, now)
	if err := s.attackOrFollow(now, n, stats, weapon, nil); err != nil {
		t.Fatal(err)
	}
	far := point{from.x + 3000, from.y, 0}
	n.moved.Store(&far)
	if err := s.followTick(now.Add(500 * time.Millisecond)); err != nil || s.closingOn != nil || len(s.move.path) != 0 {
		t.Fatal("lost target retained during throttle", err)
	}
	n = runningTarget(t, s, now)
	s.actor.here.Store(nil)
	if err := s.respond(n, now); err != nil {
		t.Fatal(err)
	}
	if n.isRunning() || n.location() == n.point {
		t.Fatal("expected stationary monster away from spawn")
	}
	if err := s.attackOrFollow(now, n, stats, weapon, nil); err != nil || len(s.move.path) == 0 || distance2(s.move.path[len(s.move.path)-1], n.location()) != 499 {
		t.Fatal("stationary offset", err)
	}
}

// Exercise a turn, loss of visibility, a fresh pursuit and arrival with
// real equipment. TestBowGearPostgres verifies persistence after reconnect.
func checkRunningBowRoute(t *testing.T, s *play, now time.Time) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.selected.PosZ = 0 // Match the flat region used in this fixture.
	mp := s.mp
	arrows := func() int32 {
		t.Helper()
		v := s.bag().arrowFor("")
		if v == nil {
			t.Fatal("missing arrows")
		}
		return v.Quantity
	}
	before := arrows()
	checkUnspent := func() {
		t.Helper()
		stack := s.bag().arrowFor("")
		if s.mp != mp || stack == nil || stack.Quantity != before || len(s.pending) != 0 || !s.bowReady.IsZero() {
			t.Fatal("spent resources during approach")
		}
	}
	stats, _, weapon := s.attributes()
	n := runningTarget(t, s, now)
	must(s.attackOrFollow(now, n, stats, weapon, nil))
	end := func() point {
		t.Helper()
		if len(s.move.path) == 0 {
			t.Fatal("missing approach")
		}
		return s.move.path[len(s.move.path)-1]
	}
	if distance2(end(), n.location()) != 395 {
		t.Fatal("incorrect initial offset")
	}
	first := end()
	tick := now.Add(500 * time.Millisecond)
	s.advance(tick)
	from := position(s.selected)
	turn := point{from.x + 900, from.y, from.z}
	n.moved.Store(&turn)
	must(s.followTick(tick))
	if end() != first {
		t.Fatal("premature replan")
	}
	checkUnspent()
	tick = now.Add(time.Second)
	s.advance(tick)
	must(s.followTick(tick))
	if end() == first || s.destination != turn {
		t.Fatal("missed turn")
	}
	checkUnspent()
	delete(s.visible, n.id)
	must(s.followTick(tick.Add(100 * time.Millisecond)))
	if s.closingOn != nil || len(s.move.path) > 0 {
		t.Fatal("continued toward lost target")
	}
	checkUnspent()
	now = tick.Add(time.Second)
	n = runningTarget(t, s, now)
	must(s.attackOrFollow(now, n, stats, weapon, nil))
	stop := end()
	checkUnspent()
	tick = now.Add(10 * time.Second)
	s.advance(tick)
	must(s.followTick(tick))
	if position(s.selected) != stop || distance2(stop, n.location()) != 395 || len(s.move.path) != 0 || len(s.pending) != 1 || s.mp != mp-1 || arrows() != before-1 {
		t.Fatal("incorrect arrival or shot")
	}
}
