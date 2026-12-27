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
	if u.Companion.Food[7582] != 1 || u.Companion.Tricks[1].ID != 4718 {
		t.Fatal(u.Companion)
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
		saved, _, err := sp.Tick(ctx, db, k, 0, 0, start+34000, terrain)
		if err != nil {
			t.Fatal(err)
		}
		v := saved.Squads[7].Units[701]
		if v.Companion == nil || v.Companion.Life >= s.Units[701].Companion.Life || v.Companion.DrainAt <= start+34000 || saved.Squads[7].Units[704].Companion.Food[7582] != 1 {
			t.Fatal("lost companion state")
		}
	})
}
