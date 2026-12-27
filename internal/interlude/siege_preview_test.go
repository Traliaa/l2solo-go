//go:build siegepreview

package interlude

import (
	"context"
	"database/sql"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	p "l2solo/internal/bots/population"
	sp "l2solo/internal/siegepreview"
	db "l2solo/internal/siegepreview/siegedb"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func gludioMap(t *testing.T) (sp.CastleMap, p.SiegeBattle, sp.Terrain) {
	t.Helper()
	dir := os.Getenv("SIEGE_DATA")
	if dir == "" {
		t.Skip("requires local L2Solo data")
	}
	file, err := os.Open(filepath.Join(dir, "World", "gludio_siege.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	layout, b, err := sp.ReadGludio(file)
	if err != nil {
		t.Fatal(err)
	}
	terrain, err := OpenSiegeTerrain(filepath.Join(dir, "Geodata"), [2]int32{19, 21})
	if err != nil {
		t.Fatal(err)
	}
	return layout, b, terrain
}
func TestSiegeGludio(t *testing.T) {
	layout, b, terrain := gludioMap(t)
	geo := terrain.Bind(layout, &b)
	r := b.Approaches[0]
	if geo.Straight(r.Outside, r.Inside) || geo.Visible(r.Outside, r.Inside) {
		t.Fatal("closed gate")
	}
	d := b.Doors[r.Door]
	if !geo.Sight(r.Outside, d.Position, r.Door) {
		t.Fatal("door invisible")
	}
	b.Start = 1
	b.End = 900000
	b.Registrations = map[int64]string{7: "attacker"}
	if e := b.Hit(p.SiegeImpact{SiegeStamp: b.Stamp(), Clan: 7, Kind: "door", Target: r.Door, Damage: d.HP}, 50); !e.OpenBarrier {
		t.Fatal(e)
	}
	if !geo.Straight(r.Outside, r.Inside) || !geo.Visible(r.Outside, r.Inside) {
		t.Fatal("breach not traversable")
	}
	if geo.Straight(r.Outside, sp.Point{X: 0, Y: 0}) {
		t.Fatal("missing tile")
	}
	t.Log("Gludio", r.Door, len(b.Doors), len(b.Towers))
}

func previewFixture(t *testing.T, start int64) (sp.World, sp.Terrain) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "19_21.l2j"), flatMap(-2768), 0600); err != nil {
		t.Fatal(err)
	}
	terrain, err := OpenSiegeTerrain(dir, [2]int32{19, 21})
	if err != nil {
		t.Fatal(err)
	}
	pos := func(y float64) sp.Point { return sp.Point{X: -18416, Y: y, Z: -2768} }
	actor := p.AssaultActor{Alive: true, OnField: true, Position: pos(113200)}
	squad := &sp.Squad{Clan: p.SiegeClan{ID: 7, Leader: 1, Level: 4, Autonomous: true, Members: []p.SiegeMember{{ID: 1, Bot: true}}},
		Camp: actor.Position, CampApproved: true, CampSupplies: 300, CampHP: 200,
		Units: map[int64]*sp.Fighter{1: {Actor: actor, Attack: 100, Reach: 150, Speed: 150, Cooldown: 800}}}
	end := start + 180000
	o := p.SiegeOrder{Castle: 1, Start: start, End: end, Clan: 7, Leader: 1, SiegeRoster: p.SiegeRoster{Parties: [][]int64{{1}}}}
	obj := func(y float64, group string) p.SiegeStructure {
		return p.SiegeStructure{HP: 70, MaxHP: 70, Position: pos(y), Group: group}
	}
	b := p.SiegeBattle{Castle: 1, Start: start, End: end, Owner: 8, OriginalOwner: 8, Registrations: map[int64]string{7: "attacker"}, Orders: map[int64]p.SiegeOrder{7: o},
		Doors: map[int64]p.SiegeStructure{1: obj(113100, "outer"), 2: obj(112700, "inner")}, Towers: map[int64]p.SiegeStructure{3: obj(112600, "")},
		Artifacts: []p.SiegeArtifact{{ID: 21, Position: pos(112500)}},
		Approaches: []p.AssaultRoute{{Door: 1, Outside: pos(113200), Inside: pos(112900), Towers: []int64{3}, Steps: []p.AssaultStep{
			{Phase: "inner", Target: 2, Anchor: pos(112800)}, {Phase: "tower", Target: 3, Anchor: pos(112600)}, {Phase: "seal", Artifact: 21, Anchor: pos(112500)},
		}}}}
	gate := func(id int64, y float64) sp.Barrier {
		return sp.Barrier{ID: id, X: 1, Plane: y, Low: -18500, High: -18300, MinZ: -2800, MaxZ: -2400, Defence: 100}
	}
	m := sp.CastleMap{ID: 1, Grounds: []float64{-20000, 110000, -3000, -17000, 113099, -2000}, Gates: []sp.Barrier{gate(1, 113100), gate(2, 112700)}}
	return sp.World{Battle: b, Layout: m, Squads: map[int64]*sp.Squad{7: squad}, SealDuration: 3000, TowerDefence: 100}, terrain
}

func TestSiegePreviewExecution(t *testing.T) {
	w, g := previewFixture(t, 1)
	for i := int64(1); i <= 25; i++ {
		report, err := w.Step(7, 1+1000*i, g)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Deferred) > 0 {
			t.Fatal("unexpected deferred action", report)
		}
		if w.Battle.Owner == 7 {
			break
		}
	}
	if w.Battle.Owner != 7 || w.Battle.Takeover != 1 || w.Squads[7].CampSupplies != 0 {
		t.Fatal("incomplete assault")
	}
}

func TestSiegePostgres(t *testing.T)       { runSiegePostgres(t, previewFixture) }
func TestSiegeGludioPostgres(t *testing.T) { runSiegePostgres(t, gludioFixture) }
func runSiegePostgres(t *testing.T, fixture func(*testing.T, int64) (sp.World, sp.Terrain)) {
	t.Helper()
	dsn := os.Getenv("TEST_SIEGE_DB")
	if dsn == "" {
		t.Skip("set TEST_SIEGE_DB to a disposable database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	open := func() *sql.DB {
		pool, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = pool.Close() })
		return pool
	}
	pool := open()
	if _, err := pool.ExecContext(ctx, sp.Schema); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UnixMilli()
	w, g := fixture(t, start)
	k := sp.Key{Castle: 1, Start: start}
	if err := sp.Create(ctx, pool, w); err != nil {
		t.Fatal(err)
	}
	var version int64
	for version < 500 && len(w.Battle.PendingSeals) == 0 {
		next, _, err := sp.Tick(ctx, pool, k, version, 7, start+1000*(version+1), g)
		if err != nil {
			t.Fatal(err)
		}
		w = next
		version++
	}
	cast, ok := w.Battle.PendingSeals[7]
	if !ok {
		t.Fatal("no pending cast")
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	a, b := open(), open()
	// Fail the second write, after CAS, and verify the first was rolled back.
	conflict := db.RecordResultParams{Castle: k.Castle, Starts: start, Version: version + 1, AtMs: cast.Due, Former: 8, Winner: 7}
	if err := db.New(a).RecordResult(ctx, conflict); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sp.Tick(ctx, a, k, version, 7, cast.Due, g); err == nil {
		t.Fatal("expected result conflict")
	}
	prior, priorVersion, err := sp.Load(ctx, b, k)
	if err != nil || priorVersion != version || prior.Battle.Owner != 8 || prior.Battle.PendingSeals[7] != cast {
		t.Fatal("partial commit", err)
	}
	if _, err := a.ExecContext(ctx, "DELETE FROM siege_preview.results WHERE castle=$1 AND starts=$2 AND version=$3", k.Castle, start, version+1); err != nil {
		t.Fatal(err)
	}

	race := make(chan error, 2)
	for _, conn := range []*sql.DB{a, b} {
		go func() { _, _, err := sp.Tick(ctx, conn, k, version, 7, cast.Due, g); race <- err }()
	}
	wins, stale := 0, 0
	for range 2 {
		err := <-race
		if err == nil {
			wins++
		} else if errors.Is(err, sp.ErrConflict) {
			stale++
		} else {
			t.Fatal(err)
		}
	}
	if wins != 1 || stale != 1 {
		t.Fatal(wins, stale)
	}
	loaded, v, err := sp.Load(ctx, b, k)
	if err != nil || v != version+1 || loaded.Battle.Owner != 7 || loaded.Battle.Takeover != 1 {
		t.Fatal(v, err)
	}
	if _, _, err = sp.Tick(ctx, a, k, v, 7, w.Battle.End, g); err != nil {
		t.Fatal(err)
	}
	rows, err := db.New(b).Results(ctx, db.ResultsParams{Castle: 1, Starts: start})
	if err != nil || len(rows) != 2 || rows[0].Former != 8 || rows[0].Winner != 7 || rows[0].Finished || !rows[1].Finished || rows[1].Winner != 7 {
		t.Fatal(rows, err)
	}
	t.Log("ticks before reconnect", version, "results", rows)
}

func gludioFixture(t *testing.T, start int64) (sp.World, sp.Terrain) {
	t.Helper()
	layout, b, g := gludioMap(t)
	w, _ := previewFixture(t, start)
	b.Start = start
	b.End = start + 7200000
	b.Owner = 8
	b.OriginalOwner = 8
	b.Finance.Owner = 8
	b.Registrations = w.Battle.Registrations
	o := w.Battle.Orders[7]
	o.End = b.End
	o.Engineers = []int64{1}
	b.Orders = map[int64]p.SiegeOrder{7: o}
	w.Layout = layout
	w.Battle = b
	s := w.Squads[7]
	s.CampApproved = false
	s.Clan.Members[0].EngineSkill = 13
	u := s.Units[1]
	u.Actor.Position = *b.Approaches[0].Deploy
	u.Actor.ReadySummon = 13
	u.Reach = 900
	u.Attack = 1000000
	u.EngineReach = 320
	u.EngineAttack = 1000000
	u.SummonStock = 1
	u.SummonCost = 1
	return w, g
}

func TestSiegeGludioEngine(t *testing.T) {
	w, g := gludioFixture(t, 1)
	u := w.Squads[7].Units[1]
	var breach, inner, towers bool
	for i := int64(1); i <= 500; i++ {
		_, err := w.Step(7, 1+1000*i, g)
		if err != nil {
			t.Fatal(err)
		}
		if w.Battle.Doors[19210001].Open {
			breach = true
			if u.Actor.GolemSkill != 0 || u.SummonStock != 0 {
				t.Fatal("dismiss or cost")
			}
		}
		if w.Battle.Doors[19210005].Open {
			inner = true
		}
		if w.Battle.Towers[1].HP == 0 && w.Battle.Towers[3].HP == 0 {
			towers = true
		}
		if w.Battle.Owner == 7 {
			if !breach || !inner || !towers || w.Battle.Takeover != 1 {
				t.Fatal("missing objective")
			}
			t.Log("Gludio captured at tick", i)
			return
		}
	}
	t.Fatal("assault stalled", u.Actor)
}
