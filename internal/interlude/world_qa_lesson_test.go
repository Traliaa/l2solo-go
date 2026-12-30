package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

func TestQALessonWeaponAndRank(t *testing.T) {
	s, _ := peerPair(t)
	s.worldBot = true
	s.game.teachers = map[int32][]int32{1: {0}}
	s.selected.Sp = 50
	strike := func(id, cost int32, weapons ...string) skillLearn {
		return skillLearn{ID: id, NPC: true, Required: 1, Level: 1, Cost: cost, Def: skillDefinition{ID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, cost: 5, hit: 800, weapons: weapons}}}
	}
	c := s.game.classes[0]
	c.training = []skillLearn{strike(16, 10, "DAGGER"), strike(56, 15, "BOW"), strike(3, 50, "SWORD", "BLUNT")}
	s.game.classes[0] = c
	check := func(id int32) {
		t.Helper()
		if got := s.nextLesson(); got.ID != id {
			t.Fatalf("lesson %d, want %d", got.ID, id)
		}
	}
	equipTestWeapon(s, itemDef{weaponType: "SWORD"})
	check(16) // existing population
	s.qaPilot = true
	check(3)
	equipTestWeapon(s, itemDef{weaponType: "DAGGER"})
	check(16)
	equipTestWeapon(s, itemDef{weaponType: "BOW"})
	check(56)
	equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
	s.selected.Sp = 49
	check(0)
	s.selected.Sp = 50
	s.learned = []skillDefinition{c.training[2].Def}
	check(0)
	var next skillLearn
	if err := xml.Unmarshal([]byte(`<skill skillId="3" skillLevel="2" levelUpSp="50" learnedByNpc="true" getLevel="1"><item id="999" count="1"/></skill>`), &next); err != nil {
		t.Fatal(err)
	}
	next.Def = strike(3, 50, "BLUNT").Def
	next.Def.DisplayLevel = 2
	next.Def.Attack.rank = 2
	c.training = append(c.training, next)
	s.game.classes[0] = c
	check(0)
	var book held
	book.ItemID, book.Quantity, book.EquippedSlot = 999, 1, -1
	s.bags[s.selected.ObjectID] = append(s.bag(), book)
	check(3)
	if s.nextLesson().Level != 2 || s.count(999) != 1 || s.selected.Sp != 50 {
		t.Fatal("selection changed inventory or rank")
	}
}

func TestQAElfSelfSkills(t *testing.T) {
	s, _ := peerPair(t)
	now := time.Now()
	s.health, s.mp = 90, 80
	c := s.game.classes[0]
	c.class = 18
	c.skills = []skillDefinition{
		{ID: 91, DisplayLevel: 1, Attack: &attackSkill{id: 91, rank: 1, cost: 5, hit: 800, modifier: &attackModifier{group: "PD_UP"}}},
		{ID: 58, DisplayLevel: 1, Attack: &attackSkill{id: 58, rank: 1, cost: 10, hit: 800, heal: 40}},
	}
	check := func(want int32) {
		t.Helper()
		if got := s.qaSelfSkill(now, c); got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
	check(91)
	s.boosts = map[int32]herbEffect{1040: {group: "PD_UP", until: now.Add(time.Minute)}}
	check(0)
	s.health = 45
	check(58)
	s.mp = 29
	check(0)
	s.mp = 80
	c.class = 31
	check(0)
}
