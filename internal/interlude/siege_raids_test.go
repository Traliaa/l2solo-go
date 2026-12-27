//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"os"
	"path/filepath"
	"testing"
)

func TestRegionalRaidCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	tr, err := OpenRegionalTerrain(os.DirFS(root), filepath.Join(root, "Geodata"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := fieldGludio(t, 1)
	w.Guards = nil
	for _, s := range w.Squads {
		for _, u := range s.Units {
			u.Actor.OnField = false
		}
	}
	s := w.Squads[7]
	pos, ok := tr.Nearest(10001, sp.Point{})
	if !ok {
		t.Fatal("missing Kutus")
	}
	pos, ok = tr.Bind(w.Layout, &w.Battle).(sp.FlightSurface).AirGround(pos)
	if !ok {
		t.Fatal("missing ground")
	}
	for i := range 9 {
		m := &s.Clan.Members[i]
		m.Level = 23
		m.Healer = i == 1 || i == 3
		m.Tank = i == 2
		u := s.Units[m.ID]
		u.Actor.OnField = true
		u.Actor.Position = pos
		u.MaxMP = 300
		u.Attack = 12000
		u.Weapon = sp.Weapon{Rank: "none", Kind: "Weapon.Sword", Soulshot: 1}
		u.Shots = map[int]int{1835: 1000}
		u.Bag = &sp.RaidBag{Equipped: []int{18, 25, 32}}
		if m.Tank {
			u.Skills = []sp.Skill{{ID: 28, Kind: "taunt", Physical: true, Cost: 20, Range: 400, CastMS: 1000}}
		}
		if m.Healer {
			u.Heal = 700
			u.SupportRange = 1000
			u.Skills = []sp.Skill{{ID: 1040, Kind: "buff", Effect: "shield", Range: 400, Factor: 1.1, Duration: 60000}, {ID: 1068, Kind: "buff", Effect: "might", Range: 400, Factor: 1.1, Duration: 60000}}
		}
	}
	w.Raids = map[int64]*sp.RaidPlan{7: {Boss: 10001}}
	for i := int64(1); i <= 40 && w.Raids[7].Stage != "won"; i++ {
		_, err := w.Step(0, 1+i*1000, tr)
		if err != nil {
			t.Fatal(err)
		}
	}
	if w.Raids[7].Stage != "won" {
		t.Fatal(w.Raids[7], pos, len(w.Guards))
	}
	t.Log(w.At, w.Raids[7])
	for i, id := range []int{12001, 12052, 12169, 12211, 12372, 12374, 12899} {
		w.Raids[7] = &sp.RaidPlan{Boss: id}
		if _, err := w.Step(0, w.At+1000, tr); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, g := range w.Guards {
			if g.Raid != nil && g.Raid.Boss == id {
				n++
			}
		}
		if n != []int{43, 20, 12, 1, 6, 5, 1}[i] {
			t.Error("missing encounter", id, n)
		}
		t.Log(id, n)
	}
	// Exercise live detection with actual terrain, keeping balance out of this fixture.
	var queen *sp.Guard
	for _, g := range w.Guards {
		if g.Post.Template == 12001 {
			queen = g
			break
		}
	}
	if queen == nil {
		t.Fatal("missing Queen Ant")
	}
	for i := range 9 {
		m := &s.Clan.Members[i]
		m.Level = 40
		u := s.Units[m.ID]
		u.Actor.Position = queen.Unit.Actor.Position
		u.MaxHP = 1000000
		u.HP = u.MaxHP
		u.MP = u.MaxMP
		u.Attack = 100000
		u.Defence = 10000
		u.MDef = 10000
		if m.Healer {
			u.Heal = 100000
		}
	}
	plan := &sp.RaidPlan{Boss: 12001, Calendar: &sp.EpicCalendar{}}
	w.Raids[7] = plan
	if _, err = w.Step(0, w.At+1000, tr); err != nil {
		t.Fatal(err)
	}
	if plan.Calendar.SeenAt != w.At || plan.Stage != "fight" {
		t.Fatal("epic activation", plan.Stage, plan.Review, plan.Calendar)
	}
	t.Log("Queen Ant sighted", plan.Calendar.Scout, plan.Calendar.SeenAt)
	// Check access quest placement independently of long-distance pathfinding.
	for _, v := range []struct {
		boss  int
		start sp.Point
		prey  int64
	}{
		{12372, sp.Point{X: 144096, Y: 23584, Z: -2120}, 657},
		{12211, sp.Point{X: 81296, Y: 149728, Z: -3464}, 679},
		{12899, sp.Point{X: 183664, Y: -114944, Z: -3336}, 1274},
	} {
		plan = &sp.RaidPlan{Boss: v.boss}
		w.Raids[7] = plan
		for i := range 9 {
			m := &s.Clan.Members[i]
			m.Level = 78
			u := s.Units[m.ID]
			u.Actor.Position = v.start
			u.Casting = nil
			u.Attack = 1000000
			u.HP = u.MaxHP
			u.MP = u.MaxMP
			if m.Healer {
				u.Heal = 1000000
			}
		}
		for n := range 4 {
			if v.boss == 12899 && n == 2 {
				for i := range 9 {
					s.Units[s.Clan.Members[i].ID].Actor.Position = sp.Point{X: 146396, Y: -58696, Z: -2968}
				}
			}
			if _, err = w.Step(0, w.At+1000, tr); err != nil {
				t.Fatal(err)
			}
		}
		found := false
		for _, g := range w.Guards {
			if g.Post.Template == v.prey && g.Unit.Actor.Alive {
				found = true
			}
		}
		if !found {
			u := s.Units[s.Clan.Members[0].ID]
			t.Errorf("access %d %s %s %+v %+v", v.boss, plan.Stage, plan.Review.Reason, u.Bag.Access[v.boss], u.Actor.Position)
		}
	}
}
