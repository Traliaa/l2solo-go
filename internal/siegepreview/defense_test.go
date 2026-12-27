package siegepreview

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestDefenseReference(t *testing.T) {
	data, err := os.ReadFile("testdata/defense.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(rows) != 150 {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		var v struct {
			Target, Level                                         int
			Damage, Dealt, Reflected, Heal                        int64
			Aggression, Reflect, Absorb, Roll, Chance, HP, Escape float64
			Cancelled, Removed                                    bool
		}
		if err := json.Unmarshal(row, &v); err != nil {
			t.Fatal(err)
		}
		damage, r := reflectHit(v.Damage, v.Reflect, 250)
		hp, escape := (&Temperament{.7, .4, v.Aggression}).retreatPolicy()
		if damage != v.Dealt || r != v.Reflected || absorbHP(v.Absorb, damage, 81, 160) != v.Heal ||
			math.Abs(lethalChance(76, v.Target, 76)-v.Chance) > 1e-10 || math.Abs(hp-v.HP) > 1e-10 || math.Abs(escape-v.Escape) > 1e-10 ||
			(v.Roll*100 < (Skill{ID: 1056}).removeChance(v.Level)) != v.Cancelled ||
			(v.Roll*100 < (Skill{ID: 1351}).removeChance(v.Level)) != v.Removed {
			t.Fatal(i, v, damage, r, hp, escape)
		}
	}
}

func defensive(id, n int) Skill {
	s := Skill{ID: id, Level: n, Duration: 60000, Range: 600}
	defensiveSkill(&s)
	return s
}
func active(id, n int) Status { return Status{Skill: defensive(id, n), Until: 60000} }
func pair(t *testing.T) (*encounter, *combatant, *combatant) {
	w, _, _ := duel()
	e, err := w.encounter(1000, ground{})
	if err != nil {
		t.Fatal(err)
	}
	return e, e.byID[7], e.byID[8]
}

func TestMeleeRedirection(t *testing.T) {
	e, c, o := pair(t)
	c.HP = 70
	c.Effects = []Status{active(1268, 4), active(310, 1), active(86, 3)}
	o.Effects = []Status{active(1232, 3)}
	o.CP = 30
	e.melee(blow{c, o, 100})
	if o.HP != 50 || o.CP != 0 || c.HP != 58 || e.used[o.id] {
		t.Fatal(c.HP, o.HP, e.events)
	}
	c.Weapon.Kind = "Weapon.Bow"
	e.melee(blow{c, o, 10})
	if c.HP != 58 || o.HP != 40 {
		t.Fatal("bow")
	}
	c.Weapon.Kind = "Weapon.Knife"
	c.HP = 2
	e.melee(blow{c, o, 30})
	if c.HP != 0 || c.Actor.Alive || o.HP != 16 {
		t.Fatal("return before healing", c.HP, o.HP)
	}
}
func TestElementalChoiceAndBane(t *testing.T) {
	e, c, o := pair(t)
	o.Effects = []Status{active(1191, 3), active(1352, 1), active(1083, 4)}
	if math.Abs(o.modifier(1230)-.7*.7*1.3) > 1e-9 || o.modifier(1175) != .8 {
		t.Fatal(o.Effects)
	}
	fire, water := bolt(), bolt()
	water.ID = 1175
	c.Skills = []Skill{fire, water}
	if !e.attackSkill(c, o) || c.Casting.Skill.ID != 1175 {
		t.Fatal(c.Casting)
	}
	o.Effects = []Status{
		{Skill: Skill{Kind: "buff", ID: 1059, Level: 1}, Until: 5000},
		{Skill: Skill{Kind: "buff", ID: 1085, Level: 1, Undispellable: true}, Until: 5000},
		active(1086, 1), active(1083, 1)}
	bane := defensive(1351, 1)
	bane.BaseChance = 0
	e.dispel(c, o, bane, Charge{})
	if len(o.Effects) != 3 || o.Effects[0].Skill.ID != 1085 {
		t.Fatal(o.Effects)
	}
	cancel := defensive(1056, 1)
	cancel.BaseChance = 0
	e.dispel(c, o, cancel, Charge{})
	if len(o.Effects) != 2 || o.Effects[1].Skill.ID != 1083 {
		t.Fatal(o.Effects)
	}
}
func TestLethalVitals(t *testing.T) {
	for _, id := range []int{343, 344} {
		e, c, o := pair(t)
		c.member.Level = 76
		o.member.Level = 76
		o.CP = 50
		e.world.SpellSeed = 1972
		s := Skill{ID: id}
		o.LethalImmune = true
		e.skillHit(c, o, s, 5)
		if o.HP != 100 || o.CP != 45 {
			t.Fatal("immune")
		}
		o.LethalImmune = false
		e.skillHit(c, o, s, 10)
		if o.HP != 1 || o.CP != 1 || !o.Actor.Alive {
			t.Fatal(id, o.HP, o.CP, e.world.SpellSeed)
		}
		e.skillHit(c, o, s, 5)
		if o.Actor.Alive {
			t.Fatal("lethal cannot revive")
		}
	}
}
func TestClassProtection(t *testing.T) {
	for _, id := range []int{110, 111} {
		e, c, o := pair(t)
		c.HP = 25
		s := defensive(id, 2)
		s.Physical = true
		c.Skills = []Skill{s}
		o.Focus = c.id
		o.FocusUntil = 5000
		e.survive()
		if c.Casting == nil || c.Casting.Target != c.id {
			t.Fatal("defense")
		}
		e.magic()
		if id == 110 && (c.pDef() != c.Defence+3600 || c.mDef() != c.MDef+2700 || !c.rooted()) {
			t.Fatal("defense stats")
		}
		if id == 111 && c.defensiveProfile().Evasion != c.profile().Evasion+25 {
			t.Fatal("evasion")
		}
		e.at = 62000
		e.magic()
		if c.rooted() || c.pDef() != c.Defence || c.defensiveProfile().Evasion != c.profile().Evasion {
			t.Fatal("expiry")
		}
	}
}
func TestEscapeDecision(t *testing.T) {
	e, c, o := pair(t)
	c.HP = 10
	c.Temperament = &Temperament{1, 0, 0}
	o.Focus = c.id
	o.FocusUntil = 15000
	e.survive()
	if !c.Escape.Checked || !c.Escape.Fleeing || c.Actor.Position.X >= 70 {
		t.Fatal(c.Escape)
	}
	seed := e.world.SpellSeed
	clear(e.used)
	e.at += 1000
	e.survive()
	if e.world.SpellSeed != seed {
		t.Fatal("repeated critical roll")
	}
	clear(e.used)
	o.Actor.Position.X = 2500
	e.survive()
	if c.Escape.Checked || c.Escape.Fleeing {
		t.Fatal("still fleeing")
	}
}
