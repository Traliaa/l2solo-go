package siegepreview

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"

	p "l2solo/internal/bots/population"
)

func TestMagicPolicy(t *testing.T) {
	data, err := os.ReadFile("testdata/magic.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(rows) != 144 {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		var v struct {
			AttackerLevel, TargetLevel         int
			MagicLevel, ResistModifier, Chance float64

			Role                     string
			Base                     int
			PVP, Can, Might, Empower bool
			MP                       int64
			Reserve                  float64
		}
		if err := json.Unmarshal(row, &v); err != nil {
			t.Fatal(err)
		}
		c := &combatant{Fighter: soldier(1), member: p.SiegeMember{Role: v.Role}}
		c.MaxMP = 100
		c.MP = v.MP
		c.BaseClass = v.Base
		if got := effectChance(Skill{Physical: !v.PVP, BaseChance: 80, MagicLevel: v.MagicLevel}, 600, 350, v.AttackerLevel, v.TargetLevel, v.ResistModifier); math.Abs(got-v.Chance) > 1e-8 {
			t.Fatal(i, got, v.Chance)
		}
		e := encounter{}
		keep := reserve(c.role(), v.PVP)
		if keep != v.Reserve || c.ready(Skill{ID: 1, Cost: 10}, 0, keep) != v.Can || e.useful(c, Skill{Effect: "might"}) != v.Might || e.useful(c, Skill{Effect: "empower"}) != v.Empower {
			t.Fatal(i, v)
		}
	}
}
func duel() (World, *Fighter, *Fighter) {
	w := skirmish()
	for id, s := range w.Squads {
		s.Clan.Members[0].Role = "mage"
		u := s.Units[id]
		u.MP = 100
		u.MaxMP = 100
		u.MDef = 100
		u.MAtk = 100
		u.Attack = 0
	}
	return w, w.Squads[7].Units[7], w.Squads[8].Units[8]
}
func bolt() Skill {
	return Skill{ID: 1230, Level: 1, Kind: "damage", Power: 4, Cost: 15, CastMS: 1200, ReuseMS: 5000, Range: 100}
}
func TestSpellImpact(t *testing.T) {
	w, a, b := duel()
	a.Skills = []Skill{bolt()}
	b.CP = 6
	turn(t, &w, 1000)
	if a.MP != 85 || a.Casting == nil || b.HP != 100 {
		t.Fatal("start")
	}
	turn(t, &w, 2199)
	if b.HP != 100 {
		t.Fatal("early")
	}
	turn(t, &w, 2200)
	if b.CP != 0 || b.HP != 70 {
		t.Fatal(b)
	}
	turn(t, &w, 5999)
	if a.MP != 85 {
		t.Fatal("cooldown")
	}
	turn(t, &w, 6000)
	b.Actor.Position.X = 400
	turn(t, &w, 7200)
	if b.HP != 70 || a.MP != 70 || a.Casting != nil {
		t.Fatal("moved")
	}
}
func TestSilenceAndExpiry(t *testing.T) {
	w, a, b := duel()
	a.Skills = []Skill{{ID: 1064, Kind: "control", Effect: "silence", Duration: 3000, Cost: 10, Range: 100, CastMS: 300}}
	b.Skills = []Skill{bolt()}
	turn(t, &w, 1000)
	turn(t, &w, 1300)
	if b.Casting != nil || len(b.Effects) != 1 {
		t.Fatal("silence failed")
	}
	turn(t, &w, 4300)
	if len(b.Effects) > 0 || a.Casting != nil || a.HP != 100 {
		t.Fatal("claim or expiry")
	}
	turn(t, &w, 9000)
	if a.Casting == nil {
		t.Fatal("claim retained")
	}
}
func TestRechargeAndRegen(t *testing.T) {
	w, a, _ := duel()
	s := w.Squads[7]
	o := w.Battle.Orders[7]
	o.Parties[0] = append(o.Parties[0], 10, 11)
	w.Battle.Orders[7] = o
	for _, id := range []int64{10, 11} {
		u := soldier(75)
		u.MaxMP = 100
		u.MP = 19
		u.Attack = 0
		s.Units[id] = u
		s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Bot: true, Role: "mage", Healer: id == 11})
	}
	a.MP = 55
	a.Skills = []Skill{{ID: 1013, Kind: "recharge", Range: 200, Power: 49, Cost: 20, CastMS: 500}}
	turn(t, &w, 1000)
	if a.Casting != nil {
		t.Fatal("must keep more than 35%")
	}
	a.RegenPerSecond = 2
	turn(t, &w, 1250)
	turn(t, &w, 1500)
	if a.MP != 36 || a.Casting == nil || a.Casting.Target != 11 {
		t.Fatal(a)
	}
	turn(t, &w, 2000)
	if s.Units[11].MP != 68 || s.Units[10].MP != 19 {
		t.Fatal("wrong recipient")
	}
}
func TestAreaGuardAndProtectedTarget(t *testing.T) {
	w, a, b := duel()
	s := bolt()
	s.Radius = 100
	a.Skills = []Skill{s}
	turn(t, &w, 500)
	if a.Casting != nil {
		t.Fatal("PvP area damage")
	}
	b.Actor.OnField = false
	w.Guards = map[int64]*Guard{}
	for i := int64(1); i <= 3; i++ {
		u := soldier(80 + float64(i))
		u.MDef = 100
		u.Attack = 0
		w.Guards[i] = &Guard{Unit: *u}
	}
	w.Guards[3].Unit.Effects = []Status{{Skill: Skill{Effect: "sleep"}, Until: 2000}}
	turn(t, &w, 1000)
	if a.Casting != nil {
		t.Fatal("would wake guard")
	}
	turn(t, &w, 2000)
	turn(t, &w, 3200)
	for _, g := range w.Guards {
		if g.Unit.HP != 64 {
			t.Fatal(g.Unit.HP)
		}
	}
	if a.MP != 85 {
		t.Fatal("area cost")
	}
}
func TestBuffAndDebuff(t *testing.T) {
	w, a, b := duel()
	a.Skills = []Skill{{ID: 1059, Kind: "buff", Level: 1, Duration: 8000, Range: 100, Cost: 10, Effect: "empower", Factor: 4, CastMS: 100}, bolt()}
	b.Skills = []Skill{{ID: 1164, Kind: "debuff", Duration: 5000, Range: 100, Effect: "curse_weakness", Factor: .8, CastMS: 100}}
	turn(t, &w, 1000)
	turn(t, &w, 1100)
	if len(a.Effects) != 2 {
		t.Fatal(a.Effects)
	}
	turn(t, &w, 1200)
	turn(t, &w, 2400)
	if b.HP != 28 {
		t.Fatal("empower", b.HP)
	}
	turn(t, &w, 7100)
	if a.Casting == nil || a.Casting.Skill.ID != 1059 {
		t.Fatal("last quarter refresh")
	}
}
func TestTankAuraAndRoot(t *testing.T) {
	w, a, b := duel()
	b.Actor.OnField = false
	w.Squads[7].Clan.Members[0].Tank = true
	a.Skills = []Skill{{ID: 18, Kind: "taunt", Aura: true, Physical: true, Radius: 200, Cost: 50, CastMS: 100}}
	w.Guards = map[int64]*Guard{1: {Unit: *soldier(90)}, 2: {Unit: *soldier(95)}}
	for _, g := range w.Guards {
		g.Unit.Attack = 0
	}
	turn(t, &w, 1000)
	turn(t, &w, 1100)
	for _, g := range w.Guards {
		if g.Unit.Aggressor != 7 {
			t.Fatal("hate aura")
		}
	}
	a.Effects = []Status{{Skill: Skill{Effect: "root"}, Until: 5000}}
	a.Attack = 1
	a.Reach = 5
	turn(t, &w, 1200)
	if a.Actor.Position.X != 70 {
		t.Fatal("root bypass")
	}
}
