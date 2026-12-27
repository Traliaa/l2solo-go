//go:build siegepreview

package interlude

import (
	"math"
	"os"
	"testing"

	sp "l2solo/internal/siegepreview"
)

func TestSiegeGludioTraining(t *testing.T) {
	w, g := fieldGludio(t, 1)
	a, err := sp.ReadAcademy(os.DirFS(os.Getenv("SIEGE_DATA")))
	if err != nil {
		t.Fatal(err)
	}
	terrain := sp.TrainingTerrain{Terrain: g, Academy: a}
	classes := []int{12, 16, 5, 17, 40, 9, 21, 27, 13}
	roles := []string{"mage", "healer", "tank", "buffer", "mage", "archer", "buffer", "mage", "mage"}
	n := 0
	for _, s := range w.Squads {
		for i := range s.Clan.Members {
			m := &s.Clan.Members[i]
			m.Role = roles[i%9]
			m.Level = 65
			u := s.Units[m.ID]
			u.Training = &sp.Training{ClassID: classes[i%9], WeaponID: 79}
			switch i {
			case 4:
				m.Role = "fighter"
				u.Training.ClassID = 2
				u.Training.WeaponID = 2566
			case 7:
				m.Role = "fighter"
				u.Training.ClassID = 48
				u.Training.WeaponID = 264
			case 8:
				m.Role = "fighter"
				u.Training.ClassID = 3
				u.Training.WeaponID = 97
			}
			if i == 17 {
				m.Role = "dagger"
				u.Training.ClassID = 8
				u.Training.WeaponID = 229
			}
			if m.Role == "archer" {
				u.Training.WeaponID = 284
			}

			u.MaxMP = 1500
			u.MP = 1500

			u.Training.Armor = sp.Armor{PDef: 300, MDef: 200, Kind: "Armor.Chain"}
			if m.Tank {
				u.Training.Armor.ShieldID = 104
			}

			u.SeatedMPPerSecond = 12
			u.Shots = map[int]int{1465: 100, 2512: 100, 3950: 4}
			n++
		}
	}
	casts := map[int64]int{}
	counts := map[string]int{}
	specials := 0
	for i := int64(1); i <= 40; i++ {
		r, err := w.Step(0, 1+i*1000, terrain)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range r.Combat {
			counts[ev.Action]++
			if ev.Action == "cast" {
				casts[ev.Amount]++
			}
			if ev.Action == "cast" && (ev.Amount == 16 || ev.Amount == 30 || ev.Amount == 263) {
				specials++
			}
		}
	}
	for _, s := range w.Squads {
		for _, u := range s.Units {
			if len(u.Training.Known) == 0 {
				t.Fatal("no skills", u.Training.ClassID)
			}
			for _, skill := range u.Skills {
				if u.Training.Known[skill.ID] != skill.Level {
					t.Fatal("rank mismatch")
				}
			}
			for _, stock := range u.Shots {
				if stock < 0 {
					t.Fatal("negative stock")
				}
			}
		}
	}
	t.Log(n, counts, specials)
	if casts[1056] == 0 || casts[110] == 0 {
		t.Fatal(casts)
	}
	if specials == 0 {
		t.Fatal("no dagger attacks")
	}
	for _, key := range []string{"magic", "shot", "cast", "buff", "skill_hit", "block", "miss", "physical_crit", "interrupt", "pole_secondary", "kite", "focus", "combo", "dispel", "reflect", "self"} {
		if counts[key] == 0 {
			t.Fatal(key)
		}
	}
}

func TestSiegeGludioFlank(t *testing.T) {
	w, g := fieldGludio(t, 1)
	// An occupied defender keeps facing the tank while the rogue circles.
	w.Guards = nil
	for _, s := range w.Squads {
		for id, u := range s.Units {
			if id != 701 && id != 703 && id != 801 {
				u.Actor.OnField = false
			}
			u.ReadyAt = 10000
		}
	}
	rogue := w.Squads[7].Units[701]
	w.Squads[7].Clan.Members[0].Role = "dagger"
	rogue.Weapon.Kind = "Weapon.Knife"
	rogue.MaxMP = 300
	rogue.ReadyAt = 0
	rogue.Skills = []sp.Skill{{ID: 30, Kind: "damage", Physical: true, Range: 40, Cost: 53, Power: 1107, CastMS: 1080, ReuseMS: 11000}}
	defender := w.Squads[8].Units[801]
	defender.Actor.Position.Y = 113430
	defender.Oriented = true
	defender.Heading = math.Pi / 2
	defender.Focus = 703
	defender.FocusUntil = 10000
	var moves, hits int
	for i := int64(1); i <= 12; i++ {
		report, err := w.Step(0, 1+500*i, g)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range report.Combat {
			if event.Actor != 701 {
				continue
			}
			switch event.Action {
			case "flank":
				moves++
			case "skill_hit":
				hits++
			}
		}
	}
	if moves == 0 || hits != 1 || rogue.Actor.Position.Y >= defender.Actor.Position.Y {
		t.Fatal(moves, hits, rogue.Actor.Position)
	}
	t.Log(moves, hits)
}

func TestSiegeGludioEscape(t *testing.T) {
	w, g := fieldGludio(t, 1)
	w.Guards = nil
	for _, s := range w.Squads {
		for id, u := range s.Units {
			if id != 701 && id != 801 {
				u.Actor.OnField = false
			}
		}
	}
	actor := w.Squads[7].Units[701]
	foe := w.Squads[8].Units[801]
	actor.Temperament = &sp.Temperament{Caution: 1}
	actor.HP = 500
	foe.Focus = 701
	foe.FocusUntil = 10000
	foe.ReadyAt = 12000
	pos := actor.Actor.Position
	for i := int64(1); i <= 3; i++ {
		report, err := w.Step(0, 1+i*1000, g)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range report.Combat {
			if event.Actor == 701 && event.Action != "escape" {
				t.Fatal("unexpected action", event)
			}
		}
	}
	if !actor.Escape.Fleeing || actor.Actor.Position.Y <= pos.Y {
		t.Fatal(actor.Escape, actor.Actor.Position)
	}
	t.Log(pos, actor.Actor.Position)
}
