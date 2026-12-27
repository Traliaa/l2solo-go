package siegepreview

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestOriginalPhysical(t *testing.T) {
	raw, err := os.ReadFile("testdata/physical.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(rows) != 144 {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		var v struct {
			Dex, Skill, Shield     int
			Roll, Angle, Hit, Blow float64
			Miss, Critical         bool
			Damage                 int64
		}
		if err := json.Unmarshal(row, &v); err != nil {
			t.Fatal(err)
		}
		h := strike{a: Physical{STR: 40, DEX: v.Dex, Spread: 10, Critical: 235, CritDamageMul: 1.3, CritDamageAdd: 32, Accuracy: 90},
			d:      Physical{ShieldAngle: 120, ShieldRate: 22, ShieldDef: 130, DEX: v.Dex, Evasion: float64(60 + v.Dex)},
			attack: 620, defence: 430, angle: v.Angle, z: float64(v.Dex*5 - 160), bow: v.Dex == 39, night: v.Dex == 39, skill: Skill{ID: v.Skill, Physical: true}}
		if v.Skill != 0 {
			h.skill.Power = 240
		}
		if v.Roll < .5 {
			h.charge = Charge{Count: 1}
		}
		hit := hitChance(h.a.Accuracy, h.d.Evasion, h.angle, h.z, h.night)
		if math.Abs(hit-v.Hit) > 1e-9 || math.Abs(h.skill.landRate(v.Dex, h.angle)-v.Blow) > 1e-9 {
			t.Fatal(i, hit, v)
		}
		got := h.resolve(func() float64 { return v.Roll })
		if got.miss != v.Miss || got.critical != v.Critical || got.shield != (v.Shield == 1) || got.damage != v.Damage {
			t.Fatal(i, got, v)
		}
	}
}

func TestMasteryGearSwap(t *testing.T) {
	a := Academy{classes: map[int]classTemplate{8: {Base: attributes{Str: 40, Dex: 30}, Stats: equipmentStats{PDef: 100, MDef: 90}}}, shields: map[int]equipmentStats{18: {PDef: 47, Evasion: -8}}}
	if err := json.Unmarshal(masteryData, &a.passives); err != nil {
		t.Fatal(err)
	}
	if len(a.passives) != 25 {
		t.Fatal(len(a.passives))
	}
	for k := range a.passives {
		a.passiveIDs = append(a.passiveIDs, k)
	}
	u := soldier(1)
	u.BaseClass = 8
	u.Training = &Training{WeaponID: 1, Armor: Armor{Kind: "Armor.Chain", ShieldID: 18}, Known: map[int]int{137: 3, 193: 6, 198: 2, 209: 1, 153: 4, 316: 1, 232: 1}}
	u.Weapon = Weapon{Kind: "Weapon.Knife", Stats: equipmentStats{PAtk: 100, AtkSpd: 300, Crit: 100}}
	update := func() {
		if err := a.recalculate(u, 65); err != nil {
			t.Fatal(err)
		}
	}
	update()
	p, atk, def := *u.Physical, u.Attack, u.Defence
	update()
	if *u.Physical != p || u.Attack != atk || u.Defence != def || p.ShieldAngle != 360 || p.ShieldRate != 40 || p.CritDamageAdd != 384 || p.Critical != dexMod(30)*100*1.4 {
		t.Fatal(p)
	}
	u.Weapon.Kind = "Weapon.Bow"
	u.Training.Armor = Armor{Kind: "Armor.Fabric"}
	update()
	if u.Physical.ShieldRate != 0 || u.Physical.Evasion != p.Evasion+8 || math.Abs(atk-u.Attack-3.6) > 1e-8 || math.Abs(def-u.Defence-17.7) > 1e-8 {
		t.Fatal(u.Physical, u.Attack, u.Defence)
	}
}

func TestMissKeepsSoulshot(t *testing.T) {
	w, a, b := duel()
	a.Physical = &Physical{}
	b.Physical = &Physical{Evasion: 200}
	a.Attack = 10
	a.Weapon = Weapon{Rank: "c", Soulshot: 2}
	a.Shots = map[int]int{1464: 2}
	turn(t, &w, 1000)
	if a.Shots[1464] != 2 || a.ReadyAt <= 1000 || b.HP != 100 {
		t.Fatal(a.Shots, a.ReadyAt, b.HP)
	}
}

func TestBackstabRequiresRearTwice(t *testing.T) {
	w, a, b := duel()
	w.Squads[7].Clan.Members[0].Role = "dagger"
	a.Physical = &Physical{DEX: 30}
	a.Weapon = Weapon{Kind: "Weapon.Knife", Rank: "d", Soulshot: 1}
	a.Shots = map[int]int{1463: 2}
	s := bolt()
	s.ID = 30
	s.Physical = true
	a.Skills = []Skill{s}
	a.Actor.Position.X = 10
	b.Actor.Position.X = 20
	b.Oriented = true
	b.Heading = math.Pi
	turn(t, &w, 1000)
	if a.Casting != nil || a.MP != 100 {
		t.Fatal("front")
	}
	b.Heading = 0
	turn(t, &w, 2000)
	if a.Casting == nil || a.Shots[1463] != 1 {
		t.Fatal(a.Casting)
	}
	b.Heading = math.Pi
	turn(t, &w, 3200)
	if b.HP != 100 || a.Shots[1463] != 1 || a.Casting != nil {
		t.Fatal("turned during cast")
	}
}
