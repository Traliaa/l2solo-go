//go:build siegepreview

package interlude

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	sp "l2solo/internal/siegepreview"
)

func magicGludio(t *testing.T, start int64) (sp.World, sp.Terrain) {
	t.Helper()
	w, g := fieldGludio(t, start)
	file, err := os.Open(filepath.Join(os.Getenv("SIEGE_DATA"), "Skills", "Active", "active.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	book, err := sp.ReadSkills(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = book.Learned([2]int{1230, 9999}); err == nil {
		t.Fatal("invalid level")
	}
	for _, s := range w.Squads {
		for i := range s.Clan.Members {
			m := &s.Clan.Members[i]
			m.Level = 65
			u := s.Units[m.ID]
			u.MaxMP = 300
			u.MAtk = 600
			u.MDef = 350
			u.RegenPerSecond = 2
			var ids []int
			switch i % 9 {
			case 0:
				m.Role = "mage"
				ids = []int{1181, 1230}
			case 1:
				m.Role = "healer"
				u.MP = 36
			case 2:
				m.Role = "tank"
				u.Shield = true
				ids = []int{18, 92}
			case 3:
				m.Role = "buffer"
				u.BaseClass = 17
				ids = []int{1013, 1059}
			case 4:
				m.Role = "mage"
				ids = []int{1064, 1239}
			case 5:
				m.Role = "archer"
			case 6:
				m.Role = "buffer"
				u.BaseClass = 21
				ids = []int{264}
			case 7:
				m.Role = "mage"
				ids = []int{1164, 1175}
			case 8:
				m.Role = "mage"
				ids = []int{1069, 1230}
			}
			for _, id := range ids {
				skills, err := book.Learned([2]int{id, 1})
				if err != nil {
					t.Fatal(id, err)
				}
				u.Skills = append(u.Skills, skills...)
			}
		}
	}
	return w, g
}

func TestSiegeGludioMagic(t *testing.T) {
	w, g := magicGludio(t, 1)
	counts := map[string]int{}
	for i := int64(1); i <= 16; i++ {
		report, err := w.Step(0, 1+i*1000, g)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range report.Combat {
			counts[event.Action]++
			if event.Action == "magic" && event.Actor/100 == event.Target/100 {
				t.Fatal("friendly magic", event)
			}
		}
		for _, s := range w.Squads {
			for _, u := range s.Units {
				if u.MP < 0 || u.MP > u.MaxMP {
					t.Fatal("MP", u.MP)
				}
			}
		}
	}
	t.Log(counts)
	for _, key := range []string{"control", "buff", "debuff", "magic", "recharge"} {
		if counts[key] == 0 {
			t.Fatal("missing", key)
		}
	}
}

func TestSiegeGludioSpellReconnect(t *testing.T) {
	t.Run("under_fire", func(t *testing.T) { checkSpellReload(t, true) })
	t.Run("uninterrupted", func(t *testing.T) { checkSpellReload(t, false) })
}
func checkSpellReload(t *testing.T, underFire bool) {
	dsn := os.Getenv("TEST_SIEGE_DB")
	if dsn == "" {
		t.Skip("requires disposable database")
	}
	start := time.Now().UnixMilli()
	k := sp.Key{Castle: 1, Start: start}
	w, g := magicGludio(t, start)
	// Keep a quiet casting window in one case. The other uses the full garrison.
	if !underFire {
		for _, u := range w.Squads[8].Units {
			u.ReadyAt = start + 6000
		}
		for _, guard := range w.Guards {
			guard.Unit.ReadyAt = start + 6000
		}
	}
	mage := w.Squads[7].Units[701]
	mage.Weapon = sp.Weapon{Kind: "Weapon.Sword", Rank: "b", Spiritshot: 2}
	mage.Shots = map[int]int{3950: 4}
	open := func() *sql.DB {
		pool, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pool.Close() })
		return pool
	}
	ctx := t.Context()
	a := open()
	if _, err := a.ExecContext(ctx, sp.Schema); err != nil {
		t.Fatal(err)
	}
	if err := sp.Create(ctx, a, w); err != nil {
		t.Fatal(err)
	}
	saved, first, err := sp.Tick(ctx, a, k, 0, 0, start+1000, g)
	if err != nil {
		t.Fatal(err)
	}
	u := saved.Squads[7].Units[701]
	interrupted := false
	for _, event := range first.Combat {
		if event.Action == "interrupt" && event.Target == 701 && event.Amount == 1230 {
			interrupted = true
		}
	}
	if interrupted != underFire || u.MP != 266 || u.Shots[3950] != 2 || underFire != (u.Casting == nil) || !underFire && (u.Casting.Skill.ID != 1230 || !u.Casting.Charge.Blessed) {
		t.Fatal(u.Casting, u.MP)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	b := open()
	loaded, v, err := sp.Load(ctx, b, k)
	if err != nil || v != 1 {
		t.Fatal(v, err)
	}
	current := loaded.Squads[7].Units[701]
	if current.Shots[3950] != 2 || (current.Casting == nil) != underFire || !underFire && *current.Casting != *u.Casting || current.Reuse[1230] != u.Reuse[1230] {
		t.Fatal("lost cast")
	}
	if underFire {
		return
	}
	var magic int
	for ; v < 5; v++ {
		_, report, err := sp.Tick(ctx, b, k, v, 0, start+(v+1)*1000, g)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range report.Combat {
			if event.Action == "shot" && event.Actor == 701 && magic == 0 {
				t.Fatal("charged twice")
			}
			if event.Action == "magic" && event.Actor == 701 {
				magic++
			}
		}
	}
	if magic != 1 {
		t.Fatal("impact count", magic)
	}
}
