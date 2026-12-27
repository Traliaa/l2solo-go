package siegepreview

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRegionalHunt(t *testing.T) {
	w, u, g := questScene(t, 419)
	w.Layout.Field = []float64{-100, -100, -100, 100, 100, 100}
	u.PetPlan.Stage = 1
	u.Speed = 3000
	mob := soldier(72)
	mob.Attack = 0
	mob.NPCType = "Monster"
	x := site{103, 1 << 40, Point{X: -9000}, 5000}
	r := &RegionIndex{templates: map[int64]Fighter{103: *mob}, cells: map[[2]int][]site{gridCell(x.pos): {x}}, byID: map[int][]site{103: {x}}}
	tr := RegionalTerrain{g, r}
	step := func(at int64) {
		if _, err := w.Step(0, at, tr); err != nil {
			t.Fatal(at, err)
		}
	}
	step(1001)
	if len(w.Guards) != 0 || u.Actor.Position.X >= -100 {
		t.Fatal("remote travel", u.Actor.Position)
	}
	for i := int64(2); i <= 6 && u.PetPlan.Count == 0; i++ {
		step(1 + 1000*i)
	}
	if u.PetPlan.Count != 1 || len(w.Guards) != 1 {
		t.Fatal("hunt", u.Actor.Position, u.PetPlan, len(w.Guards))
	}
	due := w.Guards[x.slot].ReturnAt
	u.Actor.Position = Point{X: 70}
	step(w.At + 500)
	if len(w.Guards) != 0 || len(w.Sleeping) != 1 {
		t.Fatal("eviction")
	}
	b, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	w = World{}
	if err = json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	u = w.Squads[7].Units[7]
	u.Actor.Position = x.pos
	step(due - 1)
	if w.Guards[x.slot].Unit.Actor.Alive || u.PetPlan.Count != 1 {
		t.Fatal("early return")
	}
	step(due)
	if u.PetPlan.Count != 2 {
		t.Fatal("no respawn", u.PetPlan, w.Guards[x.slot].ReturnAt)
	}
}
func TestRegionStops(t *testing.T) {
	w, u, g := questScene(t, 419)
	w.PetStops = nil
	w.Layout.Field = []float64{0, -100, -100, 100, 100, 100}
	u.Speed = 5000
	r := &RegionIndex{byID: map[int][]site{7731: {{pos: Point{X: 15000}}, {pos: Point{X: 8000}}}}}
	for i := int64(1); i <= 3; i++ {
		if _, err := w.Step(0, 1+i*1000, RegionalTerrain{g, r}); err != nil {
			t.Fatal(err)
		}
		if i < 3 && u.PetPlan.Stage != 0 {
			t.Fatal("remote interaction")
		}
	}
	if u.PetPlan.Stage != 1 || u.Actor.Position.X != 8000 {
		t.Fatal(u.Actor.Position, u.PetPlan)
	}
	if gridCell(Point{X: -1, Y: 6000}) != ([2]int{-1, 1}) {
		t.Fatal("grid")
	}
}
func TestRegionCatalogue(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	r, err := ReadRegions(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{7731, 7899, 5185, 231, 103, 580, 68, 5} {
		v, ok := r.Nearest(id, Point{})
		if !ok || v == (Point{}) || id < 7000 && r.templates[int64(id)].NPCType != "Monster" {
			t.Error(id, v, ok, r.templates[int64(id)].NPCType)
		}
	}
	for id, pack := range r.packs {
		for _, rule := range pack {
			if r.templates[int64(rule.MinionID)].NPCType != "Monster" {
				t.Errorf("missing escort %d of %d", rule.MinionID, id)
			}
		}
	}
	t.Log(len(r.byID), len(r.cells), len(r.rules), len(r.packs), len(r.boss.sites), len(r.boss.packs))
}

type gapTerrain struct{ ground }

func (gapTerrain) Floor(a, b Point) (Point, bool) { return b, b.X < 8000 }

func TestRegionBlockedSite(t *testing.T) {
	e, c, _ := petFixture(t, 12077)
	e.geo = gapTerrain{}
	c.PetPlan = &PetPlan{Goal: 419, Stage: 1, Adena: 100000}
	c.Speed = 100
	e.elapsed = 1000
	e.regions = &RegionIndex{templates: map[int64]Fighter{103: {NPCType: "Monster"}}, byID: map[int][]site{103: {
		{id: 103, slot: 1001, pos: Point{X: 9000}},
		{id: 103, slot: 1002, pos: Point{X: -12000}},
	}}}
	if !e.seek(c, []int{103}, false) || c.PetPlan.RetrySpawn[1001] <= e.at || c.PetPlan.Adena != 100000 {
		t.Fatal("charged for missing tile", c.PetPlan)
	}
	before := c.Actor.Position
	clear(e.used)
	e.at += 1000
	if !e.seek(c, []int{103}, false) || c.Actor.Position.X >= before.X {
		t.Fatal("alternate site", e.events)
	}
}
