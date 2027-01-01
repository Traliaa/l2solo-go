package interlude

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Each scenario gets a new cluster. The child process keeps t.Setenv, goose
// and game singletons local, while all cases reuse this compiled test binary.
func TestBartzPostgresMatrix(t *testing.T) {
	if os.Getenv("TEST_BARTZ_MATRIX") != "1" {
		t.Skip("requires local PostgreSQL 17 tools and TEST_BARTZ_MATRIX=1")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	initdb, err := exec.LookPath("initdb")
	if err != nil {
		t.Fatal(err)
	}
	ctl, err := exec.LookPath("pg_ctl")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{initdb, ctl} {
		v, err := exec.Command(tool, "--version").CombinedOutput()
		if err != nil || !strings.Contains(string(v), "PostgreSQL) 17.") {
			t.Fatalf("expected PostgreSQL 17: %s %v", v, err)
		}
	}
	slots := make(chan struct{}, 3)
	for _, scenario := range []string{
		"ROSTER", "QA_PATHS",
		"OFFER", "STORY", "THREAD",
		"CAPTAIN", "RUMOR_NET", "STREET",
		"FOLLOW", "RETURN", "PURCHASE",
		"JOURNEY", "AID", "REPLY",
		"RECRUIT_DESK", "RUMORS", "SQUARE",
		"PUBLIC_PARTY", "STANDING", "NEIGHBOURS",
		"FIELD_DEFENSE", "WITNESS", "BAZAAR", "BAZAAR+BID",
		"HUNT_LESSON", "OFFICER", "RECIPE_DEPOT",
		"TOWN_NAMES", "BANTER", "MARKET_TRIP",
		"RAID_MODEL", "TREASURY+CLAN_KIT", "PEER+GEAR_DEAL",
		"STALL_TIMEOUT", "CLAN_FUND+CLAN_CREW", "STALLS+COUNTER", "STALLS+BID+COUNTER",
		"URGENT", "TREASURY+CLAN_REVIEW", "STALLS+PEER_BALANCE",
		"SPELL_FLOW", "CLAN_FUND+CLAN_ROLES", "STALLS+MARKET_LINK",
		"NAVIGATOR", "TREASURY+CLAN_RECOVERY", "STALLS+TRADE_WAIT", "STALLS+BID+TRADE_WAIT",
		"PLACE", "CLAN_REGULARS", "STALLS+STALL_AUDIT", "STALLS+BID+STALL_AUDIT",
		"NEARBY", "CLAN_FUND+CLAN_BOTS_ONLY", "STALLS+BID+WALLET_TALK",
		"TRAVEL_LOG", "TREASURY+CLAN_SIEGE_WINDOW", "STALLS+COMPETITION+GIRAN_SALE",
		"TERMS", "CLAN_FUND+CLAN_GUARD", "STALLS+LAST_OFFER",
		"FOOTPATH", "CLAN_FUND+CLAN_BUDGET", "STALLS+SHOT_TRADE",
		"PACT", "ROUTINE", "STALLS+GEAR_TALK",
		"COALITION+RAID_TRAVEL+TRAIL", "LEDGER+SCHEDULE", "STALLS+SURVEY", "STALLS+BID+SURVEY",
		"REFERRAL", "INTEREST", "STALLS+WORDS", "STALLS+BID+WORDS",
		"MEETUPS", "PROMISE", "STALLS+TOTALS", "STALLS+BID+TOTALS",
		"ARRIVAL", "RECRUIT", "SITE",
		"CONTACT", "CLAN_STATUS", "SHIFT", "SHIFT+BID",
		"OUTING", "AVAILABILITY", "TRADETALK", "TRADETALK+BID",
		"COACH+MASS", "COACH+COALITION", "COACH", "ESCORT", "AFTER", "AFTER+BID",
		"ROUTE", "RESTOCK", "PRODUCTION",
		"SUPPLY", "SPECIALTY", "COALITION", "DEMAND",
		"COALITION+VETO", "COALITION+RAID_TRAVEL", "COALITION+RAID_TRAVEL+REGROUP",
		"LEDGER", "LEDGER+AMMO=ss", "LEDGER+AMMO=sps", "LEDGER+AMMO=arrow",
		"RAID_BUY", "RAID_BUY+MASS", "RAID_KIT+MASS+RAID_TRAVEL", "MASS",
		"TREASURY", "CLAN_CREATE", "CLAN_FUND", "CLAN_GROWTH", "PEER",
		"STALLS", "STALLS+BID", "RESALE", "RESALE+TRANSFER", "COMPETITION", "COMPETITION+BID",
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			runBartzCluster(t, initdb, ctl, binary, scenario)
		})
	}
}

func runBartzCluster(t *testing.T, initdb, ctl, binary, scenario string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "bartz-pg-")
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(dir, "data")
	logFile := filepath.Join(dir, "server.log")
	password := rand.Text()
	env := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		if !strings.HasPrefix(key, "TEST_") && !strings.HasPrefix(key, "L2SOLO_") && !strings.HasPrefix(key, "PG") && key != "DATABASE_URL" {
			env = append(env, entry)
		}
	}
	clean := func(b []byte) string { return strings.ReplaceAll(string(b), password, "***") }
	run := func(tool string, args ...string) {
		t.Helper()
		c := exec.Command(tool, args...)
		c.Env = env
		// On Windows the postmaster can inherit pg_ctl's handles. A
		// CombinedOutput pipe would wait for shutdown before returning.
		path := filepath.Join(dir, "tools.log")
		f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			t.Fatal(e)
		}
		c.Stdout, c.Stderr = f, f
		e = c.Run()
		if closeErr := f.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if e != nil {
			out, _ := os.ReadFile(path)
			log, _ := os.ReadFile(logFile)
			t.Fatalf("%s %v\n%s\n%s", filepath.Base(tool), e, clean(out), clean(log))
		}
	}
	// Only remove the directory allocated here. On a failed stop keep the
	// cluster for inspection instead of removing a running server's files.
	defer func() {
		if _, e := os.Stat(filepath.Join(data, "postmaster.pid")); !os.IsNotExist(e) {
			t.Errorf("cluster may still be running in %s", dir)
			return
		}
		if e := os.RemoveAll(dir); e != nil {
			t.Error(e)
		}
	}()
	pw := filepath.Join(dir, "init-password")
	if err = os.WriteFile(pw, []byte(password+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run(initdb, "-D", data, "-E", "UTF8", "--locale=C", "-U", "postgres", "-A", "scram-sha-256", "--pwfile="+pw, "--no-sync")
	if err = os.Remove(pw); err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil || port == 5432 {
		t.Fatalf("temporary port %d: %v", port, err)
	}
	run(ctl, "-D", data, "-l", logFile, "-o", "-h 127.0.0.1 -p "+strconv.Itoa(port)+" -F -c shared_buffers=16MB -c max_connections=30", "-w", "start")
	defer run(ctl, "-D", data, "-m", "fast", "-w", "stop")
	dsn := fmt.Sprintf("postgres://postgres:%s@127.0.0.1:%d/postgres?sslmode=disable", password, port)
	env = append(env, "TEST_TRIO_DB="+dsn)
	for _, flag := range strings.Split(scenario, "+") {
		name, val, ok := strings.Cut(flag, "=")
		if !ok {
			val = "1"
		}
		env = append(env, "TEST_TRIO_"+name+"="+val)
	}
	test := func(name string) {
		t.Helper()
		cmd := exec.Command(binary, "-test.run=^"+name+"$", "-test.v", "-test.timeout=180s")
		cmd.Env = env
		out, e := cmd.CombinedOutput()
		msg := clean(out)
		if e != nil || !strings.Contains(msg, "--- PASS: "+name+" (") {
			t.Fatalf("%s %v\n%s", name, e, msg)
		}
		for _, line := range strings.Split(msg, "\n") {
			if strings.Contains(line, "_test.go:") {
				t.Log(strings.TrimSpace(line))
			}
		}
	}
	if scenario == "QA_PATHS" {
		env = append(env, "TEST_QA_PATHS_DIR="+data)
		test("TestQAPathsPostgres")
		return
	}
	test("TestWorldOneTrio")
	if scenario == "ROSTER" {
		env = append(env, "TEST_BOT_POTION_DB="+dsn)
		test("TestBotPotionPostgres")
		env = append(env, "TEST_BOT_REJOIN_DB="+dsn)
		test("TestBotInterruptedLootPostgres")
		env = append(env, "TEST_BOT_FIELD_DB="+dsn)
		test("TestBotMysticFieldPostgres")
		env = append(env, "TEST_BOT_RECOVERY_DB="+dsn)
		test("TestBotRecoveryPostgres")
		env = append(env, "TEST_BOT_HUNT_SAVE_DB="+dsn)
		test("TestBotHuntSavePostgres")
		env = append(env, "TEST_BOT_FIRST_DB="+dsn)
		test("TestBotFirstSavePostgres")
	}
	if scenario == "CLAN_FUND" || scenario == "CLAN_FUND+CLAN_BUDGET" {
		env = append(env, "TEST_QUEST404_DB="+dsn)
		test("TestWarehousePostgres")
	}
}
