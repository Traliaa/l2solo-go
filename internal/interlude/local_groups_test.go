//go:build localdev && botworldtest

package interlude

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"

	"testing"
	"time"

	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func TestBotWorldLifecycle(t *testing.T) {
	const env = "TEST_BOT_LIFECYCLE_DB"
	child := os.Getenv("L2SOLO_TEST_CRASH_CHILD") == "1"
	var db *sql.DB
	if child {
		db = openBotWorldDB(t, env, nil)
	} else {
		db = botWorldDB(t, env)
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := storage.New(db)
	service, err := login.New(db)
	must(err)
	groups := 2
	if child {
		groups = 0
	}
	world := huntFixture(t, db, groups, true)
	// Only Run needs sockets. It closes both listeners on every exit.
	// Per-cycle t.Cleanup closures would hold them across heap checkpoints.
	server := func() (*Game, net.Listener) {
		g := world()
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		must(e)
		g.ln, e = net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			_ = ln.Close()
			t.Fatal(e)
		}
		return g, ln
	}
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "2")
	if child {
		game, ln := server()
		run, stop := context.WithTimeout(ctx, 12*time.Second)
		defer stop()
		go func() {
			for run.Err() == nil {
				game.mu.Lock()
				moving := false
				for a := range game.chat {
					if pos := a.here.Load(); a.owner == "localbot1healer" && pos != nil && pos.x < spawnX+150 && pos.x > spawnX {
						moving = true
					}
				}
				ready := moving && len(game.chat) == 6 && len(game.active) == 6
				game.mu.Unlock()
				if ready {
					fmt.Println("CRASH_READY")
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		must(Run(run, ln, service, game))
		t.Fatal("child exited before forced termination")
	}
	crashDuringRegroup(t, q)
	g := world()
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "")
	if loop, e := g.localGroups(nil); loop != nil || e != nil {
		t.Fatal("default enabled")
	}
	w := localWorld{game: g, parties: make([]botParty, 2)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	duplicate := localWorld{game: g, parties: make([]botParty, 1)}
	if duplicate.enter(ctx) == nil || len(duplicate.owned) != 0 {
		t.Fatal("duplicate ownership")
	}
	for _, p := range w.parties {
		if len(p.members) != 3 || p.roster[0].Role != "dps" || p.roster[1].Role != "tank" || p.roster[2].Role != "healer" {
			t.Fatal("bad roster")
		}
	}
	fighter, tank, heal := w.owned[0], w.owned[1], w.owned[2]
	now := time.Now()
	n := &npc{point: position(tank.selected), data: &npcData{Type: "Monster", Level: 1}, hp: 100, maxHP: 100, battle: battle{victim: tank.actor, amount: 200, hate: map[*participant]int64{tank.actor: 1}, ready: now.Add(time.Minute)}}
	must(tank.respond(n, now))
	must(w.pulse(now))
	must(w.pulse(now))
	if tank.health != 0 || len(heal.pending) != 1 || heal.target != tank.actor.id {
		t.Fatal("duplicate or missing revival")
	}
	old := tank.actor
	must(tank.process(ctx, packet{0x46}))
	if old.here.Load() != nil || len(g.chat) != 5 {
		t.Fatal("left presence")
	}
	must(w.pulse(now.Add(300 * time.Millisecond)))
	if tank.actor == old || tank.actor.id != old.id || len(g.chat) != 6 || heal.mp != 100 || len(heal.pending) != 0 {
		t.Fatal("stale impact after reconnect")
	}
	n.victim = tank.actor
	n.hate = map[*participant]int64{tank.actor: 1}
	must(tank.respond(n, now))
	if len(heal.move.path) == 0 {
		t.Fatal("missing regroup movement")
	}
	must(w.pulse(now.Add(400 * time.Millisecond)))
	if len(heal.move.path) != 0 || len(heal.pending) != 1 {
		t.Fatal("revive did not interrupt movement", len(heal.move.path), len(heal.pending))
	}
	must(w.pulse(now.Add(700 * time.Millisecond)))
	if tank.health != 70 || heal.mp != 90 || fighter.health != 100 {
		t.Fatal("wrong life state", tank.health, heal.mp)
	}
	must(w.close(ctx))
	if len(g.chat) != 0 || len(g.active) != 0 || len(w.owned) != 0 {
		t.Fatal("owner leak")
	}
	t.Log("two rosters, duplicate rejected, disconnect invalidated pending cast, fresh revival cost 10 MP")
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "2")
	cycles, waves := 2, 3
	if os.Getenv("TEST_BOT_ENDURANCE") == "1" {
		cycles, waves = 12, 30
	}
	var baseline runtime.MemStats
	var workers int
	snapshot := func(label int) {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		t.Logf("after GC checkpoint %d: goroutines=%d live_heap=%d bytes DB_in_use=%d", label, runtime.NumGoroutine(), m.HeapAlloc, db.Stats().InUse)
		if label == 2 {
			baseline = m
			workers = runtime.NumGoroutine()
		}
		if label > 2 {
			delta := int64(m.HeapAlloc) - int64(baseline.HeapAlloc)
			t.Logf("post-warmup cycle=%d heap_delta=%d objects_delta=%d GC=%d", label, delta, int64(m.HeapObjects)-int64(baseline.HeapObjects), m.NumGC-baseline.NumGC)
			if delta > 8<<20 || runtime.NumGoroutine() > workers+2 {
				t.Fatal("post-warmup retention budget exceeded")
			}
		}
		if db.Stats().InUse != 0 {
			t.Fatal("connection retained")
		}
	}
	snapshot(0)
	load := huntLoad{groups: 2, waves: waves, stock: cycles + 1, used: make([]int, 2)}
	for cycle := 1; cycle <= cycles; cycle++ {
		game, ln := server()
		run, stop := context.WithTimeout(ctx, 8*time.Second)
		start := time.Now()
		done := make(chan error, 1)
		go func() { done <- Run(run, ln, service, game) }()
		ready := false
		for !ready && run.Err() == nil {
			game.mu.Lock()
			ready = len(game.chat) == 6 && len(game.active) == 6
			game.mu.Unlock()
			if !ready {
				time.Sleep(10 * time.Millisecond)
			}
		}
		if ready {
			time.Sleep(1700 * time.Millisecond)
		}
		stop()
		select {
		case e := <-done:
			must(e)
		case <-time.After(5 * time.Second):
			t.Fatal("shutdown timeout")
		}
		if !ready || len(game.active) != 0 || len(game.chat) != 0 {
			t.Fatal("server lifecycle", ready)
		}
		for _, user := range []string{"localbot1healer", "localbot2healer"} {
			rows, e := q.InterludeCharacters(ctx, user)
			must(e)
			if len(rows) != 1 || distance3(position(&rows[0]), point{spawnX, spawnY, spawnZ}) > 16 {
				t.Fatal("group did not assemble", user, rows)
			}
		}
		t.Logf("Run cycle %d: six sessions, both groups assembled, shutdown clean, elapsed %v", cycle, time.Since(start))
		testHuntWaves(t, world(), cycle, load)
		snapshot(cycle)
	}
}

// Only kill the exact test executable started here. No PID lookup or process
// name matching. The database stays up for the subsequent recovery cycles.
func crashDuringRegroup(t *testing.T, q *storage.Queries) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	before, err := q.InterludeCharacters(ctx, "localbot1healer")
	if err != nil || len(before) != 1 || before[0].PosX != spawnX+150 {
		t.Fatal("missing checkpoint", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestBotWorldLifecycle$", "-test.v")
	cmd.Env = append(os.Environ(), "L2SOLO_TEST_CRASH_CHILD=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scan := bufio.NewScanner(out)
	killed := false
	for scan.Scan() {
		if scan.Text() == "CRASH_READY" {
			err = cmd.Process.Kill()
			killed = err == nil
			break
		}
	}
	waitErr := cmd.Wait()
	if !killed || waitErr == nil || ctx.Err() != nil {
		t.Fatal("child did not stop during movement", err, waitErr, ctx.Err())
	}
	after, err := q.InterludeCharacters(ctx, "localbot1healer")
	if err != nil || len(after) != 1 || before[0] != after[0] {
		t.Fatal("last committed character changed", err)
	}
	t.Log("forced termination during movement, saved character unchanged; restarting on same database")
}

func huntFixture(t *testing.T, db *sql.DB, groups int, scattered bool) func() *Game {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := storage.New(db)
	r, err := parseRegion(flatMap(spawnZ))
	must(err)
	classes := fixtureRoster()
	mods := &statMods{}
	for _, id := range []int32{0, 10} {
		tpl := classes[id]
		tpl.hp, tpl.mp, tpl.mSpeed, tpl.pSpeed, tpl.reach, tpl.mods = 100, 100, 333, 300, 60, mods
		if id == 10 {
			tpl.skills = []skillDefinition{{ID: 1016, Cost: 10, Hit: 200, Delay: 30000, RawRange: "400", DisplayLevel: 1}}
		}
		classes[id] = tpl
	}
	if groups > 0 {
		tx, e := db.BeginTx(ctx, nil)
		must(e)
		defer func() { _ = tx.Rollback() }()
		seed := q.WithTx(tx)
		for i := 1; i <= groups; i++ {
			for j, role := range []string{"dps", "tank", "healer"} {
				owner := fmt.Sprintf("localbot%d%s", i, role)
				_, err = tx.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
				must(err)
				class, x := int32(0), int32(spawnX)
				if j == 2 {
					class = 10
					if scattered {
						x += 150
					}
				}
				created, e := seed.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: fmt.Sprintf("bot%d%s", i, role), ClassID: class, PosX: x, PosY: spawnY, PosZ: spawnZ})
				must(e)
				if created != 1 {
					t.Fatal(owner)
				}
			}
		}
		must(tx.Commit())
	}

	world := func() *Game {
		return &Game{db: db, q: q, active: map[string]bool{}, pending: map[string]pass{}, gamePack: gamePack{classes: classes, geo: r, mods: mods}}
	}
	return world
}

// TestBotWorldScale drives one owner loop, including all parties on every
// pulse. The runtime cap stays unchanged. Only this test creates more groups.
func TestBotWorldScale(t *testing.T) {
	trace := new(huntQueryTime)
	db := tracedBotWorldDB(t, "TEST_BOT_SCALE_DB", trace)
	stages := []int{48, 192, 384, 768, 384, 48}
	waves := 6
	if os.Getenv("TEST_BOT_MASS") == "1" {
		stages = []int{1000, 2500, 5000, 1000}
		waves = 3
	}
	total := 0
	for _, bots := range stages {
		total = max(total, bots/3+bots%3)
	}
	world := huntFixture(t, db, total, false)
	used := make([]int, total)
	var base runtime.MemStats
	for i, bots := range stages {
		groups := bots / 3
		testHuntWaves(t, world(), i+1, huntLoad{groups: groups, extra: bots % 3, waves: waves, stock: len(stages) + 1, used: used[:groups], trace: trace})
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		if i == 0 {
			base = m
		}
		stats := db.Stats()
		t.Logf("closed stage=%d heap=%d objects=%d goroutines=%d db_in_use=%d open=%d", i+1, m.HeapAlloc, m.HeapObjects, runtime.NumGoroutine(), stats.InUse, stats.OpenConnections)
		if stats.InUse != 0 {
			t.Fatal("database connection retained")
		}
		if i == len(stages)-1 && m.HeapAlloc > base.HeapAlloc+(8<<20) {
			t.Fatal("retained heap after scale-down")
		}
	}
}
