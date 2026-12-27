package siegepreview

import (
	"encoding/json"
	"os"
	"testing"
)

func corpseFixture(t *testing.T) (*encounter, *combatant, *combatant) {
	e, c, o := pair(t)
	delete(e.byID, o.id)
	o.id = -42
	e.byID[o.id] = o
	o.NPCType = "Monster"
	o.Actor.Alive = false
	o.HP = 0
	o.Actor.DeadAt = 900
	c.BaseClass = 13
	c.Remembered, c.RememberedAt = o.id, 800
	for _, id := range []int{1154, 1334, 1129} {
		c.Calls = append(c.Calls, call{Spell: Skill{ID: id, Level: 1, Kind: "corpse", Range: 40, Cost: 60, CastMS: 1500, ReuseMS: 20000}, Stats: testServitor().Stats, Life: 1200000, Idle: 500, Active: 1000})
	}
	return e, c, o
}
func TestOriginalNecromancy(t *testing.T) {
	f, err := os.Open("testdata/necromancy.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := range 96 {
		var v struct {
			ID, Level, Mastery, Slots        int
			Age, Power, Buff                 int64
			Current, Dead, Attackable, Found bool
		}
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		e, c, o := corpseFixture(t)
		e.at = 20000
		c.Training = &Training{Known: map[int]int{143: v.Mastery}}
		c.RememberedAt = e.at - v.Age
		o.Actor.DeadAt = e.at - 100
		if !v.Attackable {
			o.NPCType = "Guard"
		}
		o.Actor.Alive = !v.Dead
		if v.Current {
			c.Focus, c.FocusUntil = o.id, e.at+1
		}
		if e.necromancy(c) != v.Found || c.slots() != v.Slots {
			t.Fatal(i, v)
		}
		e, c, o = pair(t)
		o.HP, o.MaxHP, o.MDef = 5000, 5000, 91
		c.HP, c.MaxHP = 10, 5000
		e.world.SpellSeed = 1972
		e.fireCubic(c, o, Cubic{ID: v.ID, Level: v.Level, Power: 1})
		switch v.ID {
		case 1, 2:
			if 5000-o.HP != v.Power {
				t.Fatal(i, v, o.HP)
			}
		case 3:
			if c.HP-10 != v.Power {
				t.Fatal(i, v, c.HP)
			}
		default:
			if len(o.Effects) != 1 || o.Effects[0].Until != e.at+v.Buff {
				t.Fatal(i, v, o.Effects, e.events)
			}
			if v.ID == 7 && o.Effects[0].Skill.Power != v.Power {
				t.Fatal(i, v)
			}
		}
	}
}
func TestCorpseClaim(t *testing.T) {
	e, c, o := corpseFixture(t)
	if !e.necromancy(c) || c.Casting.Skill.ID != 1334 || c.MP != 40 {
		t.Fatal(c.Casting)
	}
	other := *c
	clone := *c.Fighter
	other.Fighter = &clone
	other.id = 9
	e.all = append(e.all, &other)
	e.at = 2500
	e.magic()
	if c.Companion == nil || c.Companion.Position != o.Actor.Position || !o.Consumed || other.Companion != nil || other.Casting != nil {
		t.Fatal(c.Companion, o.Consumed, other.Companion)
	}
	for i := range 5 {
		e, c, o = corpseFixture(t)
		e.necromancy(c)
		switch i {
		case 0:
			o.Actor.DeadAt++
		case 1:
			o.Actor.Alive = true
		case 2:
			o.Actor.Position.X += 100
		case 3:
			o.CorpseMS = 1600
		case 4:
			c.Effects = []Status{{Skill: Skill{Effect: "silence"}, Until: 5000}}
		}
		e.at = 2500
		e.magic()
		if c.Companion != nil || o.Consumed || c.Casting != nil {
			t.Fatal(i)
		}
	}
}
func TestCubicTimers(t *testing.T) {
	e, c, o := pair(t)
	c.HP = 1
	c.Focus = o.id
	c.Cubics = []Cubic{{ID: 3, Next: 1000, Period: 13000, Expires: 2000}, {ID: 7, Next: 1000, Period: 30000, Chance: 100, Expires: 2000, Level: 1}}
	o.HP, o.MaxHP = 5000, 5000
	e.cubicActions()
	if c.HP != 100 || e.used[c.id] || len(o.Effects) != 1 {
		t.Fatal(c.HP, e.events)
	}
	e.at = 16000
	e.cubicActions()
	e.periodic()
	e.periodic()
	if len(c.Cubics) > 0 || o.HP != 5000-15*77 {
		t.Fatal(o.HP)
	}
}
func TestServitorSkills(t *testing.T) {
	e, c, o := pair(t)
	p := testServitor()
	p.Stats.MAtk = 100
	p.MP = 20
	p.Actions = servitorActions(1277, nil, actionBook(nil))
	p.Target = o.id
	c.Companion = p
	if !e.special(c, o, p) || p.MP != 2 || p.Casting.Skill.ID != 4137 {
		t.Fatal(p)
	}
	e.at = 5000
	if !e.special(c, o, p) || o.HP >= 100 || e.used[c.id] || p.Casting != nil || e.special(c, o, p) {
		t.Fatal(p, o.HP)
	}
	p.Actions = []Skill{{ID: 4707, Power: 50, HP: 90, Range: 600, CastMS: 2000}}
	c.HP = 20
	p.HP = 90
	if e.special(c, o, p) {
		t.Fatal("lethal sacrifice")
	}
	p.HP = 100
	if !e.special(c, o, p) || p.HP != 10 {
		t.Fatal(p)
	}
	e.at = 7000
	e.special(c, o, p)
	if c.HP != 70 {
		t.Fatal(c.HP)
	}
}
func TestCubicSlotsAndDrain(t *testing.T) {
	e, c, o := pair(t)
	c.Training = &Training{Known: map[int]int{143: 1}}
	for _, id := range []int{1, 2, 1, 3} {
		s := Skill{ID: 1000 + id, Level: 1, Kind: "cubic"}
		c.Calls = append(c.Calls, call{Spell: s, Stats: companionStats{NPCID: id}, Life: 900000, Active: 10000})
		e.addCubic(c, s)
	}
	if len(c.Cubics) != 2 || c.Cubics[0].ID != 1 || c.Cubics[1].ID != 3 {
		t.Fatal(c.Cubics)
	}
	c.HP, o.CP, o.MDef = 10, 100, 91
	e.fireCubic(c, o, Cubic{ID: 2, Level: 1, Power: 1})
	if c.HP != 21 || o.HP != 100 || o.CP != 71 {
		t.Fatal(c.HP, o.Vitals)
	}
}
func TestServitorShieldAndShade(t *testing.T) {
	e, c, o := pair(t)
	o.id = -42
	o.Attack = 40
	p := testServitor()
	c.Companion = p
	p.MP, p.Target, p.PetHate = 20, o.id, 100
	p.Actions = servitorActions(1276, nil, actionBook(nil))
	if !e.special(c, o, p) || p.MP != 8 {
		t.Fatal(p)
	}
	e.at += 1800
	e.special(c, o, p)
	if !e.guardAgainstPet(o, c) || o.HP != 92 || p.HP != 68 {
		t.Fatal(p.HP, o.HP)
	}
	e.auxEffect(c, o, Skill{ID: 4705, Level: 1, Effect: "curse_of_shade", Kind: "debuff", Factor: .94, Duration: 30000}, 10)
	if o.pDef() != .94 || o.mDef() != 95 {
		t.Fatal(o.pDef(), o.mDef())
	}
}

func TestNecromancerWithoutCorpse(t *testing.T) {
	e, c, o := pair(t)
	c.BaseClass = 13
	c.HP = 50
	s := bolt()
	s.ID = 1148
	c.Skills = []Skill{s}
	if e.necromancy(c) || e.attackSkill(c, o) {
		t.Fatal("missing corpse or bone")
	}
	c.CursedBones = 1
	if !e.attackSkill(c, o) || c.CursedBones != 0 {
		t.Fatal(c.Casting, c.CursedBones)
	}
	c.Casting = nil
	s.ID, s.Power = 1234, 10
	e.land(c, o, s, Charge{})
	if c.HP <= 50 || o.HP >= 100 {
		t.Fatal(c.HP, o.HP)
	}
	e.status(c, o, Skill{ID: 1263, Kind: "debuff", Effect: "curse_gloom", Factor: .77, Duration: 120000})
	if o.mDef() != 77 {
		t.Fatal(o.mDef())
	}
}

func TestCorpseBurst(t *testing.T) {
	e, c, o := corpseFixture(t)
	_, _, r := pair(t)
	e.all = append(e.all, r)
	p := testServitor()
	p.Stats.MAtk = 100
	p.Actions = []Skill{{ID: 4138, Power: 9, Range: 900, CastMS: 4000}}
	c.Companion = p
	if !e.special(c, r, p) {
		t.Fatal("burst not selected")
	}
	e.at += 4000
	e.special(c, r, p)
	if !o.Consumed || r.HP >= 100 || c.HP != 100 {
		t.Fatal(o.Consumed, r.HP, c.HP)
	}
}
