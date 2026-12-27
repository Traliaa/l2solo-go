//go:build siegepreview

package interlude

import (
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
	counts := map[string]int{}
	specials := 0
	for i := int64(1); i <= 40; i++ {
		r, err := w.Step(0, 1+i*1000, terrain)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range r.Combat {
			counts[ev.Action]++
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
	if specials == 0 {
		t.Fatal("no dagger attacks")
	}
	for _, key := range []string{"magic", "shot", "cast", "buff", "skill_hit", "block", "miss", "physical_crit"} {
		if counts[key] == 0 {
			t.Fatal(key)
		}
	}
}
