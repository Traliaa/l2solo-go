package interlude

import (
	"testing"
	"time"
)

func TestHuntClaims(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	other := &npc{id: 72, data: n.data, point: point{spawnX + 32, spawnY, spawnZ}, hp: 100, maxHP: 100}
	s.visible[other.id] = other
	first := &huntingParty{members: []*play{s}, home: n.point}
	later := &huntingParty{focus: n}
	w := worldTrio{parties: []*huntingParty{first, later}}
	w.beginHunts()
	if err = w.hunt(first, time.Now()); err != nil || first.focus != other || w.claims[other] != first || w.claims[n] != later {
		t.Fatal("did not share field", err)
	}
	w.parties = w.parties[:1]
	w.beginHunts()
	if w.claims[n] != nil || len(w.claims) != 1 {
		t.Fatal("removed team kept reservation")
	}
	first.trip = &courseTrip{}
	first.campMob = n
	w.beginHunts()
	if w.claims[n] != first || w.claims[other] != nil {
		t.Fatal("camp transition")
	}
}
