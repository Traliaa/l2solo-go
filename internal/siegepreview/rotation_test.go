package siegepreview

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

func TestOriginalTrainingAndCharges(t *testing.T) {
	data, err := os.ReadFile("testdata/charges.json")
	if err != nil {
		t.Fatal(err)
	}
	var tests struct {
		Lineage [][]int
		Samples []struct {
			Shot, Wit, Heal                 int
			Add, Rate, Damage, Time, Chance float64
		}
	}
	if err = json.Unmarshal(data, &tests); err != nil {
		t.Fatal(err)
	}
	if len(tests.Lineage) != 119 || len(tests.Samples) != 72 {
		t.Fatal("missing samples")
	}
	for i, chain := range tests.Lineage {
		if !slices.Equal(chain, lineage(i)) {
			t.Fatal(i, chain, lineage(i))
		}
	}
	e := encounter{}
	for i, v := range tests.Samples {
		c := combatant{Fighter: soldier(1)}
		o := combatant{Fighter: soldier(2)}
		c.MAtk = 600
		o.MDef = 350
		c.WIT = v.Wit
		c.CritMultiplier = 1.5
		c.CritAdd = v.Add
		c.CastSpeed = 440
		c.Weapon = Weapon{Kind: "Weapon.Sword", Rank: "c", Spiritshot: 2}
		c.Shots = map[int]int{2511: v.Shot * 2, 3949: v.Shot}
		q := c.charge(true)
		s := Skill{CastMS: 1800, Power: 55, BaseChance: float64(v.Wit + 10)}
		d := e.rawDamage(&c, &o, s, q)
		if v.Add > 0 {
			d *= 4
		}
		chance := chargedChance(s, 600, 350, 72, 71, 1, q)
		if math.Abs(d-v.Damage) > 1e-8 || math.Abs(c.critRate()-v.Rate) > 1e-9 || math.Abs(c.castTime(s, q)-v.Time) > 1e-9 || q.heal(200) != int64(v.Heal) || math.Abs(chance-v.Chance) > 1e-8 {
			t.Fatal(i, d, c.critRate(), c.castTime(s, q), chance, v)
		}
	}
}

func TestRankPromotion(t *testing.T) {
	a := Academy{tree: map[int][]course{
		10: {{1177, []rank{{1, 1}, {2, 7}, {3, 10}}}},
		11: {{1177, []rank{{3, 20}, {4, 25}}}},
		12: {{1230, []rank{{1, 40}}}},
	}, book: Book{}, defined: map[[2]int]bool{}}
	for _, k := range [][2]int{{1177, 1}, {1177, 2}, {1177, 3}, {1230, 1}} {
		a.defined[k] = true
		a.book[k] = Skill{ID: k[0], Level: k[1]}
	}
	u := soldier(1)
	u.Training = &Training{ClassID: 11}
	for _, level := range []int{1, 7, 10, 20, 39, 39} {
		if err := a.train(u, level); err != nil {
			t.Fatal(err)
		}
		want := 1
		if level >= 7 {
			want = 2
		}
		if level >= 20 {
			want = 3
		}
		if len(u.Skills) != 1 || u.Skills[0].Level != want {
			t.Fatal(level, u.Skills)
		}
	}
	u.Training.ClassID = 94
	if err := a.train(u, 76); err != nil || u.BaseClass != 12 || len(u.Skills) != 2 || u.Training.Known[1230] != 1 {
		t.Fatal(err, u.Skills)
	}
}

func TestChargedRotation(t *testing.T) {
	w, a, b := duel()
	a.Weapon = Weapon{Kind: "Weapon.Sword", Rank: "b", Spiritshot: 2}
	a.Shots = map[int]int{3950: 3, 2512: 2, 3951: 30}
	a.CritAdd = 400
	b.MaxHP = 1000
	b.HP = 1000
	b.CP = 0
	strong := bolt()
	weak := strong
	weak.ID = 1177
	weak.Power = 2
	a.Skills = []Skill{weak, strong}
	turn(t, &w, 1000)
	if a.Casting == nil || a.Casting.Skill.ID != 1230 || a.Shots[3950] != 1 || a.Casting.Due != 1840 {
		t.Fatal(a.Casting)
	}
	turn(t, &w, 1840)
	if b.HP != 709 {
		t.Fatal(b.HP)
	}
	turn(t, &w, 2000)
	if a.Casting == nil || a.Casting.Skill.ID != 1177 || a.Casting.Charge.Item != 2512 || a.Shots[2512] != 0 {
		t.Fatal(a.Casting)
	}
	b.Actor.Position.X = 500
	turn(t, &w, 3000)
	if b.HP != 709 || a.Shots[3950] != 1 || a.charge(true).Count != 0 {
		t.Fatal("lost target or wrong grade")
	}
}

func TestSoulshot(t *testing.T) {
	w, a, b := duel()
	a.Attack = 15
	a.Reach = 200
	a.Weapon = Weapon{Kind: "Weapon.Bow", Rank: "d", Soulshot: 3}
	a.Shots = map[int]int{1463: 4, 1464: 100}
	turn(t, &w, 1000)
	if a.Shots[1463] != 1 || a.charge(false).Count != 0 || b.HP != 70 {
		t.Fatal(a.Shots, b.HP)
	}
}

func TestChargedArea(t *testing.T) {
	w, a, b := duel()
	b.Actor.OnField = false
	s := bolt()
	s.Radius = 100
	a.Skills = []Skill{s}
	a.Weapon = Weapon{Rank: "none", Spiritshot: 3}
	a.Shots = map[int]int{5790: 6}
	w.Guards = map[int64]*Guard{}
	for i := int64(1); i <= 3; i++ {
		u := soldier(80 + float64(i))
		u.MDef = 100
		u.Attack = 0
		w.Guards[i] = &Guard{Unit: *u}
	}
	turn(t, &w, 1000)
	turn(t, &w, 1840)
	if a.Shots[5790] != 3 {
		t.Fatal(a.Shots)
	}
	for _, g := range w.Guards {
		if g.Unit.HP != 49 {
			t.Fatal(g.Unit.HP)
		}
	}
}

func TestManaPricing(t *testing.T) {
	w, u, _ := duel()
	c := combatant{Fighter: u, member: w.Squads[7].Clan.Members[0]}
	c.SeatedMPPerSecond = 10
	s := bolt()
	s.Cost = 30
	cheap := s
	cheap.Cost = 5
	other := combatant{Fighter: soldier(1)}
	if c.damageRate(&other, s, 70) <= c.damageRate(&other, cheap, 50) {
		t.Fatal("full mana")
	}
	c.MP = 35
	if c.damageRate(&other, s, 70) >= c.damageRate(&other, cheap, 50) {
		t.Fatal("low mana")
	}
}
