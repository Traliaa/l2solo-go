package siegepreview

import (
	"encoding/json"
	"testing"
)

func wildScene(t *testing.T) (*encounter, *combatant, site) {
	e, c, o := pair(t)
	o.Actor.OnField = false
	e.world.Guards = map[int64]*Guard{}
	e.elapsed = 1000
	u := soldier(0)
	u.NPCType = "Monster"
	e.regions = &RegionIndex{
		profiles:  map[int]behavior{117: {hostile: true, clan: "pack", radius: 500, help: 300, walk: 50}, 118: {clan: "pack", radius: 500}},
		templates: map[int64]Fighter{117: *u, 118: *u},
		rules:     map[int64]spawnRule{}, cells: map[[2]int][]site{}, byID: map[int][]site{},
		packs: map[int][]minionRule{117: {{117, 118, 2, 2}}},
	}
	c.PetPlan = &PetPlan{}
	return e, c, site{117, 1 << 40, Point{X: 170}, 10000}
}
func (e *encounter) wildActor(slot int64) *combatant {
	m := &combatant{Fighter: &e.world.Guards[slot].Unit, id: -slot, side: "wild"}
	e.all = append(e.all, m)
	return m
}

func TestWildTerritory(t *testing.T) {
	e, _, _ := wildScene(t)
	var z []spawnZone
	err := json.Unmarshal([]byte(`[{"bounds":[{"locX":0,"locY":0},{"locX":400,"locY":0},{"locX":400,"locY":100},{"locX":100,"locY":100},{"locX":100,"locY":400},{"locX":0,"locY":400}],"spawns":[{"selfId":118,"total":6,"respawn":30},{"selfId":118,"period":"night","total":2,"coords":[{"locX":42},{"locX":43}]}]}]`), &z)
	if err != nil {
		t.Fatal(err)
	}
	slot := int64(1 << 40)
	e.regions.index(z, &slot)
	e.stream()
	if len(e.world.Guards) != 6 {
		t.Fatal("day", len(e.world.Guards))
	}
	seen := map[Point]bool{}
	for _, g := range e.world.Guards {
		p := g.Post.Spawn
		if p.X > 100 && p.Y > 100 || p.X < 0 || p.Y < 0 || p.X > 400 || p.Y > 400 || seen[p] {
			t.Fatal("outside concave territory or duplicate", p)
		}
		seen[p] = true
	}
	area := territory(z[0].Bounds)
	if !area.crosses(Point{X: 50, Y: 300}, Point{X: 300, Y: 50}) {
		t.Fatal("shortcut outside territory")
	}
	e.world.Night = true
	e.stream()
	if len(e.world.Guards) != 10 {
		t.Fatal("night", len(e.world.Guards))
	}
	e.world.Night = false
	e.stream()
	if len(e.world.Guards) != 6 {
		t.Fatal("night ended")
	}
}

func TestWildPack(t *testing.T) {
	e, c, x := wildScene(t)
	w := e.world
	active := map[int64]site{x.slot: x}
	e.regions.rules[x.slot] = spawnRule{bias: 2}
	e.activate(active)
	leader := w.Guards[x.slot]
	if len(w.Guards) != 3 || len(leader.Roam.Children) != 2 {
		t.Fatal("group")
	}
	for _, id := range leader.Roam.Children {
		d := planar(w.Guards[id].Post.Spawn, x.pos)
		if d < 80 || d > 300 {
			t.Fatal(d)
		}
	}
	a, b := leader.Roam.Children[0], leader.Roam.Children[1]
	first, second := w.Guards[a], w.Guards[b]
	e.damage(blow{c, e.wildActor(a), first.Unit.HP}, "hit")
	if first.ReturnAt != 0 {
		t.Fatal("ordinary minion has own timer")
	}
	e.at += 300001
	e.activate(active)
	if w.Guards[a].Unit.Actor.Alive {
		t.Fatal("refilled before leader")
	}
	e.damage(blow{c, e.wildActor(x.slot), leader.Unit.HP}, "hit")
	if leader.ReturnAt < e.at+8000 || leader.ReturnAt > e.at+12000 {
		t.Fatal("respawn bias", leader.ReturnAt)
	}
	e.activate(nil)
	if len(w.Sleeping) != 3 {
		t.Fatal("eviction")
	}
	e.at = leader.ReturnAt - 1
	e.activate(active)
	if w.Guards[b] != second || !second.Unit.Actor.Alive || leader.Unit.Actor.Alive {
		t.Fatal("survivor")
	}
	e.at++
	e.activate(active)
	if len(w.Guards) != 3 || w.Guards[b] == second || !w.Guards[a].Unit.Actor.Alive || w.Guards[x.slot] == leader {
		t.Fatal("replacement")
	}
}

func TestWildAggro(t *testing.T) {
	e, c, x := wildScene(t)
	e.activate(map[int64]site{x.slot: x})
	leader := e.wildActor(x.slot)
	helper := e.wildActor(e.world.Guards[x.slot].Roam.Children[0])
	if e.guardTarget(leader) != nil {
		t.Fatal("spawn grace")
	}
	e.at += 10000
	if e.guardTarget(leader) != c || e.guardTarget(helper) != nil {
		t.Fatal("hostility")
	}
	c.Actor.Position.Z = 401
	if e.guardTarget(leader) != nil {
		t.Fatal("height")
	}
	c.Actor.Position = Point{X: 671}
	if e.guardTarget(leader) != nil {
		t.Fatal("range")
	}
	c.Actor.Position = Point{X: 70}
	e.damage(blow{c, leader, 1}, "hit")
	if helper.Focus != c.id || e.guardTarget(helper) != c {
		t.Fatal("no help")
	}
}

func TestWildWalkHome(t *testing.T) {
	e, _, x := wildScene(t)
	e.activate(map[int64]site{x.slot: x})
	u := e.wildActor(x.slot)
	u.Actor.Position.X += 600
	e.at += 1000
	e.wander()
	if u.Actor.Position.X != x.pos.X+550 {
		t.Fatal("walk speed", u.Actor.Position)
	}
	clear(e.used)
	u.Focus, u.FocusUntil = 7, e.at+1000
	e.wander()
	if e.world.Guards[x.slot].Roam.Destination != nil {
		t.Fatal("walk not cancelled")
	}
}
