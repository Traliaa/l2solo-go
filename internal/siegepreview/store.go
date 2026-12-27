// Package siegepreview runs an isolated, server-side siege simulation.
// No live session, character inventory or production schema is modified.
package siegepreview

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"

	db "l2solo/internal/siegepreview/siegedb"
)

//go:generate sqlc generate
//go:embed schema.sql
var Schema string

var ErrConflict = errors.New("stale or finished siege tick")

type Key struct{ Castle, Start int64 }

func Create(ctx context.Context, pool *sql.DB, w World) error {
	b := w.Battle
	if b.Castle <= 0 || b.Start >= b.End || b.Finished {
		return errors.New("invalid new siege")
	}
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return db.New(pool).CreateBattle(ctx, db.CreateBattleParams{Castle: b.Castle, Starts: b.Start, OwnerID: b.Owner, State: data})
}

func Load(ctx context.Context, pool *sql.DB, k Key) (World, int64, error) {
	row, err := db.New(pool).ReadBattle(ctx, db.ReadBattleParams{Castle: k.Castle, Starts: k.Start})
	var w World
	if err != nil {
		return w, 0, err
	}
	if err = json.Unmarshal(row.State, &w); err != nil {
		return w, 0, err
	}
	b := w.Battle
	if b.Castle != k.Castle || b.Start != k.Start || b.Owner != row.OwnerID || b.Finished != row.Finished {
		return World{}, 0, errors.New("inconsistent siege snapshot")
	}
	return w, row.Version, nil
}

// Tick evaluates a private snapshot. A failed compare-and-swap discards all
// simulation effects. Never execute external side effects before commit.
func Tick(ctx context.Context, pool *sql.DB, k Key, version, clan, at int64, terrain Terrain) (World, Report, error) {
	w, current, err := Load(ctx, pool, k)
	if err != nil {
		return World{}, Report{}, err
	}
	if current != version || w.Battle.Finished {
		return World{}, Report{}, ErrConflict
	}
	old := w.Battle.Owner
	report, err := w.Step(clan, at, terrain)
	if err != nil {
		return World{}, Report{}, err
	}
	data, err := json.Marshal(w)
	if err != nil {
		return World{}, Report{}, err
	}
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return World{}, Report{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := db.New(tx)
	b := w.Battle
	next, err := q.AdvanceBattle(ctx, db.AdvanceBattleParams{OwnerID: b.Owner, Finished: b.Finished, State: data, Castle: k.Castle, Starts: k.Start, Version: current})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrConflict
	}
	if err != nil {
		return World{}, Report{}, err
	}
	if b.Owner != old || b.Finished {
		err = q.RecordResult(ctx, db.RecordResultParams{Castle: k.Castle, Starts: k.Start, Version: next, AtMs: at, Former: old, Winner: b.Owner, Finished: b.Finished})
		if err != nil {
			return World{}, Report{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return World{}, Report{}, err
	}
	return w, report, nil
}
