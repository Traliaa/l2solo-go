//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"os"
	"path/filepath"
	"testing"
)

func TestRegionalTravelCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := fieldGludio(t, 1)
	for _, s := range w.Squads {
		for _, u := range s.Units {
			u.Actor.OnField = false
		}
	}
	w.Guards = nil
	s := w.Squads[7]
	s.Clan.Members[0].Level = 55
	u := s.Units[701]
	u.Actor.OnField = true
	start, _ := tr.Nearest(7256, sp.Point{})
	goal, _ := tr.Nearest(7731, start)
	u.Actor.Position = start
	u.PetPlan = &sp.PetPlan{Goal: 419, Adena: 100000, Reserve: 5000}
	u.Speed = 500
	for i := int64(1); i <= 30 && u.PetPlan.Stage == 0; i++ {
		prev := u.Actor.Position
		report, err := w.Step(0, 1+i*1000, tr)
		if err != nil {
			t.Fatal(i, err)
		}
		if prev == u.Actor.Position && u.PetPlan.Stage == 0 {
			t.Fatal(i, prev, goal, report.Combat)
		}
	}
	if u.PetPlan.Stage != 1 || u.PetPlan.Adena != 97100 {
		t.Fatal(start, goal, u.Actor.Position, u.PetPlan)
	}
	t.Log(start, goal, u.Actor.Position, u.PetPlan.Adena)
	u.Attack = 20000
	for i := 0; i < 300 && u.PetPlan.Count == 0; i++ {
		prev := u.Actor.Position
		report, err := w.Step(0, w.At+1000, tr)
		if err != nil {
			t.Fatal(i, err)
		}
		if prev == u.Actor.Position && u.PetPlan.Count == 0 {
			t.Fatal(i, prev, len(w.Guards), report.Combat)
		}
	}
	if u.PetPlan.Count != 1 || u.PetPlan.Adena != 79100 {
		t.Fatal("no hunt", u.Actor.Position, len(w.Guards))
	}
	t.Log(u.Actor.Position, len(w.Guards), u.PetPlan.Count)
	// Move the observer to Dre Vanul to check the private CT0 pack on a second tile.
	pos, ok := tr.Nearest(117, sp.Point{})
	if !ok {
		t.Fatal("missing Dre Vanul")
	}
	u.Actor.Position = pos
	u.PetPlan.Done = true
	u.ReadyAt = w.At + 60000
	if _, err := w.Step(0, w.At+1000, tr); err != nil {
		t.Fatal(err)
	}
	groups, followers := 0, 0
	for slot, g := range w.Guards {
		if g.Post.Template != 117 {
			continue
		}
		groups++
		if g.Roam == nil || len(g.Roam.Children) > 3 {
			t.Fatal("bad group", slot)
		}
		for _, id := range g.Roam.Children {
			m := w.Guards[id]
			if m == nil || m.Post.Template != 118 || m.Roam.Leader != slot {
				t.Fatal("bad escort", id)
			}
			followers++
		}
	}
	if groups == 0 || followers == 0 {
		t.Fatal("missing CT0 escorts", groups, followers)
	}
	t.Log("Dre Vanul", groups, "escorts", followers)
}
func TestRegionCache(t *testing.T) {
	c := &tileCache{dir: t.TempDir()}
	for i := int32(1); i <= 13; i++ {
		if c.get([2]int32{i, 1}) != nil {
			t.Fatal("missing tile accepted")
		}
		if i == 12 {
			c.get([2]int32{1, 1})
		}
	}
	if c.entries[0].key[0] != 1 || c.entries[1].key[0] != 13 {
		t.Fatal("LRU")
	}
}
