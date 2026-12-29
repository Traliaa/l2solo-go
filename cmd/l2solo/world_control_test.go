package main

import (
	"context"
	"database/sql"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

// Re-exec the test binary as a real worker, including under -race.
func TestMain(m *testing.M) {
	if (len(os.Args) == 2 && os.Args[1] == "login-worker") || (len(os.Args) == 3 && os.Args[1] == "world-worker") {
		main()
		return
	}
	os.Exit(m.Run())
}

func testWorldControl(t *testing.T, db *sql.DB, dsn string) {
	ctx := t.Context()
	conn, err := managerSession(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseManager(conn)
	if other, err := managerSession(ctx, db); err == nil {
		releaseManager(other)
		t.Fatal("second manager acquired the lock")
	}
	q := storage.New(conn)
	if err := q.BootstrapWorld(ctx, 11); err != nil {
		t.Fatal(err)
	}
	rows, err := q.WorldCommands(ctx)
	if err != nil || len(rows) != 3 || rows[2].Wanted {
		t.Fatal("bootstrap must preserve explicit stop", rows, err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE game_servers SET runtime_state='online', reported_at=now()-interval '16 seconds' WHERE id=11"); err != nil {
		t.Fatal(err)
	}
	list, err := q.ListServers(ctx)
	if err != nil || len(list) != 4 || list[2].Online || list[2].State != "unavailable" {
		t.Fatal(list, err)
	}
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Log("set TEST_CT0_0127 for live world listeners")
		return
	}
	t.Setenv("CT0_DATAPACK", root)
	t.Setenv("GEODATA_DIR", "")
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	listen := func(port string) net.Listener {
		ln, e := net.Listen("tcp4", "127.0.0.1:"+port)
		if e != nil {
			t.Fatal(e)
		}
		return ln
	}
	loginLN := listen("0")
	loginAddr := loginLN.Addr().String()
	_ = loginLN.Close()
	runtime, err := runtimeDir(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m := worldManager{dir: runtime, loginAddr: loginAddr, cfg: cfg, host: "127.0.0.1", loading: make(chan struct{}, 1)}
	run, cancel := context.WithCancel(ctx)
	accounts, err := login.New(db)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() { m.superviseLogin(run); done <- nil }()
	handshake := func() {
		c, e := net.DialTimeout("tcp4", loginAddr, time.Second)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = c.Close() }()
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		if _, e = io.ReadFull(c, make([]byte, 194)); e != nil {
			t.Fatal(e)
		}
	}
	go func() { done <- m.manage(run, q) }()
	defer func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}()
	set := func(id int, port int, running bool) {
		if _, e := db.ExecContext(ctx, "UPDATE game_servers SET port=$2,wanted=$3,command_revision=command_revision+1 WHERE id=$1", id, port, running); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(id int, state string) {
		deadline := time.Now().Add(45 * time.Second)
		for {
			var got string
			if e := db.QueryRowContext(ctx, "SELECT runtime_state FROM game_servers WHERE id=$1", id).Scan(&got); e != nil {
				t.Fatal(e)
			}
			if got == state {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("world %d: %s, expected %s", id, got, state)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	first, second := listen("7780"), listen("7781")
	defer func() { _ = first.Close(); _ = second.Close() }()
	a, b := first.Addr().(*net.TCPAddr).Port, second.Addr().(*net.TCPAddr).Port
	_ = first.Close()
	set(3, a, true)
	set(9, b, true)
	wait(3, "online")
	wait(9, "failed")
	_ = second.Close()
	set(9, b, true)
	wait(9, "online")
	site := siteData(db, nil, &worldCatalog{})
	checkObserver := func(id string, status int) {
		t.Helper()
		for _, route := range []string{"snapshot", "actors", "heroes"} {
			w := httptest.NewRecorder()
			site.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/"+route+"?server_id="+id, nil))
			if w.Code != status {
				t.Fatalf("world %s %s: got %d want %d", id, route, w.Code, status)
			}
		}
	}
	checkObserver("3", 200)
	checkObserver("9", 200)
	checkObserver("11", 503)
	if len(m.online()) != 2 {
		t.Fatal("expected 2 worlds")
	}
	handshake()
	process := func(id int32) WorkerInfo {
		value, ok := m.processes.Load(id)
		if !ok {
			t.Fatalf("missing worker %d", id)
		}
		return value.(WorkerInfo)
	}
	kill := func(info WorkerInfo) error {
		current, err := m.dir.inspect(info.Row.ID)
		if err != nil || current.Instance != info.Instance {
			t.Fatal("worker changed before crash test", err)
		}
		proc, err := os.FindProcess(info.PID)
		if err != nil {
			return err
		}
		defer func() { _ = proc.Release() }()
		return proc.Kill()
	}
	crashed, survivor := process(3), process(9)
	if crashed.PID == survivor.PID || crashed.PID == os.Getpid() || survivor.PID == os.Getpid() {
		t.Fatal("workers not isolated")
	}
	oldLogin := m.loginProcess.Load()
	if oldLogin == nil {
		t.Fatal("login not started")
	}
	t.Logf("supervisor=%d login=%d world3=%d world9=%d", os.Getpid(), oldLogin.PID, crashed.PID, survivor.PID)
	dir, err := accounts.OpenDirectory(ctx, "alice", []byte("only-for-tests"))
	if err != nil {
		t.Fatal(err)
	}
	servers, err := dir.Servers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	routes := loginRoutes{dir: runtime}
	if data, err := routes.List(servers); err != nil || len(data) < 3 || data[1] != byte(len(servers)) {
		t.Fatal(data, err)
	}
	ticket := func(id byte) []byte {
		return routes.Ticket(servers, id, "alice", dir, []byte{1, 2, 3, 4, 5, 6, 7, 8})
	}
	if len(ticket(3)) != 9 || len(ticket(9)) != 9 {
		t.Fatal("worker ticket issuance failed")
	}
	connected, err := net.DialTimeout("tcp4", second.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connected.Close() }()
	if err := kill(*oldLogin); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for m.loginProcess.Load() == nil || m.loginProcess.Load() == oldLogin {
		if time.Now().After(deadline) {
			t.Fatal("login did not restart")
		}
		if process(3) != crashed || process(9) != survivor {
			t.Fatal("login failure restarted worlds")
		}
		time.Sleep(50 * time.Millisecond)
	}
	handshake()
	_ = connected.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, err := connected.Read(make([]byte, 1)); !os.IsTimeout(err) {
		t.Fatal("login restart closed game connection", err)
	}
	if len(ticket(9)) != 9 {
		t.Fatal("surviving world could not issue ticket")
	}
	if err := kill(crashed); err != nil {
		t.Fatal(err)
	}
	wait(3, "failed")
	handshake()
	if process(9) != survivor || ticket(3) != nil || len(ticket(9)) != 9 {
		t.Fatal("crash affected login routing")
	}
	peer, err := net.DialTimeout("tcp4", second.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = peer.Close()
	wait(3, "online")
	if process(3) == crashed || process(9) != survivor || len(ticket(3)) != 9 {
		t.Fatal("restart affected other world")
	}
	if _, err := db.ExecContext(ctx, "UPDATE player_accounts SET revision=revision+1 WHERE username='alice'"); err != nil {
		t.Fatal(err)
	}
	if ticket(9) != nil {
		t.Fatal("revoked session issued a ticket")
	}
	active, e := net.DialTimeout("tcp4", first.Addr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = active.Close() }()
	set(3, a, false)
	wait(3, "offline")
	checkObserver("3", 503)
	checkObserver("9", 200)
	_ = active.SetReadDeadline(time.Now().Add(time.Second))
	if _, e := active.Read(make([]byte, 1)); e == nil || os.IsTimeout(e) {
		t.Fatal("connected player not disconnected", e)
	}
	handshake()
	if ids := m.online(); len(ids) != 1 || ids[0] != 9 {
		t.Fatal(ids)
	}
	if c, e := net.DialTimeout("tcp4", first.Addr().String(), time.Second); e == nil {
		_ = c.Close()
		t.Fatal("stopped port still open")
	}
	if err := kill(survivor); err != nil {
		t.Fatal(err)
	}
	wait(9, "failed")
	if n, err := storage.New(db).RequestWorld(ctx, storage.RequestWorldParams{ServerID: 9, Expected: 2, Running: false, Actor: "owner"}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	wait(9, "offline")
	time.Sleep(4 * time.Second)
	if _, ok := m.processes.Load(int32(9)); ok {
		t.Fatal("manual stop did not cancel retry")
	}
	handshake()
}

func TestRestartDelay(t *testing.T) {
	var delay time.Duration
	for _, want := range []int{3, 6, 12, 24, 48, 60, 60} {
		delay = restartDelay(delay, time.Second)
		if delay != time.Duration(want)*time.Second {
			t.Fatalf("delay %v, want %d seconds", delay, want)
		}
	}
	if restartDelay(delay, 5*time.Minute) != 3*time.Second {
		t.Fatal("stable run did not reset backoff")
	}
}
