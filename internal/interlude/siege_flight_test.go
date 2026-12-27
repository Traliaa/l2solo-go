//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"os"
	"testing"
)

func TestGludioWyvernFlight(t *testing.T) {
	w, g := fieldGludio(t, 1)
	a, err := sp.ReadAcademy(os.DirFS(os.Getenv("SIEGE_DATA")))
	if err != nil {
		t.Fatal(err)
	}
	terrain := sp.TrainingTerrain{Terrain: g, Academy: a}
	for _, s := range w.Squads {
		for _, u := range s.Units {
			u.ReadyAt = 60000
		}
	}
	for _, v := range w.Guards {
		v.Unit.ReadyAt = 60000
	}
	s := w.Squads[8]
	s.Clan.Members[0].Level = 65
	u := s.Units[801]
	u.ReadyAt = 0
	p := u.Actor.Position
	floor, ok := g.Bind(w.Layout, &w.Battle).(sp.FlightSurface).AirGround(p)
	if !ok {
		t.Fatal("no terrain")
	}
	u.Actor.Position = floor
	u.Companion, err = a.Pet(12526, 55, floor, 1)
	if err != nil {
		t.Fatal(err)
	}
	u.CrystalsB = 10
	if !w.MountWyvern(a, 801, floor, 1) {
		t.Fatal("no mount")
	}
	top := floor
	top.Z += 350
	end := top
	end.X += 120
	if !u.FlyTo([]sp.Point{top, end}, false) {
		t.Fatal("no route")
	}
	hit := false
	for i := int64(1); i < 16 && u.Wyvern != nil; i++ {
		report, err := w.Step(0, 1+i*1000, terrain)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range report.Combat {
			if event.Actor == 801 && event.Action == "hit" && event.Amount > 0 && u.Actor.Position == end && u.Wyvern != nil {
				hit = true
				if !u.FlyTo(nil, true) {
					t.Fatal("descent")
				}
			}
		}
		if i == 1 && u.Actor.Position.Z <= floor.Z+64 {
			t.Fatal("ground clamp", u.Actor.Position)
		}
	}
	if !hit {
		t.Fatal("no airborne attack", u.Actor.Position, u.Focus)
	}
	if u.Wyvern != nil || u.Actor.Position.X != end.X || u.Companion.Position != u.Actor.Position {
		t.Fatal("landing", floor, u.Actor.Position, u.Wyvern)
	}
}
