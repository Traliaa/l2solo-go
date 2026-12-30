package interlude

import (
	"testing"
	"time"
)

func TestBartzGrowthChangesField(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_FIELDS", mode)
			checkGrowthFieldChange(t)
		})
	}
}

func checkGrowthFieldChange(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_GROWTH", "1")
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	old := point{spawnX, spawnY, spawnZ}
	s, near := responseFighter(t, geo, old)
	s.game.server.ID = 1
	next := &npc{id: 72, data: near.data, point: point{spawnX + 1400, spawnY, spawnZ}, hp: 100, maxHP: 100}
	p := huntingParty{members: []*play{s}, home: old, origin: old,
		campus: &courseMap{grounds: map[int32][]*npc{1: {near, next}}}}
	now := time.Now()
	p.chooseField(now)
	if !p.fieldFound || p.home != old {
		t.Fatal("expected to start at nearby camp", p.home)
	}
	p.bartzWatchGrowth(now, false)
	for range 11 {
		now = now.Add(6 * time.Second)
		if p.bartzWatchGrowth(now, false).stalled {
			p.bartzRetryField(now)
		}
	}
	p.chooseField(now)
	if !p.bartzFailedField(old, now) || p.home != next.point || position(s.selected) != old {
		t.Fatal("stalled hunter should select another destination without teleporting", p.home, p.failedFields)
	}
}

func TestBartzStalledSectors(t *testing.T) {
	now := time.Now()
	s := &play{selected: &character{PosX: -1, PosY: -1024}}
	p := huntingParty{members: []*play{s}, nextField: now.Add(time.Minute)}
	p.bartzStalledField(now)
	first := point{-1024, -1, 0}
	adjacent := point{0, -1, 0}
	if !p.nextField.IsZero() || !p.bartzFailedField(first, now) || p.bartzFailedField(adjacent, now) {
		t.Fatal("negative coordinates crossed the sector boundary")
	}
	s.selected.PosX = 0
	p.bartzStalledField(now.Add(time.Minute))
	end := now.Add(180 * time.Second)
	if !p.bartzFailedField(first, end.Add(-1)) || p.bartzFailedField(first, end) || !p.bartzFailedField(adjacent, end) {
		t.Fatal("independent sector expiry")
	}
	p.bartzStalledField(end)
	if len(p.failedFields) != 1 || (&huntingParty{}).bartzFailedField(adjacent, end) {
		t.Fatal("sector penalty leaked across parties or survived expiry")
	}
}
