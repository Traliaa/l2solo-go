package interlude

import (
	"testing"
	"time"
)

func TestHuntPullReadiness(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	at := point{spawnX, spawnY, spawnZ}
	lead, n := responseFighter(t, r, at)
	mate, _ := responseFighter(t, r, at)
	mate.visible[n.id] = n
	p := huntingParty{members: []*play{lead, mate}, home: at}
	now := time.Now()
	mate.ready = now.Add(600 * time.Millisecond)
	if !p.waitForPull(n, 1, now) || p.waitForPull(n, 1, mate.ready) {
		t.Fatal("cooldown")
	}
	mate.selected.PosX += 300
	now = mate.ready
	if !p.waitForPull(n, 1, now) || p.waitForPull(n, 2, now) || p.waitForPull(n, 3, now) {
		t.Fatal("rescue delayed")
	}
	if !p.waitForPull(n, 1, now) || p.waitForPull(n, 1, now.Add(1200*time.Millisecond)) {
		t.Fatal("unbounded wait")
	}
	mate.selected.PosX = spawnX + 500
	mate.move.path = []point{at}
	if !p.waitForPull(n, 1, now) || !p.waitForPull(n, 1, now.Add(3*time.Second)) || p.waitForPull(n, 1, now.Add(9*time.Second)) {
		t.Fatal("travel wait not bounded")
	}
	mate.move.path = nil
	mate.selected.PosX = spawnX
	delete(mate.visible, n.id)
	if !p.waitForPull(n, 1, now) || p.waitForPull(nil, 0, now) || !p.formation.pullSince.IsZero() {
		t.Fatal("lost visibility")
	}
}

func TestHuntMarch(t *testing.T) {
	a := &play{selected: &character{PosX: 400}}
	b := &play{selected: &character{PosX: 150}}
	p := huntingParty{members: []*play{a, b}, home: point{x: 1000}}
	now := time.Now()
	hold := p.march(now)
	if hold <= 600 || hold >= 850 {
		t.Fatal("wrong member held", hold)
	}
	if p.march(now.Add(3*time.Second)) != 0 {
		t.Fatal("stuck waiting")
	}
	b.selected.PosX = 360
	if p.march(now.Add(6*time.Second)) != 0 {
		t.Fatal("did not resume")
	}
	b.selected.PosX = 100
	p.focus = &npc{}
	if p.march(now.Add(7*time.Second)) != 0 {
		t.Fatal("held in a fight")
	}
}
