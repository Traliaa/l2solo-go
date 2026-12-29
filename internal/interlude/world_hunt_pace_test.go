package interlude

import (
	"testing"
	"time"
)

func TestHuntRoleSlots(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	start := point{spawnX, spawnY, spawnZ}
	dest := point{spawnX, spawnY + 500, spawnZ}
	p := huntingParty{origin: start}
	for _, class := range []int32{15, 4, 11} {
		s, _ := responseFighter(t, r, start)
		s.selected.ClassID = class
		p.members = append(p.members, s)
	}
	for i, want := range []point{{dest.x, dest.y - 64, dest.z}, {dest.x, dest.y + 48, dest.z}, {dest.x - 48, dest.y, dest.z}} {
		if got := p.fieldSlot(i, dest); got != want {
			t.Fatal(i, got, want)
		}
	}
	edge := point{regionX + 8, start.y, spawnZ}
	if p.fieldSlot(1, edge) != edge {
		t.Fatal("left map")
	}
}

func TestHuntPace(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	at := point{spawnX, spawnY, spawnZ}
	a, n := responseFighter(t, r, at)
	b, _ := responseFighter(t, r, at)
	p := huntingParty{members: []*play{a, b}, home: point{spawnX + 800, spawnY, spawnZ}}
	a.selected.PosX += 115
	b.walking = true
	now := time.Now()
	if err = p.matchPace(now); err != nil || !a.walking || !a.paceWalk || b.walking {
		t.Fatal("pace", err)
	}
	b.selected.PosX += 65
	if err = p.matchPace(now.Add(time.Second)); err != nil || !a.walking {
		t.Fatal("unstable speed", err)
	}
	p.focus = n
	if err = p.matchPace(now.Add(2 * time.Second)); err != nil || a.walking || a.paceWalk {
		t.Fatal("kept walking into fight", err)
	}
}

func TestHuntRosterReset(t *testing.T) {
	now := time.Now()
	a := &play{selected: &character{}}
	b := &play{selected: &character{}}
	p := &huntingParty{members: []*play{a, b}, focus: &npc{}, regroupUntil: now.Add(time.Minute), waitingParty: true}
	p.formation.pullSince = now
	w := worldTrio{}
	w.formTeams(point{}, []*play{a}, []*huntingParty{p})
	if len(w.parties) != 1 || len(p.members) != 1 || p.members[0] != a || p.formation != (huntFormation{}) || p.waitingParty || !p.regroupUntil.IsZero() || p.focus == nil {
		t.Fatal("member removal")
	}
}

func TestHuntWallSegment(t *testing.T) {
	home := point{-71354, 258267, -3104}
	r := huntRidge(t, home)
	goal := home
	goal.x += 550
	if r.huntSegmentOK(r.segment(home, goal)) {
		t.Fatal("walk through wall")
	}
	s, _ := responseFighter(t, r, home)
	s.move.remaining = []point{goal}
	now := time.Now()
	for range 30 {
		if s.nextSegment(now) == nil {
			break
		}
		if !r.huntSegmentOK(s.move.path) {
			t.Fatal("blocked route")
		}
		now = now.Add(10 * time.Second)
		s.advance(now)
	}
	if distance3(position(s.selected), goal) > 16 {
		t.Fatal("detour", position(s.selected))
	}
}
