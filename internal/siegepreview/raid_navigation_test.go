package siegepreview

import (
	"encoding/json"
	"testing"
)

type questFloor struct {
	ground
	calls   int
	blocked bool
}

func (g *questFloor) QuestRoute(_, to Point, _ float64) []Point {
	g.calls++
	if g.blocked {
		return nil
	}
	return []Point{to}
}
func (g *questFloor) Floor(_, b Point) (Point, bool) { return b, !g.blocked }

func TestRaidNavigation(t *testing.T) {
	w, tr := highScene(12372)
	tr.RegionIndex = highIndex(t)
	e, err := w.encounter(1001, tr)
	if err != nil {
		t.Fatal(err)
	}
	floor := &questFloor{}
	e.geo = floor
	c := e.byID[7]
	c.Actor.Position = towerLower
	c.Bag.Items[4402] = 1
	floor.blocked = true
	if e.towerTransfer(c, towerMiddle) || c.Bag.Items[4402] != 1 {
		t.Fatal("spent stone on invalid landing")
	}
	floor.blocked = false
	if !e.towerTransfer(c, towerMiddle) || c.Bag.Items[4402] != 0 || c.Actor.Position.Z != 935 {
		t.Fatal("missed vortex")
	}
	if e.questNear(c, Point{X: c.Actor.Position.X, Y: c.Actor.Position.Y, Z: 1035}, 120) {
		t.Fatal("wrong floor")
	}
	c.Actor.Position = Point{X: 147966, Y: -55228, Z: -2728}
	c.PetPlan = &PetPlan{Adena: 2400, Reserve: 100}
	if !e.questTravel(c, highEpics[12899].gate, 0, 120, "walk") || c.PetPlan.Adena != 100 || c.Actor.Position != forgeMouth {
		t.Fatal("forge gate", c.Actor.Position, c.PetPlan.Adena)
	}
	c.Actor.Position = Point{X: 83396, Y: 147904, Z: -3400}
	c.PetPlan.Adena = 6499
	if !e.questTravel(c, Point{X: 122881, Y: 110792, Z: -3722}, 0, 120, "walk") || c.PetPlan.Adena != 6499 {
		t.Fatal("spent reserve")
	}
}

func TestRaidNavigationResume(t *testing.T) {
	w, tr := highScene(12211)
	tr.RegionIndex = highIndex(t)
	e, err := w.encounter(1001, tr)
	if err != nil {
		t.Fatal(err)
	}
	floor := &questFloor{}
	e.geo = floor
	to := highEpics[12211].gate
	to.X += 600
	for _, key := range []int64{7, 8} {
		if !e.questWalk(e.byID[key], to, 100, "walk") {
			t.Fatal(key)
		}
	}
	if floor.calls != 1 {
		t.Fatal("duplicate group search", floor.calls)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved World
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	e, err = saved.encounter(2001, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.geo = floor
	c := e.byID[7]
	if !e.questWalk(c, to, 100, "walk") || floor.calls != 1 {
		t.Fatal("lost plan")
	}
	pos := c.Actor.Position
	floor.blocked = true
	if e.questWalk(c, to, 100, "walk") || c.Actor.Position != pos {
		t.Fatal("crossed a closed gate")
	}
}
