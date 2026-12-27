package siegepreview

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func questScene(t *testing.T, goal int) (World, *Fighter, TrainingTerrain) {
	e, c, _ := petFixture(t, 12077)
	a := e.academy
	for i := range 14 {
		a.quiz = append(a.quiz, 100*i+1)
	}
	for _, npc := range []int{12312, 12313, 12781, 12782} {
		for level := 1; level <= 81; level++ {
			v := a.pets[[2]int{12311, level}]
			v.NPCID = npc
			a.pets[[2]int{npc, level}] = v
		}
	}
	w := *e.world
	w.Squads[8].Units[8].Actor.OnField = false
	w.Guards = map[int64]*Guard{}
	w.PetStops = map[int]Point{}
	for _, id := range []int{7731, 7256, 7091, 7072, 7829, 7610, 7608, 7711, 7747, 7748, 7828, 7735, 7097, 7827, 7505} {
		w.PetStops[id] = Point{X: 70}
	}
	w.Squads[7].Clan.Members[0].Level = 55
	c.Companion = nil
	c.PetPlan = &PetPlan{Goal: goal, Items: map[int]int{1870: 10, 1871: 10, 2130: 1, 1873: 3, 291: 1, 220: 1, 168: 1}}
	c.Attack = 1000
	c.Cooldown = 100
	return w, c.Fighter, TrainingTerrain{Terrain: ground{}, Academy: a}
}
func questMob(w *World, id, slot int64, hp int64) {
	u := soldier(72)
	u.NPCType = "Monster"
	u.HP, u.MaxHP = hp, hp
	u.Attack = 0
	w.Guards[slot] = &Guard{Post: GuardPost{Slot: slot, Template: id, RespawnMS: 100}, Tower: 1, Unit: *u}
}
func TestAutonomousPetQuests(t *testing.T) {
	for _, r := range []struct {
		goal int
		mob  int64
		npc  int
	}{{42, 68, 12780}, {43, 171, 12782}, {44, 919, 12781}, {419, 103, 12077}, {420, 231, 0}} {
		w, u, g := questScene(t, r.goal)
		questMob(&w, r.mob, 1, 50)
		if r.goal == 420 {
			questMob(&w, 580, 2, 50)
		}
		for i := int64(1); i <= 420 && !u.PetPlan.Done; i++ {
			if _, err := w.Step(0, 1+i*200, g); err != nil {
				t.Fatal(r, err)
			}
		}
		if !u.PetPlan.Done || u.Companion == nil || r.npc != 0 && u.Companion.Stats.NPCID != r.npc {
			t.Fatal(r, u.PetPlan)
		}
		if r.goal == 420 && (petCategory(u.Companion.Stats.NPCID) != "hatchling" || u.PetPlan.Items[1870] != 0) {
			t.Fatal(u.PetPlan)
		}
		if r.goal == 419 && len(u.PetPlan.Quiz) != 10 {
			t.Fatal(u.PetPlan)
		}
	}
}
func TestAutonomousEvolution(t *testing.T) {
	w, u, g := questScene(t, 421)
	w.Battle.End = 3000000
	for id, o := range w.Battle.Orders {
		o.End = w.Battle.End
		w.Battle.Orders[id] = o
	}
	u.Companion, _ = g.Pet(12311, 55, u.Actor.Position, 1)
	u.Companion.Food = map[int]int{4038: 20}
	for i := range int64(4) {
		questMob(&w, 5185+i, i+1, 100000)
	}
	for i := int64(1); i < 2000 && !u.PetPlan.Done; i++ {
		if _, err := w.Step(0, 1+i*1000, g); err != nil {
			t.Fatal(i, err)
		}
	}
	if !u.PetPlan.Done || u.Companion.Stats.NPCID != 12526 {
		t.Fatal(u.PetPlan, u.Companion.Progress)
	}
	for _, g := range w.Guards {
		if g.Unit.HP >= 100000 || g.Unit.HP == 0 {
			t.Fatal(g.Unit.HP)
		}
	}
}
func TestOriginalShopPrices(t *testing.T) {
	f, err := os.Open("testdata/pet_shop.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := range 84 {
		var r [3]int
		if err := d.Decode(&r); err != nil {
			t.Fatal(err)
		}
		if petPrice(r[0], r[1]) != int64(r[2]) {
			t.Fatal(i, r)
		}
	}
}
func TestPetStore(t *testing.T) {
	w, u, g := questScene(t, 0)
	w.PetStops = map[int]Point{7731: {X: 350}}
	u.Companion, _ = g.Pet(12077, 55, u.Actor.Position, 1)
	u.PetPlan = &PetPlan{Adena: 26500, Reserve: 100, FoodTarget: 10, Upgrade: true}
	weapon := petGear{Category: "wolf", Slot: "weapon"}
	weapon.Stats.PAtk = 4
	armor := petGear{Category: "wolf", Slot: "armor"}
	armor.Stats.PDef = 9
	g.gear = map[int]petGear{2505: weapon, 2506: armor}
	for i := int64(1); i <= 7; i++ {
		if _, err := w.Step(0, 1+i*1000, g); err != nil {
			t.Fatal(err)
		}
		if i == 1 && u.PetPlan.Adena != 26500 {
			t.Fatal("remote purchase")
		}
	}
	if u.PetPlan.Adena != 100 || u.Companion.Food[2515] != 10 || u.Companion.Progress.Weapon != 2505 || u.Companion.Progress.Armor != 2506 {
		t.Fatal(u.PetPlan, u.Companion.Progress)
	}
	if petPrice(7829, 5191) != 12000000 || petPrice(7731, 5191) != 0 || petPrice(7829, 5168) != 240 || petPrice(1, 2515) != 0 {
		t.Fatal("wrong seller")
	}
}

type sky struct{ ground }

func (sky) AirGround(p Point) (Point, bool) { p.Z = 0; return p, p.X < 400 }
func TestWyvernRoute(t *testing.T) {
	e, c, _ := petFixture(t, 12526)
	e.geo = sky{}
	e.world.Battle.Owner = 7
	c.CrystalsB = 10
	if !e.world.MountWyvern(e.academy, 7, c.Actor.Position, 1000) {
		t.Fatal("takeoff")
	}
	if c.FlyTo([]Point{{Z: math.NaN()}}, true) || !c.FlyTo([]Point{{X: 70, Z: 300}, {X: 300, Z: 300}}, true) {
		t.Fatal("path")
	}
	e.elapsed = 1000
	e.flights()
	if c.Actor.Position.Z != 200 {
		t.Fatal(c.Actor.Position)
	}
	raw, err := json.Marshal(c.Fighter)
	if err != nil {
		t.Fatal(err)
	}
	var saved Fighter
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	c.Fighter = &saved
	for range 6 {
		e.at += 1000
		clear(e.used)
		e.flights()
	}
	if c.Wyvern != nil || c.Actor.Position != (Point{X: 300}) || c.Companion.Position != c.Actor.Position {
		t.Fatal(c.Actor.Position, c.Wyvern)
	}
	if _, ok := e.airSegment(Point{Z: 200}, Point{X: 420, Z: 200}); ok {
		t.Fatal("missing terrain")
	}
	if _, ok := e.airSegment(Point{Z: 200}, Point{X: 90, Z: -1}); ok {
		t.Fatal("below terrain")
	}
}
