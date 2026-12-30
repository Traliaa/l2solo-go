package interlude

import (
	"testing"
	"time"
)

func TestQATopazLostTarget(t *testing.T) {
	r, err := parseRegion(flatMap(-4000))
	if err != nil {
		t.Fatal(err)
	}
	s, local := responseFighter(t, r, point{regionX + 136, regionY + 56, -4000})
	s.selected.PosX, s.selected.ClassID = regionX+24, 18
	s.qaPilot, s.journal[406] = true, 1
	local.data.ID = 20042
	lost := &npc{id: 73, data: &npcData{ID: 20045, Type: "Monster"}, point: point{regionX + 24 + 17376, regionY + 56, -4000}, hp: 100, maxHP: 100}
	other := &npc{id: 74, data: &npcData{ID: 20782, Type: "Monster"}, point: point{regionX + 56, regionY + 56, -4000}, hp: 100, maxHP: 100}
	s.visible[other.id] = other
	m := courseMap{byID: map[int32][]*npc{20042: {local}, 20045: {lost}, 20782: {other}}}
	step := racialObjective(406, 1, s.count)
	now := time.Now()
	trip := &courseTrip{actor: s, step: step, target: lost, until: now.Add(time.Minute)}
	check := func(want *npc) {
		t.Helper()
		if got := m.qaKnightTarget(trip, now); got != want {
			t.Fatalf("got NPC %d, want %d", got.data.ID, want.data.ID)
		}
	}
	check(local)
	delete(s.visible, local.id)
	check(lost)
	s.visible[local.id] = local
	local.hp = 0
	check(lost)
	local.hp = 100
	s.qaPilot = false
	check(lost)
	s.qaPilot = true
	s.journal[406] = 2
	check(lost)
	if trip.qaScans != 3 || trip.qaSwitches != 1 || trip.until != now.Add(time.Minute) {
		t.Fatal("unexpected attempts or deadline", trip)
	}

	state := fighterState{stage: 1, items: pathItems{2: 19}}
	hit := pathEvent{npc: local.data.ID, cmd: pathKill, roll: 7}
	if next, _ := state.elven(406, hit, 18, 19); next != state {
		t.Fatal("credited a failed roll")
	}
	hit.roll = 6
	next, _ := state.elven(406, hit, 18, 19)
	if next.stage != 2 || next.items[2] != 20 {
		t.Fatal("missing last topaz", next)
	}
	if repeat, _ := next.elven(406, hit, 18, 19); repeat != next {
		t.Fatal("duplicate topaz")
	}
}
