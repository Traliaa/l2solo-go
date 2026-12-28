package siegepreview

import "testing"

type elementalGround struct {
	ground
	blocked Point
	rays    int
}

func (g *elementalGround) Visible(_, to Point) bool {
	g.rays++
	return to != g.blocked
}
func TestElementalRoster(t *testing.T) {
	w := battleCrowd(100)
	g := &elementalGround{}
	e, err := w.encounter(1001, ground{})
	if err != nil {
		t.Fatal(err)
	}
	e.geo = g
	g.blocked = e.all[10].Actor.Position
	fire := Skill{ID: 1230, Kind: "damage"}
	water := Skill{ID: 1175, Kind: "damage"}
	wind := Skill{ID: 1177, Kind: "damage"}
	e.all[10].Skills = []Skill{fire, wind}
	e.all[11].Skills = []Skill{fire, water}
	e.all[12].Skills = []Skill{water}
	e.all[13].Skills = []Skill{{ID: 1191, Kind: "buff"}}
	e.all[14].Skills = []Skill{wind}
	e.all[14].Actor.Alive = false
	e.all[20].Skills = []Skill{wind}
	risks := e.incoming(e.all[0])
	if !risks["elemental"] || !risks["fire"] || !risks["water"] || risks["wind"] || g.rays != 2 {
		t.Fatal(risks, g.rays)
	}
	e.all[14].Actor.Alive = true
	if !e.incoming(e.all[1])["wind"] {
		t.Fatal("ignored revived caster")
	}
}
