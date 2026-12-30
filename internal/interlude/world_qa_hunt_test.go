package interlude

import (
	"testing"
	"time"
)

func TestQARescanLocalOnly(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, geo, point{spawnX + 80, spawnY, spawnZ})
	s.selected.PosX = spawnX
	from := position(s.selected)
	now := time.Now()
	a := qaActor{party: huntingParty{members: []*play{s}, home: point{spawnX + 3000, spawnY, spawnZ}}, current: qaProgress{level: 1}}
	a.watch.attempts = 1
	a.hunt.stall = qaStall{since: now.Add(-time.Minute), empty: now.Add(-time.Minute), last: now}
	check := func(want string) {
		t.Helper()
		got, err := a.reselectHunt(now)
		if err != nil || got != want || position(s.selected) != from || s.auto != nil || s.selected.Xp != 0 || a.watch.attempts != 1 {
			t.Fatal(got, err, s.selected)
		}
	}
	check("unconfirmed")
	s.qaPilot = true
	a.party.trip = &courseTrip{actor: s}
	check("protected")
	a.party.trip = nil
	n.data.Level = 10
	check("no_local_alternative")
	n.data.Level = 1
	check("local_rescan")
	if a.party.home != n.location() || a.party.focus != nil {
		t.Fatal("expected ordinary selection on next pulse")
	}
}
