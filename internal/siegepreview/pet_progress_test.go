package siegepreview

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestOriginalPetRules(t *testing.T) {
	f, err := os.Open("testdata/pet.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := range 160 {
		var v struct {
			Level, Gap         int
			Loss, Delta        int64
			Penalty, PAtk, Run float64
		}
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		u := soldier(0)
		u.Companion = &Companion{Stats: companionStats{Level: v.Level, PAtk: 300, Run: 200}, HP: 1, Progress: &PetProgress{Mounted: true}}
		atk, run := u.rideStats(v.Level - v.Gap)
		if math.Abs(atk-v.PAtk) > 1e-8 || run != v.Run || levelPenalty(v.Level, v.Level-v.Gap) != v.Penalty || deathLoss(v.Level, v.Delta) != v.Loss {
			t.Fatal(i, v, atk, run)
		}
	}
}

func petFixture(t *testing.T, id int) (*encounter, *combatant, *combatant) {
	t.Helper()
	e, c, g := pair(t)
	a := &Academy{}
	a.pets = map[[2]int]companionStats{}
	for _, npc := range []int{12077, 12311, 12526, 12780, 12564, 12621} {
		for l := 1; l <= 81; l++ {
			a.pets[[2]int{npc, l}] = companionStats{NPCID: npc, Level: l, Exp: int64(l-1) * 1000, MaxHP: 100, MaxMP: 20, MaxFeed: 100, FeedNormal: 1, FeedBattle: 2, PAtk: 10, PDef: 5, Run: 200, AtkSpd: 500}
		}
	}
	p, err := a.Pet(id, 55, c.Actor.Position, 0)
	if err != nil {
		t.Fatal(err)
	}
	e.academy = a
	c.Companion = p
	c.member.Level = 55
	delete(e.byID, g.id)
	g.id = -1
	e.byID[-1] = g
	g.NPCType = "Monster"
	g.NPCLevel = 55
	g.RewardXP, g.RewardSP = 2000, 100
	e.world.Guards = map[int64]*Guard{1: {}}
	return e, c, g
}
func TestPetRewards(t *testing.T) {
	for _, row := range []struct {
		id     int
		xp, sp int64
	}{{12077, 1000, 50}, {12780, 200, 10}, {12564, 2000, 100}} {
		e, c, g := petFixture(t, row.id)
		p := c.Companion
		e.damage(blow{c, g, 50}, "pet_hit")
		e.damage(blow{c, g, 80}, "hit")
		if p.Progress.Exp != 54000+row.xp || p.Progress.SP != row.sp || p.Stats.Level != 55+int(row.xp/1000) || g.PetHits != nil {
			t.Fatal(row, p)
		}
	}
	e, c, g := petFixture(t, 12077)
	c.Companion.Position.X = 2600
	e.damage(blow{c, g, 100}, "pet_hit")
	if c.Companion.Progress.Exp != 54000 {
		t.Fatal("reward outside radius")
	}
	e.academy.awardPet(c.Companion, 1e9, 3e9)
	if c.Companion.Progress.Exp != 79999 || c.Companion.Progress.SP != 2147483647 || c.Companion.Stats.Level != 80 {
		t.Fatal(c.Companion)
	}
}
func TestPetResurrection(t *testing.T) {
	e, c, g := petFixture(t, 12077)
	p := c.Companion
	p.Target, p.PetHate, p.HP = -1, 10, 1
	g.Attack = 50
	if !e.guardAgainstPet(g, c) || p.Progress.DeadUntil != 1201000 || p.Stats.Level != 54 || p.Progress.Lost != 26 {
		t.Fatal(p.Progress)
	}
	c.PetScrolls = 1
	e.managePet(c)
	if c.PetScrolls != 0 || c.Casting == nil || c.Casting.Due != 16000 {
		t.Fatal(c.Casting)
	}
	e.at = 16000
	e.magic()
	if p.Stats.Level != 55 || p.HP != 100 || p.MP != 20 || p.Progress.Exp != 54000 || e.academy.revivePet(p, e.at, 100) {
		t.Fatal(p)
	}
	e.academy.petDeath(p, e.at)
	e.at += 1200000
	e.upkeep()
	if c.Companion != nil {
		t.Fatal("expired corpse")
	}
}
func TestPetGearAndOldSnapshot(t *testing.T) {
	e, c, _ := petFixture(t, 12077)
	p := c.Companion
	p.Progress = nil
	e.upkeep()
	if p.Progress == nil || p.Progress.Exp != 54000 {
		t.Fatal("missing legacy experience")
	}
	weak := petGear{Category: "wolf", Slot: "weapon"}
	weak.Stats.PAtk = 5
	strong := weak
	strong.Stats.PAtk = 11
	strong.Stats.PAtkSpd = 304
	other := petGear{Category: "strider", Slot: "armor"}
	other.Stats.PDef = 200
	e.academy.gear = map[int]petGear{1: weak, 2: strong, 3: other}
	p.Progress.Inventory = []int{1, 3, 2}
	e.upkeep()
	e.upkeep()
	if p.Stats.PAtk != 21 || p.Stats.AtkSpd != 304 || p.Progress.Weapon != 2 || p.Progress.Armor != 0 {
		t.Fatal(p)
	}
	p.Progress.Inventory = nil
	e.upkeep()
	if p.Stats.PAtk != 10 || p.Progress.Weapon != 0 {
		t.Fatal(p)
	}
}
func TestHatchlingQuest(t *testing.T) {
	e, c, _ := petFixture(t, 12311)
	p := c.Companion
	p.Progress.Inventory = []int{3912, 3919}
	step := func(id int, roll float64) bool { return e.academy.PetQuest(c.Fighter, 45, id, 1, roll) }
	if e.academy.PetQuest(c.Fighter, 44, 7610, 0, 0) || !step(7610, 0) || !step(7747, 0) || step(5185, .03) || !step(5185, .02) || step(5185, 0) || step(7747, 0) {
		t.Fatal(p.Progress)
	}
	for id := 5186; id <= 5188; id++ {
		if !step(id, 0) {
			t.Fatal(id)
		}
	}
	if !step(7747, 0) || step(7747, 0) || p.Stats.NPCID != 12526 || p.Progress.Exp != 54000 || len(p.Progress.Inventory) != 2 || p.Progress.Leaves != 0 {
		t.Fatal(p)
	}
}
func TestStriderAndWyvern(t *testing.T) {
	e, c, g := petFixture(t, 12526)
	g.Actor.OnField = false
	p := c.Companion
	if !e.managePet(c) || !c.riding() {
		t.Fatal("no mount")
	}
	c.MountFood = map[int]int{5169: 1}
	p.Food = map[int]int{5169: 1}
	p.Feed = 55
	e.at = 10000
	e.upkeep()
	if p.Feed != 100 || c.MountFood[5169] != 0 || p.Food[5169] != 1 {
		t.Fatal("wrong food inventory")
	}
	g.Actor.OnField = true
	e.managePet(c)
	if c.riding() {
		t.Fatal("failed to dismount")
	}
	c.CrystalsB = 10
	w := e.world
	if w.MountWyvern(e.academy, 7, p.Position, e.at) {
		t.Fatal("not lord")
	}
	w.Battle.Owner = 7
	if !w.MountWyvern(e.academy, 7, p.Position, e.at) || c.CrystalsB != 0 || c.Wyvern == nil || c.LandWyvern(Point{Z: 151}, e.at) {
		t.Fatal("wyvern")
	}
	c.Wyvern.Feed = 1
	e.at += 10000
	e.upkeep()
	if c.Wyvern != nil || c.riding() || p.Feed != 100 {
		t.Fatal("forced landing")
	}
}
