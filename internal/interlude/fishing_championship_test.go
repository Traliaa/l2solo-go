package interlude

import (
	"testing"
	"time"
)

func TestFishingChampionship(t *testing.T) {
	maxDraw := func(n int) int { return n - 1 }
	if fishLength(6520, maxDraw) != 90 || fishLength(8484, maxDraw) != 93 || fishLength(8486, maxDraw) != 93 || fishLength(8487, maxDraw) != 90 {
		t.Fatal("lure bonus")
	}
	var c fishingContest
	monday := time.Date(2026, 6, 1, 12, 30, 0, 0, time.UTC)
	c.advance(monday)
	end := time.Date(2026, 6, 2, 19, 0, 0, 0, time.UTC)
	if !c.End.Equal(end) {
		t.Fatal(c.End)
	}
	for i, name := range []string{"A", "B", "C", "D", "E"} {
		if !c.record(name, 60+float64(i)) {
			t.Fatal(name)
		}
	}
	if c.record("F", 60) || c.record("c", 61) || !c.record("F", 62) || !c.record("d", 90) {
		t.Fatal("top five cutoff")
	}
	c.advance(end.Add(-time.Millisecond))
	if len(c.Winners) != 0 || len(c.Current) != 5 {
		t.Fatal("early finish")
	}
	c.advance(end)
	if len(c.Current) != 0 || len(c.Winners) != 5 || !c.End.Equal(end.AddDate(0, 0, 7)) {
		t.Fatal("rollover")
	}
	for i, name := range []string{"D", "E", "C", "F", "B"} {
		if c.Winners[i].Name != name {
			t.Fatal(c.Winners)
		}
	}
	c.advance(c.End)
	if len(c.Winners) != 0 {
		t.Fatal("stale prizes")
	}
}

func TestFishingAutoShotExcluded(t *testing.T) {
	for id := int32(6535); id <= 6540; id++ {
		s := &play{}
		if err := s.toggleShot(packet{0xd0}.short(5).ints(id, 1)); err != nil || s.fishCharged || s.shots != (shots{}) {
			t.Fatal(id, err)
		}
	}
}

func TestFishingDisabledChampionship(t *testing.T) {
	f := &fishingData{pages: map[string]string{"no_fish_event001": "disabled"}}
	s := &play{game: &Game{}, stream: &stream{Conn: &packetSink{}}}
	s.game.fishing = &fishExchange{angling: f}
	if err := s.fishingBoard(&npc{id: 1}, false, time.Now()); err != nil || s.page != "disabled" {
		t.Fatal("disabled page", err)
	}
	if err := s.fishingBoard(nil, false, time.Now()); err != nil {
		t.Fatal(err)
	}
}
