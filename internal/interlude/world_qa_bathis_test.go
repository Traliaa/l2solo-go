package interlude

import (
	"testing"
	"time"

	q402 "l2solo/internal/interlude/quest402"
)

func TestQABathisDirectTarget(t *testing.T) {
	// A ridge separates the nearer spawn from the pilot. The path south
	// to the second spawn stays on the pilot's floor.
	b := []byte{1}
	for i := range 64 {
		z := int16(-4000)
		if i/8 == 3 {
			z += 256
		}
		b = cell(b, z, 15)
	}
	r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	s, near := responseFighter(t, r, point{regionX + 88, regionY + 56, -4000})
	s.selected.PosX = regionX + 24
	s.qaPilot, s.journal[402] = true, 1
	near.data.ID = 20775
	far := &npc{id: 72, data: near.data, point: point{regionX + 24, regionY + 168, -4000}, hp: 100, maxHP: 100}
	s.visible[far.id] = far
	var state q402.State
	state, _ = state.Choose(q402.Vasper, 8, 0, 19)
	state, _ = state.Choose(30332, 2, 0, 19)
	state = state.Kill(20775, 9)
	_, _, mobs := state.Objective()
	step := courseStep{mobs: mobs}
	m := courseMap{byID: map[int32][]*npc{20775: {near, far}}}
	now := time.Now()
	check := func(want *npc) {
		t.Helper()
		if got := m.find(s, step, now); got != want {
			t.Fatalf("expected object %d, got %p", want.id, got)
		}
	}
	check(far)
	m.byID[20775] = []*npc{far, near}
	check(far)
	s.knight = &route402{}
	s.knight.saved.State = state
	lost := &npc{id: 73, data: near.data, point: point{regionX + 24 + 9797, regionY + 56, -4000}, hp: 100, maxHP: 100}
	m.byID[20775] = append(m.byID[20775], lost)
	trip := &courseTrip{actor: s, step: step, target: lost}
	if m.qaKnightTarget(trip, now) != far {
		t.Fatal("expected a stable local replacement for the unseen raider")
	}
	trip.target = near
	if m.qaKnightTarget(trip, now) != far {
		t.Fatal("visible raider behind ridge blocked local replacement")
	}
	trip.target = far
	if m.qaKnightTarget(trip, now) != far || trip.qaScans != 2 || trip.qaSwitches != 2 {
		t.Fatal("rescanned a direct target")
	}
	trip.target = lost
	if state.Count(1169) != 1 || state.Kill(far.data.ID, 9).Count(1169) != 2 {
		t.Fatal("Bathis trophy count")
	}
	delete(s.visible, far.id)
	check(near)
	if m.qaKnightTarget(trip, now) != lost {
		t.Fatal("changed route without a direct alternative")
	}
	s.visible[far.id] = far
	far.hp = 0
	check(near)
	far.hp = 100
	for range 9 {
		s.knight.saved.State = s.knight.saved.State.Kill(20775, 9)
	}
	if m.qaKnightTarget(trip, now) != lost {
		t.Fatal("reacquired after quota")
	}
	s.qaPilot = false
	check(near)
}
