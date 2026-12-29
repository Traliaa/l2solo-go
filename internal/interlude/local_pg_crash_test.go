//go:build localdev && botworldtest

package interlude

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Only the test that created this temporary data directory can issue a
// stop. Never take a PGDATA path or cluster address from the environment.
type postgresOutage struct {
	stop                  func()
	armed, after, stopped bool
}

func (o *postgresOutage) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if !o.armed || !strings.EqualFold(d.SQL, "commit") {
		return ctx
	}
	o.armed = false
	if o.after {
		return context.WithValue(ctx, commitKey{}, true)
	}
	o.stop()
	o.stopped = true
	return ctx
}
func (o *postgresOutage) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err == nil && ctx.Value(commitKey{}) == true {
		o.stop()
		o.stopped = true
	}
}

func TestJournalPostgresCrash(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_PG_CRASH") != "1" {
		t.Skip("use scripts/check_solo_world.sh pgcrash")
	}
	testJournalPostgres(t, crashMode)
}

func TestJournalFailover(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_PG_FAILOVER") != "1" {
		t.Skip("use scripts/check_solo_world.sh failover")
	}
	testJournalPostgres(t, promoteMode)
}

func TestLiveHuntFailover(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_PG_LIVE") != "1" {
		t.Skip("use scripts/check_solo_world.sh live")
	}
	testJournalPostgres(t, liveMode)
}

func TestPartitionHunt(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_PARTITION") != "1" {
		t.Skip("use scripts/check_solo_world.sh partition")
	}
	testJournalPostgres(t, partitionMode)
}

func TestSoloPickupFailover(t *testing.T) {
	if os.Getenv("TEST_PRIVATE_SOLO") != "1" {
		t.Skip("use scripts/check_solo_world.sh solo")
	}
	testJournalPostgres(t, soloMode)
}

type outageMode int

const (
	crashMode outageMode = iota
	promoteMode
	combinedMode
	autoMode
	liveMode
	partitionMode
	soloMode
)

func testJournalPostgres(t *testing.T, mode outageMode) {
	failover := mode != crashMode
	live := mode >= liveMode
	ctx, cancelTest := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancelTest()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.MkdirTemp("/tmp", "ct0-crash-")
	must(err)
	data := filepath.Join(root, "db")
	defer func() {
		live, err := filepath.Glob(filepath.Join(root, "*", "postmaster.pid"))
		if err != nil || len(live) != 0 {
			t.Errorf("retained live cluster: %s", root)
			return
		}
		must(os.RemoveAll(root))
	}()
	log := filepath.Join(root, "postgres.log")
	pass := filepath.Join(root, "pass")
	password := rand.Text()
	must(os.WriteFile(pass, []byte(password+"\n"), 0600))
	call := func(tool string, args ...string) {
		t.Helper()
		cmdCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		output, e := exec.CommandContext(cmdCtx, tool, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s %v %s", tool, e, output)
		}
	}
	call("initdb", "-D", data, "-U", "solo", "--pwfile="+pass, "-A", "scram-sha-256", "-E", "UTF8", "--locale=C")
	newPort := func() int {
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		must(e)
		p := ln.Addr().(*net.TCPAddr).Port
		must(ln.Close())
		if p == 5432 {
			t.Fatal("default port")
		}
		return p
	}
	port := newPort()
	selectNode := func(p int) {
		t.Setenv(journalDB, fmt.Sprintf("postgres://solo:%s@127.0.0.1:%d/postgres?sslmode=disable", password, p))
	}
	selectNode(port)
	options := "-c synchronous_commit=on"
	if failover {
		options = "-c synchronous_commit=remote_apply -c synchronous_standby_names=lootreplica"
		must(os.WriteFile(pass+".pgpass", []byte("127.0.0.1:*:*:solo:"+password+"\n"), 0600))
		t.Setenv("PGPASSFILE", pass+".pgpass")
	}
	start := func(dir string, p int) {
		call("pg_ctl", "-D", dir, "-o", fmt.Sprintf("-h 127.0.0.1 -k %s -p %d -c fsync=on -c full_page_writes=on -c lc_messages=C %s", root, p, options), "-l", log, "-w", "start")
	}
	defer func() {
		live, e := filepath.Glob(filepath.Join(root, "*", "postmaster.pid"))
		must(e)
		for _, pid := range live {
			call("pg_ctl", "-D", filepath.Dir(pid), "-m", "fast", "-w", "stop")
		}
	}()
	var links []*pgLink
	clone := func(replica string, replicaPort, upstream int) {
		call("pg_basebackup", "-h", "127.0.0.1", "-p", fmt.Sprint(port), "-U", "solo", "-w", "-D", replica, "-c", "fast", "-X", "stream")
		if mode >= partitionMode {
			link := linkPG(t, upstream)
			links = append(links, link)
			upstream = link.port
			t.Cleanup(link.close)
		}
		conn := fmt.Sprintf("primary_conninfo = 'host=127.0.0.1 port=%d user=solo application_name=lootreplica sslmode=disable'\n", upstream)
		must(os.WriteFile(filepath.Join(replica, "postgresql.auto.conf"), []byte(conn), 0600))
		must(os.WriteFile(filepath.Join(replica, "standby.signal"), nil, 0600))
		start(replica, replicaPort)
	}
	start(data, port)
	var db *sql.DB
	var replica string
	var replicaPort int
	var timeline string
	// Every existing object must survive with the same owner and template.
	type identity struct{ owner, item int32 }
	objects := map[int32]identity{}
	type journalStep struct {
		name                  string
		pending, done, rounds int
	}
	steps := []journalStep{
		{"committed", 0, 1, 1},
		{"aborted", 1, 1, 1},
		{"crash-replay", 1, 1, 1},
		{"restart", 0, 2, 2},
		{"after-cleanup", 0, 0, 2},
		{"restart", 0, 0, 2},
	}
	var final replicaSnapshot
	if mode == combinedMode {
		steps = nil
		for _, name := range []string{"death", "pickup", "rollback", "paid", "finish", "again"} {
			steps = append(steps, journalStep{name: name})
		}
	}
	for index, step := range steps {
		if failover && replica == "" {
			replica = filepath.Join(root, fmt.Sprintf("standby-%d", index))
			replicaPort = newPort()
			clone(replica, replicaPort, port)
		}
		if failover {
			db = openBotWorldDB(t, journalDB, nil)
			timeline = checkSync(t, db, port)
			must(db.Close())
		}
		if index == 0 {
			db = seedJournal(t)
			must(db.Close())
		}
		if live || mode == autoMode {
			dirs := []string{data, replica}
			ports := []int{port, replicaPort}
			last := 3
			if mode == autoMode {
				last = 2
			}
			for i := 2; i <= last; i++ {
				dir := filepath.Join(root, fmt.Sprintf("cascade-%d", i))
				p := newPort()
				clone(dir, p, ports[i-1])
				dirs = append(dirs, dir)
				ports = append(ports, p)
			}
			if mode == autoMode {
				autoHunt(t, ctx, dirs, ports, password, timeline)
				return
			}
			liveHunt(t, ctx, dirs, ports, password, links, mode == soloMode)
			return
		}
		// A promoted primary still requires a synchronous standby. Do not
		// attempt any writes until its replacement has caught up.
		if step.name == "crash-replay" {
			db = openBotWorldDB(t, journalDB, nil)
			checkJournalCleanup(t, db)
			must(db.Close())
		}
		o := &postgresOutage{stop: func() { call("pg_ctl", "-D", data, "-m", "immediate", "-w", "stop") }}
		if mode == combinedMode {
			o.stopped = combinedPhase(t, ctx, step.name, data)
		} else if step.name == "after-cleanup" {
			journalWorld(t, "restart", o)
			// Startup has purged both original batches. Force a further WAL
			// recovery before observing the table or allowing another login.
			o.stop()
			o.stopped = true
		} else {
			journalWorld(t, step.name, o)
		}
		if o.stopped && failover {
			// Confirm that the old primary is down before promoting the standby.
			if _, e := os.Stat(filepath.Join(data, "postmaster.pid")); !os.IsNotExist(e) {
				t.Fatal("old primary still running")
			}
			selectNode(replicaPort)
			db = openBotWorldDB(t, journalDB, nil)
			before := readReplica(t, db, true, replicaPort)
			if mode == combinedMode {
				checkCombined(t, db, step.name)
			}
			must(db.Close())
			call("pg_ctl", "-D", replica, "-w", "promote")
			db = openBotWorldDB(t, journalDB, nil)
			after := readReplica(t, db, false, replicaPort)
			if !before.equal(after) {
				t.Fatal("journal or inventory changed during promotion")
			}
			var next string
			must(db.QueryRowContext(ctx, "SELECT left(pg_walfile_name(pg_current_wal_lsn()),8)").Scan(&next))
			if next == timeline {
				t.Fatal("promotion did not change timeline")
			}
			t.Logf("promoted %s -> %s, identical journal and %d inventory rows", timeline, next, len(after.items))
			must(db.Close())
			data, port = replica, replicaPort
			replica = ""
		} else if o.stopped {
			start(data, port)
		}
		db = openBotWorldDB(t, journalDB, nil)
		if mode == combinedMode {
			checkCombined(t, db, step.name)
			if !o.stopped {
				checkSync(t, db, port)
				current := readReplica(t, db, false, port)
				if step.name == "again" && !final.equal(current) {
					t.Fatal("inventory or journal changed after relogin")
				}
				final = current
				selectNode(replicaPort)
				standby := openBotWorldDB(t, journalDB, nil)
				checkCombined(t, standby, step.name)
				if !current.equal(readReplica(t, standby, true, replicaPort)) {
					t.Fatal("standby diverged")
				}
				must(standby.Close())
				selectNode(port)
			}
			must(db.Close())
			continue
		}
		var pending, done, coins, materials, gear, bad int
		must(db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE delivered_at IS NULL),count(delivered_at) FROM public.local_loot_journal`).Scan(&pending, &done))
		must(db.QueryRowContext(ctx, `SELECT sum(quantity) FILTER(WHERE item_id=57),sum(quantity) FILTER(WHERE item_id=1870),count(DISTINCT object_id) FILTER(WHERE item_id=1), count(*) FILTER(WHERE item_id=1 AND quantity<>1) FROM interlude_items`).Scan(&coins, &materials, &gear, &bad))
		t.Logf("%s immediate=%t pending=%d done=%d adena=%d materials=%d equipment=%d", step.name, o.stopped, pending, done, coins, materials, gear)
		if pending != step.pending || done != step.done || coins != 30000*step.rounds || materials != 9000*step.rounds || gear != 3000*step.rounds || bad != 0 {
			t.Fatal("inventory mismatch after database crash")
		}
		rows, e := db.QueryContext(ctx, "SELECT object_id,character_id,item_id FROM interlude_items WHERE item_id IN (1,57,1870)")
		must(e)
		current := map[int32]identity{}
		for rows.Next() {
			var id int32
			var v identity
			must(rows.Scan(&id, &v.owner, &v.item))
			current[id] = v
		}
		must(rows.Err())
		must(rows.Close())
		for id, v := range objects {
			if current[id] != v {
				t.Fatal("inventory identity changed", id)
			}
		}
		objects = current
		if step.name == "restart" && done == 2 {
			_, e = db.ExecContext(ctx, "UPDATE public.local_loot_journal SET delivered_at=now()-interval '25 hours' WHERE delivered_at IS NOT NULL")
			must(e)
		}
		must(db.Close())
	}
	if failover {
		return
	}
	output, err := os.ReadFile(log)
	must(err)
	if n := strings.Count(string(output), "automatic recovery in progress"); n != 4 {
		t.Fatalf("expected 4 PostgreSQL recovery events, got %d: %s", n, output)
	}
	t.Log("PostgreSQL confirmed four WAL recoveries")
}

func checkJournalCleanup(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancelTest := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancelTest()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	_, err := db.ExecContext(ctx, `UPDATE public.local_loot_journal SET created_at=now()-interval '72 hours';
 INSERT INTO public.local_loot_journal(batch,plan,delivered_at)
 SELECT 'expired-'||i,'x',now()-interval '25 hours' FROM generate_series(1,1003) i`)
	must(err)
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, "SELECT 1 FROM public.local_loot_journal WHERE batch='expired-1' FOR UPDATE")
	must(err)
	counts := func() int {
		var pending, fresh, old int
		must(db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE delivered_at IS NULL),count(*) FILTER(WHERE delivered_at IS NOT NULL AND batch NOT LIKE 'expired-%'),count(*) FILTER(WHERE batch LIKE 'expired-%') FROM public.local_loot_journal`).Scan(&pending, &fresh, &old))
		if pending != 1 || fresh != 1 {
			t.Fatal("cleanup removed protected row", pending, fresh)
		}
		return old
	}
	sweepLoot(ctx, db)
	if n := counts(); n != 3 {
		t.Fatal("cleanup batch limit", n)
	}
	sweepLoot(ctx, db)
	if n := counts(); n != 1 {
		t.Fatal("locked row skipped", n)
	}
	must(tx.Rollback())
	stop := startLootSweeper(ctx, db, 20*time.Millisecond)
	defer stop()
	deadline := time.Now().Add(3 * time.Second)
	for counts() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("periodic cleanup did not resume")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Log("cleaned 1003 expired batches, protected old pending, recent delivery and locked row")
}
