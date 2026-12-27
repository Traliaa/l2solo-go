package siegepreview

import (
	"encoding/json"
	"math"
	"testing"
)

func TestEpicJewels(t *testing.T) {
	_, c, _ := pair(t)
	c.Bag = &RaidBag{Equipped: []int{6660, 6660, 6662}, Items: map[int]int{6658: 1}}
	c.Physical = &Physical{Accuracy: 75, Critical: 1000, CritDamageMul: 1}
	p := c.profile()
	if p.Accuracy != 78 || p.CritDamageMul != 1.15 || c.vulnerability("poison") != .24 || c.vulnerability("root") != .6 || c.Physical.Accuracy != 75 {
		t.Fatal(p, c.jewels())
	}
	h := strike{a: p, defence: 70, attack: 100}
	hit := h.resolve(func() float64 { return 0 })
	if !hit.critical || hit.damage != 230 {
		t.Fatal(hit)
	}
	c.Bag.Equipped = []int{6658, 6660}
	if math.Abs(c.profile().CritDamageMul-1.3225) > 1e-9 || math.Abs(c.castTime(Skill{CastMS: 1040}, Charge{})-1000) > 1e-9 {
		t.Fatal(c.profile())
	}
	c.Bag.Equipped = nil
	if c.profile().Accuracy != 75 || c.vulnerability("poison") != 1 {
		t.Fatal("passive survived unequip")
	}
}

func TestEpicControl(t *testing.T) {
	e, c, o := pair(t)
	o.Bag = &RaidBag{Equipped: []int{6656, 6659}}
	o.Resist = map[string]float64{"stun": .5}
	if math.Abs(o.vulnerability("stun")-.06) > 1e-9 || o.vulnerability("paralyze") != 1 {
		t.Fatal("resistance family")
	}
	stun := Skill{ID: 100, Kind: "control", Effect: "stun", BaseChance: 80, Range: 600, Duration: 3000}
	root := Skill{ID: 101, Kind: "control", Effect: "root", BaseChance: 70, Range: 600, Duration: 3000}
	c.Skills = []Skill{stun, root}
	e.world.SpellSeed = 0
	if e.lands(c, o, stun, Charge{}) {
		t.Fatal("stun landed")
	}
	if !e.hostileSkill(c) || c.Casting.Skill.ID != root.ID || c.Skills[0].ID != stun.ID {
		t.Fatal("control choice", c.Casting)
	}
	o.Bag.Equipped = nil
	e.world.SpellSeed = 0
	if !e.lands(c, o, stun, Charge{}) {
		t.Fatal("same roll without earrings")
	}
}

func TestEpicLifeSteal(t *testing.T) {
	e, c, o := pair(t)
	c.Bag = &RaidBag{Equipped: []int{6656, 6659, 6659}}
	c.HP = 40
	o.CP = 50
	e.melee(blow{c, o, 100})
	if c.HP != 44 || o.HP != 50 {
		t.Fatal(c.HP, o.HP)
	}
	c.Effects = []Status{active(1268, 4), active(310, 1)}
	if c.lifeSteal() != 25 {
		t.Fatal(c.lifeSteal())
	}
	c.Weapon.Kind = "Weapon.Bow"
	e.melee(blow{c, o, 20})
	if c.HP != 44 {
		t.Fatal("bow drained")
	}
	c.Weapon.Kind = "Weapon.Sword"
	e.melee(blow{c, o, 1000})
	if c.HP != 51 {
		t.Fatal("overkill", c.HP)
	}
}

func TestEpicHealing(t *testing.T) {
	w, tr := raidScene()
	e := calendarStep(t, &w, tr, 1000)
	tank, healer := e.byID[7], e.byID[8]
	tank.Bag.Equipped = append(tank.Bag.Equipped, 6661, 6661)
	tank.HP = 100
	if !e.support(healer) || tank.HP != 312 || tank.lifeSteal() != 0 {
		t.Fatal(tank.HP)
	}
	if tank.vulnerability("bleed") != .6 {
		t.Fatal("bleed")
	}
	boss := e.byID[-bossSlot(10001)]
	tank.Bag.Equipped = append(tank.Bag.Equipped, 6660)
	e.world.WildlifeSeed = 1000
	e.raidImpact(boss, tank, Skill{ID: 4182, Level: 2, Effect: "poison", Duration: 30000, BaseChance: 100, Radius: 200})
	if tank.has("poison") || !healer.has("poison") {
		t.Fatal("aura resistance")
	}
}

func TestEpicMeleeChoice(t *testing.T) {
	for _, worn := range []bool{false, true} {
		e, c, o := pair(t)
		c.member.Role = "dps"
		c.Attack = 100
		c.HP = 40
		c.Weapon.Kind = "Weapon.Sword"
		c.Skills = []Skill{{ID: 3, Kind: "damage", Physical: true, CastMS: 980, Range: 100, Power: 1}}
		if worn {
			c.Bag = &RaidBag{Equipped: []int{6659}}
		}
		o.id = -1
		o.side = "wild"
		o.HP = 500
		o.MaxHP = 500
		if used := e.attackSkill(c, o); used == worn {
			t.Fatal("attack choice", worn, used, c.meleeValue(o, 100))
		}
	}
}

func TestEpicPassiveSnapshot(t *testing.T) {
	w, a, _ := duel()
	a.Bag = &RaidBag{Equipped: []int{6657, 6656}}
	a.MP = 19
	e, err := w.encounter(1000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	c := e.byID[7]
	s := bolt()
	s.Cost = 20
	if !e.begin(c, e.byID[8], s) || a.MP != 0 || a.Reuse[s.ID] != 5500 || a.MaxHP != 545 || c.reflectRate() != 5 || c.modifier(1230) != .85 || c.magicAttack() != 108 {
		t.Fatal(c.MaxHP, a.MP, a.Reuse)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved World
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	u := saved.Squads[7].Units[7]
	if _, err = saved.encounter(2000, ground{}); err != nil || u.MaxHP != 545 {
		t.Fatal(err, u.MaxHP)
	}
	u.Bag = nil
	u.HP = 500
	if _, err = saved.encounter(3000, ground{}); err != nil || u.MaxHP != 100 || u.HP != 100 {
		t.Fatal(err, u.MaxHP, u.HP)
	}
}
