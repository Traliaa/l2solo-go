package siegepreview

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestTacticsParity(t *testing.T) {
	data, err := os.ReadFile("testdata/tactics.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(rows) != 100 {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		var v struct {
			Men, Damage, CancelAdd, Cap, Need, Previous, Next int
			Until                                             int64
			Chance, Gap                                       float64
		}
		if err := json.Unmarshal(row, &v); err != nil {
			t.Fatal(err)
		}
		var x Combo
		for j := 0; j <= (v.Damage+v.Men-v.CancelAdd)%10; j++ {
			x.gain(int64(j+1)*1000, v.Cap)
		}
		if x.Count != v.Previous {
			t.Fatal(i, x, v)
		}
		x.consume(v.Need)
		gap := segmentDistance(Point{X: 10}, Point{X: 150, Y: float64(v.CancelAdd)}, Point{X: float64(v.Men), Y: float64(v.Damage)})
		if x.Count != v.Next || x.Until != v.Until || math.Abs(gap-v.Gap) > 1e-9 || math.Abs(breakChance(int64(v.Damage), v.Men, float64(v.CancelAdd))-v.Chance) > 1e-9 {
			t.Fatal(i, x, v)
		}
	}
}

func TestSonicAndForce(t *testing.T) {
	for _, r := range []struct {
		weapon               string
		focus, spender, need int
	}{{"Weapon.Dual", 8, 261, 3}, {"Weapon.DualFist", 50, 284, 2}} {
		w, a, b := duel()
		w.Squads[7].Clan.Members[0].Role = "fighter"
		a.Weapon = Weapon{Kind: r.weapon, Rank: "b", Soulshot: 2}
		a.Shots = map[int]int{1465: 4}
		a.Attack = 10
		a.Skills = []Skill{{ID: r.focus, Kind: "focus", Level: 3, Physical: true, Cost: 5, CastMS: 500}, {ID: r.spender, Kind: "damage", Power: 600, Cost: 25, Physical: true, Range: 40, CastMS: 500}}
		b.CP = 0
		b.HP = 1000
		b.MaxHP = 1000
		for i := 0; i <= r.need; i++ {
			at := int64(1000 + i*1000)
			turn(t, &w, at)
			if a.Casting == nil || i < r.need && a.Casting.Skill.ID != r.focus || i == r.need && a.Casting.Skill.ID != r.spender {
				t.Fatal(i, a.Casting)
			}
			turn(t, &w, at+500)
		}
		want := int64(math.Round(20 * (.8 + .201*float64(r.need))))
		if a.Combo.Count != 0 || a.Combo.Until != 0 || a.MP != int64(75-5*r.need) || a.Shots[1465] != 2 || b.HP != 1000-want {
			t.Fatal(a.Combo, a.Shots, a.MP, b.HP)
		}
	}
}
func TestChargeGatesAndExpiry(t *testing.T) {
	w, a, _ := duel()
	w.Squads[7].Clan.Members[0].Role = "fighter"
	a.Weapon.Kind = "Weapon.Dual"
	a.Skills = []Skill{{ID: 8, Kind: "focus", Level: 3, Physical: true, Cost: 10}, {ID: 261, Kind: "damage", Power: 500, Cost: 80, Physical: true, Range: 40}}
	turn(t, &w, 1000)
	if a.Casting != nil {
		t.Fatal("not enough MP for all steps")
	}
	a.Attack = 10
	a.Combo = Combo{3, 2300}
	a.Skills[1].CastMS = 600
	turn(t, &w, 2000)
	if a.Casting == nil || a.Combo.Count != 3 {
		t.Fatal("early spend")
	}
	report := turn(t, &w, 2600)
	if a.Combo.Count != 0 {
		t.Fatal("not expired")
	}
	for _, ev := range report.Combat {
		if ev.Action == "combo" {
			t.Fatal("expired combo")
		}
	}
}
func TestPoleSwing(t *testing.T) {
	w, a, b := duel()
	b.Actor.OnField = false
	a.Weapon = Weapon{Kind: "Weapon.Pole", Rank: "b", Soulshot: 2}
	a.Attack = 20
	a.Reach = 66
	a.Actor.Position = Point{X: 10}
	a.Shots = map[int]int{1465: 6}
	w.Guards = map[int64]*Guard{}
	for i, x := range []float64{11, 12, 13, 14, 15, 16, 6, 100} {
		u := soldier(x)
		u.Attack = 0
		w.Guards[int64(i+1)] = &Guard{Unit: *u}
	}
	turn(t, &w, 1000)
	for i, hp := range []int64{60, 66, 71, 75, 100, 100, 100, 100} {
		if got := w.Guards[int64(i+1)].Unit.HP; got != hp {
			t.Fatal(i, got, hp)
		}
	}
	if a.Shots[1465] != 4 {
		t.Fatal(a.Shots)
	}
	a.PoleBonus = 5
	turn(t, &w, 2000)
	if w.Guards[6].Unit.HP == 100 || w.Guards[7].Unit.HP != 100 || a.Shots[1465] != 2 {
		t.Fatal("pole bonus or angle")
	}
}
func TestKiteAndHold(t *testing.T) {
	w, a, b := duel()
	w.Squads[7].Clan.Members[0].Role = "archer"
	w.Squads[8].Clan.Members[0].Role = "fighter"
	a.Weapon.Kind = "Weapon.Bow"
	a.Speed = 250
	b.Focus = 7
	b.FocusUntil = 10000
	turn(t, &w, 1001)
	if a.Retreat == nil || a.Actor.Position.X != -180 || a.KiteAfter != 4501 {
		t.Fatal(a.Footwork, a.Actor.Position)
	}
	turn(t, &w, 2001)
	if a.Actor.Position.X != -430 {
		t.Fatal(a.Actor.Position)
	}
	turn(t, &w, 3001)
	if a.Retreat != nil {
		t.Fatal("not finished")
	}
}
func TestFlankAssist(t *testing.T) {
	w, a, b := duel()
	w.Squads[7].Clan.Members[0].Role = "dagger"
	a.Weapon.Kind = "Weapon.Knife"
	a.Speed = 200
	s := bolt()
	s.ID = 30
	s.Physical = true
	s.Range = 40
	a.Skills = []Skill{s}
	b.Oriented = true
	b.Heading = math.Pi
	b.Focus = 11
	b.FocusUntil = 10000
	for i := int64(1); i <= 5 && a.Casting == nil; i++ {
		turn(t, &w, i*500)
	}
	if a.Casting == nil || a.Casting.Skill.ID != 30 || a.Actor.Position.X <= b.Actor.Position.X || a.MP != 85 {
		t.Fatal(a.Actor.Position, a.Casting)
	}
}
func TestInterruptOnlyMagic(t *testing.T) {
	for _, physical := range []bool{false, true} {
		w, a, b := duel()
		a.Attack = 150
		b.CP = 180
		b.Casting = &SpellCast{Skill: Skill{ID: 1230, Physical: physical}, Due: 3000, Target: 7}
		turn(t, &w, 1000)
		if (b.Casting != nil) != physical || b.HP != 100 {
			t.Fatal(physical, b.Casting)
		}
	}
}

func TestAreaComboSingleSpend(t *testing.T) {
	w, a, b := duel()
	w.Squads[7].Clan.Members[0].Role = "fighter"
	b.Actor.OnField = false
	a.Weapon = Weapon{Kind: "Weapon.DualFist", Rank: "b", Soulshot: 2}
	a.Shots = map[int]int{1465: 6}
	a.Combo = Combo{3, 9000}
	a.Attack = 10
	a.Skills = []Skill{{ID: 17, Kind: "damage", Power: 200, Cost: 20, Physical: true, Range: 40, Radius: 200, CastMS: 500}}
	w.Guards = map[int64]*Guard{}
	for i, x := range []float64{75, 90, 10} {
		u := soldier(x)
		u.Attack = 0
		w.Guards[int64(i+1)] = &Guard{Unit: *u}
	}
	turn(t, &w, 1000)
	turn(t, &w, 1500)
	if a.Combo.Count != 2 || a.Combo.Until != 9000 || a.Shots[1465] != 4 || a.MP != 80 {
		t.Fatal(a.Combo, a.Shots, a.MP)
	}
	if w.Guards[1].Unit.HP != 72 || w.Guards[2].Unit.HP != 72 || w.Guards[3].Unit.HP != 100 {
		t.Fatal("front arc or charge count")
	}
}

func TestConcentrationSurvivesHit(t *testing.T) {
	w, a, b := duel()
	a.Attack = 150
	b.CP = 180
	b.Casting = &SpellCast{Skill: bolt(), Due: 3000, Target: 7}
	b.Effects = []Status{{Skill: Skill{ID: 1078, Level: 6}, Until: 5000}}
	turn(t, &w, 1000)
	if b.Casting == nil || b.CP != 30 {
		t.Fatal("concentration")
	}
}
