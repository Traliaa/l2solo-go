package siegepreview

import (
	"encoding/json"
	"os"
	"testing"
)

func TestOriginalCompanion(t *testing.T) {
	f, err := os.Open("testdata/companion.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := range 96 {
		var v struct {
			HP, Rate, Hit, Amount, OwnerHate, PetHate int64
			Z                                         float64
			Can, On, Wait, Heal                       bool
		}
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		p := Companion{HP: v.HP, Pain: v.Rate, Position: Point{Z: v.Z}, Life: 1}
		if p.transfer(Point{}, v.Hit) != v.Amount || p.HP != v.HP-v.Amount || wantsHeal(v.HP, 100) != v.Heal || ownerWaits(v.Can, v.On, v.OwnerHate, v.PetHate, 3, 6) != v.Wait {
			t.Fatal(i, v)
		}
	}
}

func testServitor() *Companion {
	return &Companion{Position: Point{X: 70}, Stats: companionStats{NPCID: 12006, MaxHP: 100, PAtk: 10, PDef: 10, Run: 100, AtkSpd: 500}, HP: 100, Life: 20000, Active: 1000, Idle: 500, Next: 2000}
}

func TestCompanionCombined(t *testing.T) {
	w, a, b := duel()
	a.Companion = testServitor()
	a.Attack = 20
	turn(t, &w, 1000)
	if b.HP != 70 || a.Companion.Target != 8 || a.Companion.Ready != 2000 {
		t.Fatal(b.HP, a.Companion)
	}
	a.Companion.HP = 45
	a.Calls = []call{{Spell: Skill{ID: 1127, Kind: "pet_heal", Power: 80, Cost: 20, Range: 600, CastMS: 1000, ReuseMS: 10000}}}
	turn(t, &w, 2000)
	if a.Casting == nil || a.MP != 80 || b.HP != 60 {
		t.Fatal(a.Casting, a.MP, b.HP)
	}
	turn(t, &w, 3000)
	if a.Companion.HP != 100 || a.Companion.Life != 18000 || a.Reuse[1127] != 12000 {
		t.Fatal(a.Companion, a.Reuse)
	}
	a.Companion.Life = 1
	turn(t, &w, 4000)
	if a.Companion != nil {
		t.Fatal("expired")
	}
}
func TestCompanionPain(t *testing.T) {
	e, c, o := pair(t)
	o.Companion = testServitor()
	o.PainRank = 3
	o.CP = 30
	e.maintain(o)
	e.damage(blow{c, o, 40}, "hit")
	if o.CP != 2 || o.HP != 100 || o.Companion.HP != 88 || o.MP != 89 {
		t.Fatal(o.Vitals, o.Companion)
	}
	e.at = 7000
	e.upkeep()
	if o.MP != 88 || o.Companion.Fifths != 1 || o.Companion.Life != 17000 {
		t.Fatal(o.MP, o.Companion)
	}
	o.MP = 1
	e.at = 13000
	e.upkeep()
	if o.Companion.Pain != 0 || o.MP != 0 {
		t.Fatal("free toggle")
	}
	o.Companion.Life = 0
	o.Companion.Pain = 50
	if o.Companion.transfer(Point{}, 20) != 0 {
		t.Fatal("pet transferred damage")
	}
}

func TestCompanionPursuit(t *testing.T) {
	e, c, o := pair(t)
	p := testServitor()
	c.Companion = p
	o.Actor.Position.X = 400
	e.companions()
	if p.Position.X <= 70 || p.Position.X > 170 || o.HP != 100 || e.used[c.id] {
		t.Fatal(p.Position)
	}
	c.Escape.Fleeing = true
	e.companions()
	if p.Position.X != 70 || p.Target != 0 {
		t.Fatal(p.Position, p.Target)
	}
}

func TestCompanionGuard(t *testing.T) {
	e, c, g := pair(t)
	g.id = -1
	c.BaseClass = 14
	g.Attack = 40
	c.Companion = testServitor()
	p := c.Companion
	p.Target, p.PetHate = -1, 20
	if !e.holdStrike(c, g, 20) || e.holdStrike(c, g, 19) || !e.guardAgainstPet(g, c) || p.HP != 60 || c.HP != 100 {
		t.Fatal(p, c.HP)
	}
	p.HP = 1
	e.at += 1000
	if !e.guardAgainstPet(g, c) || c.Companion != nil {
		t.Fatal("dead pet")
	}
}

func TestBabyFeedAndHeal(t *testing.T) {
	e, c, _ := pair(t)
	c.HP = 15
	p := testServitor()
	c.Companion = p
	p.Life, p.Next, p.CheckHeal = 0, 10000, 1000
	p.Stats.NPCID = 12780
	p.Stats.MaxFeed, p.Stats.FeedNormal, p.Feed = 200, 10, 115
	p.Food = map[int]int{7582: 1, 2515: 1}
	p.Stats.CastSpd = 333
	p.MP = 40
	p.Tricks[1] = Skill{ID: 4718, Power: 37, Cost: 33, CastMS: 4000, ReuseMS: 8000}
	e.world.SpellSeed = 1
	if !e.baby(c, p) || p.MP != 7 || c.HP != 15 {
		t.Fatal(p)
	}
	e.at = 5000
	if !e.baby(c, p) || c.HP != 52 {
		t.Fatal(c.HP)
	}
	e.at = 10000
	e.upkeep()
	if p.Feed != 200 || p.Food[7582] != 0 || p.Food[2515] != 1 {
		t.Fatal(p)
	}
	p.Feed = 0
	e.at = 79999
	e.upkeep()
	if c.Companion == nil {
		t.Fatal("early starvation")
	}
	e.at = 80000
	e.upkeep()
	if c.Companion != nil {
		t.Fatal("still active")
	}
}

func TestSummonPriorityAndInterrupt(t *testing.T) {
	w, c, _ := duel()
	for _, id := range []int{1276, 1331, 1111} {
		c.Calls = append(c.Calls, call{Spell: Skill{ID: id, Kind: "servitor", Cost: 70, CastMS: 2000, ReuseMS: 20000}, Stats: testServitor().Stats, Life: 10000, Idle: 500, Active: 1000})
	}
	turn(t, &w, 1000)
	if c.Casting == nil || c.Casting.Skill.ID != 1331 || c.MP != 30 {
		t.Fatal(c.Casting, c.MP)
	}
	c.Effects = []Status{active(1, 1)}
	c.Effects[0].Skill.Effect = "silence"
	c.Effects[0].Until = 5000
	turn(t, &w, 3000)
	if c.Companion != nil || c.Casting != nil {
		t.Fatal("interrupted cast landed")
	}
	turn(t, &w, 6000)
	if c.Casting != nil {
		t.Fatal("cast without MP")
	}
}
