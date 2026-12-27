//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestEpicNavigationCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := fieldGludio(t, 1)
	g := tr.Bind(w.Layout, &w.Battle).(siegeTerrain)
	for _, pair := range [][2]point{
		{{144096, 23584, -2120}, {110828, 15934, -4376}},
		{{110828, 15934, -4376}, {114048, 20048, 928}},
		{{114048, 20048, 928}, {113773, 17303, 2952}},
		{{113773, 17303, 2952}, {118600, 16724, 5984}},
		{{118600, 16724, 5984}, {112624, 14032, 10072}},
		{{113100, 14500, 10077}, {115213, 16623, 10080}},
		{{73211, 118492, -3704}, {121642, 112445, -3848}},
		{{121642, 112445, -3848}, {131176, 114676, -3728}},
		{{131176, 114676, -3728}, {154695, 121097, -3752}},
		{{185708, 114298, -8221}, {181911, 114835, -7678}},
		{{185708, 114298, -8221}, {180600, 114200, -7704}},
		{{181911, 114835, -7678}, {180600, 114200, -7704}},
		{{179700, 113800, -7709}, {180600, 114200, -7704}},
		{{146396, -58696, -2968}, {147966, -55228, -2728}},
		{{169178, -116244, -2421}, {183664, -114944, -3336}},
		{{122881, 110792, -3722}, {121642, 112445, -3848}},
		{{204328, -111874, 70}, {213389, -115026, -1636}},
		{{114172, 16317, 2992}, {118600, 16724, 5984}},
		{{169178, -116244, -2421}, {146954, -67390, -3660}},
		{{146954, -67390, -3660}, {146396, -58696, -2968}},
		{{183664, -114944, -3336}, {169178, -116244, -2421}},
		{{146396, -58696, -2968}, {169178, -116244, -2421}},
		{{138262, -55695, -3184}, {146396, -58696, -2968}},
		{{183813, -115157, -3303}, {191296, -115472, -1584}},
		{{191296, -115472, -1584}, {189584, -108768, -1008}},
		{{189584, -108768, -1008}, {189862, -105154, -768}},
		{{191296, -115472, -1584}, {191456, -108448, -1016}},
		{{191456, -108448, -1016}, {189862, -105154, -768}},
		{{204328, -111874, 70}, {212852, -114842, -1632}},
	} {
		a, b := siegeCoords(pair[0]), siegeCoords(pair[1])
		path := g.QuestRoute(a, b, 120)
		if len(path) == 0 {
			t.Errorf("no route %v", pair)
			continue
		}
		for _, p := range path {
			if !g.Straight(a, p) {
				t.Fatal("wall", a, p)
			}
			a = p
		}
		if math.Abs(a.Z-b.Z) > 64 || math.Hypot(a.X-b.X, a.Y-b.Y) > 120 || !g.Sight(a, b, 0) {
			t.Errorf("wrong floor %v %v", a, b)
		}
	}
}

func TestEpicMarchCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, pass int
		from     sp.Point
	}{
		{12372, 4295, sp.Point{X: 144096, Y: 23584, Z: -2120}},
		{12211, 3865, sp.Point{X: 81296, Y: 149728, Z: -3464}},
		{12899, 7267, sp.Point{X: 183664, Y: -114944, Z: -3336}},
	} {

		w, _ := fieldGludio(t, 1)
		w.Guards = nil
		delete(w.Squads, 8)
		s := w.Squads[7]
		for _, u := range s.Units {
			u.Actor.OnField = false
		}
		for i := range 9 {
			m := &s.Clan.Members[i]
			m.Level = 78
			m.Healer = i == 1 || i == 3
			u := s.Units[m.ID]
			u.Actor.OnField = true
			u.Actor.Position = tc.from
			u.HP = 10000000
			u.MaxHP = u.HP
			u.MP = 10000
			u.MaxMP = u.MP
			u.Attack = 1000000
			u.Defence = 10000
			u.MDef = 10000
			u.Speed = 180
			u.Bag = &sp.RaidBag{Equipped: []int{18, 25, 32}, Items: map[int]int{tc.pass: 1}}
			u.Weapon = sp.Weapon{Rank: "none", Kind: "Weapon.Sword", Soulshot: 1}
			u.Shots = map[int]int{1835: 1000}
			if m.Tank {
				u.Skills = []sp.Skill{{ID: 28, Kind: "taunt", Physical: true, Cost: 20, Range: 400, CastMS: 1000}}
			}
			if m.Healer {
				u.Heal = 1000000
				u.SupportRange = 1000
				u.Skills = []sp.Skill{{ID: 1040, Kind: "buff", Effect: "shield", Range: 400, Factor: 1.1, Duration: 60000}, {ID: 1068, Kind: "buff", Effect: "might", Range: 400, Factor: 1.1, Duration: 60000}}
			}
		}
		plan := &sp.RaidPlan{Boss: tc.id}
		w.Raids = map[int64]*sp.RaidPlan{7: plan}
		u := s.Units[701]
		for i := range 9 {
			v := s.Units[s.Clan.Members[i].ID]
			v.Speed = 300
			if i > 0 {
				switch tc.id {
				case 12372:
					v.Actor.Position = sp.Point{X: 112624, Y: 14032, Z: 10072}
				case 12211:
					v.Actor.Position = sp.Point{X: 154695, Y: 121097, Z: -3752}
				}
			}
		}
		delete(u.Bag.Items, tc.pass)
		if tc.id != 12899 {
			u.Speed = 700
			u.PetPlan = &sp.PetPlan{Done: true, Adena: 2000000, Items: map[int]int{736: 50}}
			if tc.id == 12372 {
				u.Bag.Items[1831] = 5
				u.Bag.Items[1061] = 1
			}
		}
		stage := ""
		stuck := 0
		for i := 0; i < 7500 && plan.Stage != "fight" && plan.Stage != "won"; i++ {
			at := w.At + 1000
			if plan.Stage == "awakening" && plan.Next > at {
				at = plan.Next
			}
			prev := u.Actor.Position
			if _, err := w.Step(0, at, tr); err != nil {
				t.Fatal(err)
			}

			if stage != plan.Stage {
				stage = plan.Stage
				t.Log(tc.id, i, stage, u.Actor.Position)
			}
			if u.Actor.Position == prev && stage != "awakening" && u.LastStrike != at && u.Casting == nil {
				stuck++
			} else {
				stuck = 0
			}
			if stuck >= 35 || plan.Stage == "failed" {
				break
			}
		}
		if plan.Stage != "fight" && plan.Stage != "won" || u.Bag.Items[tc.pass] != 0 || tc.id == 12899 && plan.Passage != 2 {
			t.Errorf("boss %d stage %s reason %s at %v quest %+v", tc.id, plan.Stage, plan.Review.Reason, u.Actor.Position, u.Bag.Access[tc.id])
		}
	}
}
