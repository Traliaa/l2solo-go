package siegepreview

import (
	"encoding/json"
	"testing"
)

func TestCombatPotions(t *testing.T) {
	w := skirmish()
	e, err := w.encounter(1000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	c, o := e.all[0], e.all[1]
	c.MaxHP, c.HP = 2000, 1301
	c.Bag = &RaidBag{Items: map[int]int{1060: 1, 727: 1, 1061: 1, 1539: 1, 1540: 2}}
	if e.drink(c, o) {
		t.Fatal("above threshold")
	}
	c.HP = 1300
	c.Casting = &SpellCast{}
	if e.drink(c, o) {
		t.Fatal("casting")
	}
	c.Casting = nil
	if !e.drink(c, o) || c.Bag.Items[1060] != 0 || c.HP != 1300 || c.Reuse[2031] != 10000 {
		t.Fatal(c.Bag, c.Reuse)
	}
	c.HP = 501
	if e.drink(c, o) {
		t.Fatal("overlapping gradual healing")
	}
	c.HP = 500
	if !e.drink(c, o) || c.HP != 935 || c.Bag.Items[1540] != 1 {
		t.Fatal(c.HP)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var restored World
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	e, err = restored.encounter(15000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	e.periodic()
	c = e.all[0]
	if c.HP != 1047 || len(e.events) != 7 {
		t.Fatal(c.HP, e.events)
	}
	e.periodic()
	if c.HP != 1047 {
		t.Fatal("double tick")
	}
	if !e.drink(c, e.all[1]) || c.Bag.Items[727] != 0 {
		t.Fatal(c.Bag)
	}
	c.Effects = nil
	if e.drink(c, e.all[1]) {
		t.Fatal("shared skill reuse bypass")
	}
}

func TestPotionThresholds(t *testing.T) {
	w := skirmish()
	e, err := w.encounter(1000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	c := e.all[0]
	c.Bag = &RaidBag{Items: map[int]int{1539: 1, 1540: 1}}
	for _, tc := range []struct {
		role string
		hp   int64
		pvp  bool
		want int
	}{
		{"fighter", 35, false, 1539}, {"archer", 35, false, 0}, {"archer", 25, false, 1539},
		{"mage", 12, false, 1540}, {"healer", 25, true, 1540}, {"mage", 65, true, 1539},
	} {
		c.member.Role, c.HP = tc.role, tc.hp
		if got := c.bottle(tc.pvp, e.at).item; got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
