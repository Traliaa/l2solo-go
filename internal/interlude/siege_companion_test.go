//go:build siegepreview

package interlude

import (
	"database/sql"
	sp "l2solo/internal/siegepreview"
	"os"
	"testing"
	"time"
)

func TestSiegeGludioCompanions(t *testing.T) {
	start := time.Now().UnixMilli()
	w, g := fieldGludio(t, start)
	a, err := sp.ReadAcademy(os.DirFS(os.Getenv("SIEGE_DATA")))
	if err != nil {
		t.Fatal(err)
	}
	terrain := sp.TrainingTerrain{Terrain: g, Academy: a}
	for _, s := range w.Squads {
		for _, u := range s.Units {
			u.ReadyAt = start + 60000
		}
	}
	for _, v := range w.Guards {
		v.Unit.ReadyAt = start + 60000
	}
	s := w.Squads[7]
	for i, id := range []int{14, 28, 41} {
		m := &s.Clan.Members[i]
		m.Level, m.Role = 65, "mage"
		u := s.Units[m.ID]
		u.Training = &sp.Training{ClassID: id, WeaponID: 79}
		u.MP, u.MaxMP, u.ReadyAt = 1500, 1500, 0
	}
	// Inject an attackable monster corpse, leaving the 384 garrison templates intact.
	necro := s.Units[705]
	s.Clan.Members[4].Level, s.Clan.Members[4].Role = 65, "mage"
	necro.Training = &sp.Training{ClassID: 13, WeaponID: 79}
	necro.HP, necro.MaxMP, necro.MP, necro.ReadyAt = necro.MaxHP, 1500, 1500, 0
	necro.Remembered, necro.RememberedAt = -900001, start
	mob := &sp.Guard{Post: sp.GuardPost{Slot: 900001}}
	mob.Unit.Actor.OnField = true
	mob.Unit.Actor.Position = necro.Actor.Position
	mob.Unit.Actor.DeadAt = start
	mob.Unit.NPCType = "Monster"
	mob.Unit.CorpseMS = 60000
	w.Guards[900001] = mob
	u := s.Units[704]
	u.Companion, err = a.Pet(12780, 65, u.Actor.Position, start)
	if err != nil {
		t.Fatal(err)
	}
	u.Companion.Food = map[int]int{7582: 2}
	u.Companion.Feed = 150
	for _, ms := range []int64{1000, 30000, 31000} {
		if _, err = w.Step(0, start+ms, terrain); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range []int{1331, 1332, 1333} {
		u := s.Units[701+int64(i)]
		if u.Companion == nil || u.Companion.Pain == 0 || u.Reuse[id] == 0 || u.MP >= 1500 {
			t.Fatalf("skill %d rank %d pain %d casts %v companion %+v", id, u.Training.Known[id], u.PainRank, u.Reuse, u.Companion)
		}
	}
	if !mob.Unit.Consumed || necro.Companion == nil || necro.Reuse[1334] == 0 || necro.Training.Known[1334] != 3 {
		t.Fatalf("corpse=%v cast=%v reuse=%v", mob.Unit.Consumed, necro.Casting, necro.Reuse)
	}
	if len(s.Units[703].Companion.Actions) < 3 || s.Units[701].Training.Known[143] != 2 {
		t.Fatal("missing Nightshade actions or cubic mastery")
	}
	if u.Companion.Food[7582] != 1 || u.Companion.Tricks[1].ID != 4718 {
		t.Fatal(u.Companion)
	}
	for _, ms := range []int64{32000, 50000} {
		if _, err = w.Step(0, start+ms, terrain); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Units[701].Cubics) != 3 || len(s.Units[704].Cubics) != 1 || len(s.Units[710].Cubics) != 0 {
		t.Fatalf("mass cubics %v %v %v casts %v", s.Units[701].Cubics, s.Units[704].Cubics, s.Units[710].Cubics, s.Units[701].Reuse)
	}
	// Exercise the actual CT0 gear table and keep a quest in progress across a database reload.
	handler := s.Units[706]
	pet, err := a.Pet(12311, 55, handler.Actor.Position, start+50000)
	if err != nil {
		t.Fatal(err)
	}
	handler.Companion = pet
	handler.ReadyAt = 0
	handler.PetPlan = &sp.PetPlan{Goal: 421, Adena: 1900, Reserve: 100, FoodTarget: 10}
	s.Clan.Members[5].Level = 55
	w.PetStops = map[int]sp.Point{7731: handler.Actor.Position}
	pet.Progress.Inventory = []int{2505, 3912, 3919, 5176}
	if !a.PetQuest(handler, 55, 7610, 0, 0) || !a.PetQuest(handler, 55, 7747, 0, 0) || !a.PetQuest(handler, 55, 5185, 10, .01) {
		t.Fatal("quest startup")
	}
	if _, err = w.Step(0, start+51000, terrain); err != nil {
		t.Fatal(err)
	}
	if pet.Progress.Weapon != 3919 || pet.Progress.Armor != 3912 || pet.Progress.Exp != 15822648 {
		t.Fatal(pet.Progress)
	}
	t.Run("reload", func(t *testing.T) {
		dsn := os.Getenv("TEST_SIEGE_DB")
		if dsn == "" {
			t.Skip("requires disposable database")
		}
		open := func() *sql.DB {
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			return db
		}
		ctx := t.Context()
		db := open()
		if _, err := db.ExecContext(ctx, sp.Schema); err != nil {
			t.Fatal(err)
		}
		if err := sp.Create(ctx, db, w); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db = open()
		k := sp.Key{Castle: 1, Start: start}
		saved, _, err := sp.Tick(ctx, db, k, 0, 0, start+54000, terrain)
		if err != nil {
			t.Fatal(err)
		}
		owner := saved.Squads[7].Units[706]
		if owner.PetPlan == nil || owner.PetPlan.Adena != 100 || owner.Companion == nil || owner.Companion.Food[4038] != 10 {
			t.Fatal("purchase not persisted", owner.PetPlan)
		}
		if owner.Companion == nil || owner.Companion.Progress.Trees != 1 || owner.Companion.Progress.Leaves != 3 || owner.Companion.Progress.Weapon != 3919 {
			t.Fatal("lost pet inventory or quest")
		}
		for i := 5186; i <= 5188; i++ {
			if !a.PetQuest(owner, 55, i, 1, 0) {
				t.Fatal(i)
			}
		}
		// Return to Mymyu with the same hatchling nearby after the last tree.
		owner.Companion.Position = owner.Actor.Position
		if !a.PetQuest(owner, 55, 7747, 0, 0) || owner.Companion.Stats.NPCID != 12526 || owner.Companion.Progress.Weapon != 0 || len(owner.Companion.Progress.Inventory) != 4 || owner.Companion.Progress.Exp != 15822648 {
			t.Fatal(owner.Companion)
		}
		v := saved.Squads[7].Units[701]
		if len(v.Cubics) != 3 || !saved.Guards[900001].Unit.Consumed || saved.Squads[7].Units[705].Companion == nil {
			t.Fatal("lost cubic or corpse state")
		}
		if v.Companion == nil || v.Companion.Life >= s.Units[701].Companion.Life || v.Companion.DrainAt <= start+54000 || saved.Squads[7].Units[704].Companion.Food[7582] != 1 {
			t.Fatal("lost companion state")
		}
	})
}
