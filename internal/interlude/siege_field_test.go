//go:build siegepreview

package interlude

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
)

func fieldGludio(t *testing.T, start int64) (sp.World, sp.Terrain) {
	t.Helper()
	w, g := gludioFixture(t, start)
	f, err := os.Open(filepath.Join(os.Getenv("SIEGE_DATA"), "Npcs", "npcs.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err = w.HireGuards(f, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Guards) != 384 {
		t.Fatal(len(w.Guards))
	}
	for i := range 2 {
		id := int64(7 + i)
		s := &sp.Squad{Clan: p.SiegeClan{ID: id, Leader: id*100 + 1, Level: 4, Autonomous: true, OwnsCastle: i == 1}, Units: map[int64]*sp.Fighter{}}
		o := p.SiegeOrder{Castle: 1, Clan: id, Leader: s.Clan.Leader, Defense: i == 1, Start: start, End: w.Battle.End}
		for group := range 2 {
			var party []int64
			for slot := range 9 {
				actor := s.Clan.Leader + int64(group*9+slot)
				party = append(party, actor)
				m := p.SiegeMember{ID: actor, Bot: true, Healer: slot == 1, Tank: slot == 2}
				s.Clan.Members = append(s.Clan.Members, m)
				pos := sp.Point{X: -18464 + float64(slot)*12, Y: 113470 - float64(i)*180 + float64(group)*24, Z: -2768}
				u := &sp.Fighter{Actor: p.AssaultActor{Position: pos, Alive: true, OnField: true}, Attack: 550, Reach: 600, Speed: 120, Cooldown: 1000, Vitals: sp.Vitals{MaxHP: 9000, HP: 9000, Defence: 500, CP: 100, MP: 300}}
				if m.Healer {
					u.Heal = 700
					u.EmergencyHeal = 1400
					u.HealCost = 35
					u.SupportRange = 600
					u.ReviveHP = 3000
					u.ReviveMS = 2000
					u.ReviveCost = 50
				}
				if slot == 4 && group == 0 {
					u.HP = 2000
				}
				if slot == 5 && group == 1 {
					u.HP = 0
					u.Actor.Alive = false
					u.Actor.DeadAt = start
				}
				s.Units[actor] = u
			}
			o.Parties = append(o.Parties, party)
		}
		w.Battle.Orders[id] = o
		w.Squads[id] = s
	}
	return w, g
}

func TestSiegeGludioField(t *testing.T) {
	w, g := fieldGludio(t, 1)
	// Compress the test window to 60 seconds of combat plus expiry.
	w.Battle.End = 61001
	for id, o := range w.Battle.Orders {
		o.End = w.Battle.End
		w.Battle.Orders[id] = o
	}
	counts := map[string]int{}
	for i := int64(1); i <= 60; i++ {
		report, err := w.Step(0, 1+i*1000, g)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range report.Combat {
			counts[e.Action]++
			if e.Action == "hit" {
				switch {
				case e.Actor < 0:
					if e.Target/100 != 7 {
						t.Fatal("friendly guard hit", e)
					}
					counts["npc"]++
				case e.Target > 0:
					if e.Actor/100 == e.Target/100 {
						t.Fatal("friendly fire", e)
					}
					counts["pvp"]++
				}
			}
		}
	}
	if report, err := w.Step(0, w.Battle.End, g); err != nil || report.Phase != "finished" || w.Battle.Owner != 8 {
		t.Fatal("defence failed", err)
	}
	t.Log(counts)
	for _, action := range []string{"npc", "pvp", "heal", "raise", "revived", "death", "restart_castle", "restart_town"} {
		if counts[action] == 0 {
			t.Fatal(action)
		}
	}
}

func TestSiegeGludioFieldPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_SIEGE_DB")
	if dsn == "" {
		t.Skip("disposable database required")
	}
	start := time.Now().UnixMilli()
	w, g := fieldGludio(t, start)
	ctx := t.Context()
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	if _, err = pool.ExecContext(ctx, sp.Schema); err != nil {
		t.Fatal(err)
	}
	if err = sp.Create(ctx, pool, w); err != nil {
		t.Fatal(err)
	}
	key := sp.Key{Castle: 1, Start: start}
	for v := int64(0); v < 3; v++ {
		_, _, err = sp.Tick(ctx, pool, key, v, 0, start+1000*(v+1), g)
		if err != nil {
			t.Fatal(err)
		}
	}
	after, version, err := sp.Load(ctx, pool, key)
	if err != nil || version != 3 || len(after.Guards) != 384 || !after.Squads[8].Units[815].Actor.Alive || after.Squads[8].Units[811].MP != 250 {
		t.Fatal(version, err)
	}
}
