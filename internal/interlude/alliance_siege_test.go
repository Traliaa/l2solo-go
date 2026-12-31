package interlude

import (
	"testing"
	"time"
)

func allySiegeFixture(p point) *castleMap {
	return &castleMap{Zone: []territory{{
		Min: p.z - 1, Max: p.z + 1,
		Nodes: []xy{{p.x - 2, p.y - 2}, {p.x + 2, p.y - 2}, {p.x + 2, p.y + 2}, {p.x - 2, p.y + 2}},
	}}}
}

func TestAllianceSiegeZone(t *testing.T) {
	g := &Game{}
	g.gludio = allySiegeFixture(point{})
	g.siege.next = time.Now().Add(time.Hour)
	f := &NobleField{active: true, castle: CastleField{
		Inside: insideAreas(g.gludio.Zone), Attackers: map[int32]bool{2: true}, Defenders: map[int32]bool{1: true, 3: true},
	}}
	f.lord = 1
	g.siege.current = f
	s := &play{game: g, selected: &character{}}
	s.actor = &participant{}
	check := func(want bool) {
		t.Helper()
		got, err := s.allySiegeZone()
		if err != nil || got != want {
			t.Fatalf("clan %d zone=%t want=%t err=%v", s.actor.clan.id, got, want, err)
		}
	}
	for _, clan := range []int32{1, 2, 3, 4} {
		s.actor.clan = clanRecord{id: clan, leader: true}
		s.selected.PosZ = 1
		check(true)
		s.selected.PosZ = 2
		check(false)
	}
	s.selected.PosZ = 0
	s.selected.PosX = 3
	check(false)
	s.selected.PosX = 0
	old := &NobleField{active: true, castle: f.castle}
	old.End()
	s.battlefield = old
	check(true)
	if s.battlefield != old {
		t.Fatal("consumed phase change before combat tick")
	}
	s.battlefield = f
	g.siege.current = nil
	check(false)
	s.actor.field.Store(f)
	check(true)
	f.End()
	check(false)
}
