//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const journalDB = "TEST_LOOT_JOURNAL_DB"
const journalStep = "L2SOLO_JOURNAL_STEP"
const journalGroups = 1000

// Each child has an empty in-memory world. Only PostgreSQL survives.
func TestLootJournal(t *testing.T) {
	if step := os.Getenv(journalStep); step != "" {
		journalWorld(t, step, nil)
		return
	}
	db := seedJournal(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		name             string
		exit, open, done int
	}{
		{"committed", 84, 0, 1}, {"aborted", 85, 1, 1}, {"crash-replay", 81, 1, 1}, {"restart", 0, 0, 2}, {"restart", 0, 0, 2},
	} {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestLootJournal$", "-test.v")
		cmd.Env = append(os.Environ(), journalStep+"="+step.name)
		out, e := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != step.exit || step.exit == 0 && e != nil {
			t.Fatalf("%s %v %s", step.name, e, out[max(0, len(out)-1500):])
		}
		var pending, done, coins, mat, gear, bad int
		if err = db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE delivered_at IS NULL),count(delivered_at) FROM public.local_loot_journal`).Scan(&pending, &done); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRowContext(ctx, `SELECT sum(quantity) FILTER(WHERE item_id=57),sum(quantity) FILTER(WHERE item_id=1870),count(DISTINCT object_id) FILTER(WHERE item_id=1), count(*) FILTER(WHERE item_id=1 AND quantity<>1) FROM interlude_items`).Scan(&coins, &mat, &gear, &bad); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s exit=%d pending=%d done=%d adena=%d materials=%d equipment=%d", step.name, step.exit, pending, done, coins, mat, gear)
		if pending != step.open || done != step.done || coins != 30000*done || mat != 9000*done || gear != 3000*done || bad != 0 {
			t.Fatal("journal balance mismatch")
		}
	}
}

func seedJournal(t *testing.T) *sql.DB {
	db := botWorldDB(t, journalDB)
	_ = huntFixture(t, db, journalGroups, false)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	_, err := db.ExecContext(ctx, `WITH sites AS (SELECT object_id, substring(owner_name from '[0-9]+')::int-1 AS i FROM interlude_characters)
 UPDATE interlude_characters c SET pos_x=-95000+4096*(i%32),pos_y=100000+4096*(i/32) FROM sites WHERE c.object_id=sites.object_id`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}
func journalWorld(t *testing.T, step string, outage *postgresOutage) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	crash := &commitCrash{phase: "before", armed: step == "crash-replay"}
	var trace pgx.QueryTracer = crash
	if outage != nil {
		trace = outage
		outage.armed = step == "crash-replay"
	}
	db := openBotWorldDB(t, journalDB, trace)
	g := huntFixture(t, db, 0, false)()
	configureHunt(g, 1)
	flat := g.geo
	g.geo = &region{lookup: func([2]int32) *region { return flat }}
	g.defs[1870] = itemDef{slot: -1, stackable: true}
	g.defs[1] = itemDef{slot: 7, weaponType: "SWORD"}
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, journalGroups)}
	enterErr := w.enter(ctx)
	if outage != nil && step == "crash-replay" {
		if enterErr == nil || !outage.stopped || len(w.owned) != 0 {
			t.Fatal("expected interrupted replay before login", enterErr)
		}
		return
	}
	must(enterErr)
	if len(w.owned) != 3000 || len(g.active) != 3000 || len(w.owners) != 3000 {
		t.Fatal("missing active hunters")
	}
	rounds := map[string]int32{"committed": 0, "aborted": 1, "restart": 2}[step]
	for _, s := range w.owned {
		var gear, stacks int32
		for _, h := range s.bag() {
			if h.ItemID == 1 {
				gear++
			}
			if h.ItemID == 1870 {
				stacks++
			}
		}
		if s.actor.roster() == nil || len(s.actor.roster().members) != 3 || s.count(57) != rounds*10 || s.count(1870) != rounds*3 || gear != rounds || stacks != min(rounds, 1) {
			t.Fatal("incorrect restored inventory", s.user, s.bag())
		}
	}
	if step == "restart" {
		must(w.close(ctx))
		return
	}
	if step != "aborted" && step != "committed" {
		t.Fatal("missed recovery crash boundary")
	}
	g.ground.items = map[int32]*pile{}
	var id int32 = 900000
	for i := range w.parties {
		p := &w.parties[i]
		s := p.members[p.roster[0].ID]
		s.writes = &w.writes
		for _, drop := range [][2]int32{{57, 30}, {1870, 3}, {1870, 3}, {1870, 3}, {1, 1}, {1, 1}, {1, 1}} {
			id++
			now := time.Now()
			g.ground.items[id] = &pile{id: id, point: position(s.selected), item: drop[0], count: drop[1], owner: s.actor.id, at: now, duration: time.Minute}
			must(s.pick(id, now))
			must(s.pick(id, now))
		}
	}
	if len(w.writes.pickups) != 7000 {
		t.Fatal("unexpected claim count", len(w.writes.pickups))
	}
	cfg, err := pgx.ParseConfig(os.Getenv(journalDB))
	must(err)
	if outage != nil {
		outage.armed = true
		outage.after = step == "committed"
		if outage.after {
			// Suppress the acknowledgement only. PostgreSQL itself handles
			// the crash and the rollback in the pre-COMMIT scenario.
			cfg.Tracer = outage
			g.db = sql.OpenDB(lostReply{stdlib.GetConnector(*cfg), false, false})
			defer func() { must(g.db.Close()) }()
		}
	} else {
		g.db = sql.OpenDB(lostReply{stdlib.GetConnector(*cfg), step == "aborted", true})
	}
	if e := w.writes.flush(ctx, g, 30*time.Second); !errors.Is(e, errPartyCommit) {
		t.Fatal("missing ambiguous commit", e)
	}
	if len(g.ground.items) != 0 {
		t.Fatal("unsafe re-offer")
	}
	if outage != nil {
		if !outage.stopped {
			t.Fatal("missed database stop")
		}
		return
	}
	if step == "aborted" {
		os.Exit(85)
	}
	os.Exit(84)
}
