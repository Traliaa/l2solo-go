package siegepreview

import (
	"encoding/json"
	"os"
	"testing"
)

func TestTravelRoutes(t *testing.T) {
	data, err := os.ReadFile("testdata/travel.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][4]int64
	if err = json.Unmarshal(data, &cases); err != nil || len(cases) != 256 {
		t.Fatal(err, len(cases))
	}
	towns := map[int64]string{}
	for _, v := range network.Towns {
		towns[int64(v.Gate)] = v.Key
		if v.Gate != 0 && network.town(v.Point).Gate != v.Gate {
			t.Error("town", v, network.town(v.Point))
		}
	}
	for _, v := range cases {
		r, ok := network.paths[towns[v[0]]][towns[v[1]]]
		if ok != (v[2] >= 0) || ok && (r.fee != v[2] || int64(len(r.steps)) != v[3]) {
			t.Fatalf("%v got %+v", v, r)
		}
	}
}
func TestPaidJourney(t *testing.T) {
	e, c, _ := petFixture(t, 12077)
	e.world.PetStops = map[int]Point{}
	for _, v := range network.Towns {
		e.world.PetStops[v.Gate] = v.Point
	}
	start, end := e.world.PetStops[7848], e.world.PetStops[7059]
	c.Actor.Position = start
	q := &PetPlan{Adena: 28610, Reserve: 100, Items: map[int]int{736: 1}}
	c.PetPlan = q
	q.Karma = 1
	if e.travel(c, end, 0) {
		t.Fatal("karma")
	}
	q.Karma = 0
	if e.travel(c, end, 11) {
		t.Fatal("spent reserved funds")
	}
	c.Actor.Position.X += 3000
	if !e.travel(c, end, 10) || c.Casting == nil || q.Items[736] != 0 {
		t.Fatal("recall", network.town(c.Actor.Position), c.Casting)
	}
	clear(e.used)
	e.at += 20000
	e.magic()
	if c.Actor.Position != start {
		t.Fatal("recall destination", c.Actor.Position)
	}
	c.Speed = 5000
	e.elapsed = 1000
	for range 30 {
		clear(e.used)
		e.at += 1000
		if !e.travel(c, end, 10) {
			break
		}
	}
	if q.Adena != 110 || network.town(c.Actor.Position).Gate != 7059 || c.Actor.Position != c.Companion.Position {
		t.Fatal(q, c.Actor.Position, network.town(c.Actor.Position))
	}
}
func TestGatherAndCraft(t *testing.T) {
	w, u, g := questScene(t, 420)
	q := u.PetPlan
	q.Items = nil
	q.Stage = 2
	q.Count = 10
	q.Adena = 1199
	q.Reserve = 100
	w.PetStops[7081] = u.Actor.Position
	questMob(&w, 5, 1, 50)
	g.materials = map[int][]dropGroup{5: {
		{100, []materialDrop{{1870, 10, 10, 100}}},
		{100, []materialDrop{{1871, 10, 10, 100}}},
		{100, []materialDrop{{1873, 3, 3, 100}}},
	}}
	for i := int64(1); i <= 4; i++ {
		if _, err := w.Step(0, 1+i*1000, g); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if q.Items[1870] != 10 || q.Items[2130] != 0 || q.Adena != 1199 {
				t.Fatal(q)
			}
			q.Adena++
		}
	}
	if q.Stage != 3 || q.Adena != 100 || q.Items[1870] != 0 || q.Items[2130] != 0 {
		t.Fatal(q)
	}
}
func TestLoadedMaterialSources(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0 data")
	}
	a, err := ReadAcademy(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.materials[5]) == 0 {
		t.Fatal("missing drop groups")
	}
	for _, v := range network.Towns {
		if _, ok := a.stops[v.Gate]; v.Gate != 0 && !ok {
			t.Error("gate", v)
		}
	}
}

type ridge struct{ sky }

func (ridge) AirGround(p Point) (Point, bool) {
	p.Z = 0
	if p.X == 75 {
		p.Z = 200
	}
	return p, true
}
func TestAirCombat(t *testing.T) {
	e, c, o := pair(t)
	c.Wyvern = &Wyvern{}
	c.Actor.Position.Z = 60
	c.Skills = []Skill{bolt()}
	e.geo = ridge{}
	e.flights()
	if c.Casting != nil {
		t.Fatal("cast through ridge")
	}
	e.geo = sky{}
	clear(e.used)
	e.flights()
	if c.Casting == nil {
		t.Fatal("no spell", c.Actor.Position, o.Actor.Position)
	}
	e.at += 1500
	clear(e.used)
	e.magic()
	if o.HP >= 100 {
		t.Fatal("no damage", e.events)
	}
}
func TestAirWeapon(t *testing.T) {
	e, c, o := pair(t)
	e.geo = sky{}
	c.Wyvern = &Wyvern{}
	c.Attack = 20
	c.Reach = 100
	c.Actor.Position.Z = 300
	e.flights()
	if o.HP != 100 {
		t.Fatal("ignored altitude")
	}
	o.Wyvern = &Wyvern{}
	o.Actor.Position.Z = 300
	clear(e.used)
	e.flights()
	if o.HP >= 100 {
		t.Fatal("no air hit", e.events)
	}
}
