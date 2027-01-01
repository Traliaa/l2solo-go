package main

import (
	"context"
	"database/sql"
	"github.com/pressly/goose/v3"
	"l2solo"
	"l2solo/internal/storage"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSimulation(t *testing.T) {
	var s simulation
	for range 60 {
		s.step(1)
	}
	if s.Delivered != 1 {
		t.Fatal(s.Delivered)
	}
	for range 200 {
		s.step(0)
	}
	if s.Active != 0 || s.Delivered != 1 {
		t.Fatal("disabled couriers ran")
	}
	for range 300 {
		s.step(3000)
	}
	if s.Delivered < 3001 {
		t.Fatal(s.Delivered)
	}
}
func request(a *console, key, body string) int {
	r := httptest.NewRequest("PUT", "/api/settings", strings.NewReader(body))
	r.Header.Set("Origin", "http://example.com")
	login := testAuth()
	if key != "" {
		login.sessions["session"] = ticket{subject: "owner", admin: key == "admin", expires: time.Now().Add(time.Minute)}
		r.AddCookie(&http.Cookie{Name: sessionName, Value: "session"})
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.handler(login).ServeHTTP(w, r)
	return w.Code
}

const valid = `{"revision":1,"agents":1700,"paused":false}`

func TestAccess(t *testing.T) {
	a := new(console)
	if request(a, "observer", valid) != 403 || request(a, "", valid) != 401 {
		t.Fatal("access")
	}
	for _, bad := range []string{"{}", valid + valid, strings.Repeat(" ", 1025) + valid, strings.Replace(valid, "1700", "3001", 1), strings.Replace(valid, "1700", "-1", 1), strings.Replace(valid, "paused", "invalid", 1)} {
		if request(a, "admin", bad) != 400 {
			t.Fatal(bad)
		}
	}
}
func TestPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("use an empty disposable database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM pg_tables WHERE schemaname=current_schema()").Scan(&count); err != nil || count != 0 {
		t.Fatal("requires empty schema", err)
	}
	goose.SetBaseFS(l2solo.Assets)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if !t.Run("Wizard schema", func(t *testing.T) { testWizardSchema(t, db) }) {
		return
	}
	if !t.Run("Academy upgrade", func(t *testing.T) { testAcademyUpgrade(t, db) }) {
		return
	}
	for range 2 {
		if err := goose.Up(db, "migrations"); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("Item archive upgrade", func(t *testing.T) { testItemArchiveUpgrade(t, db) })
	t.Run("World wipe isolation", func(t *testing.T) { testWorldWipeIsolation(t, db) })
	t.Run("HF5 catalog", func(t *testing.T) { testHF5Catalog(t, db) })
	t.Run("bot profile", func(t *testing.T) { testBots(t, db) })
	t.Run("player login", func(t *testing.T) { testPlayerLogin(t, db) })
	t.Run("directory", func(t *testing.T) { testDirectory(t, db) })
	t.Run("interlude", func(t *testing.T) { testInterlude(t, db) })
	t.Run("world", func(t *testing.T) { testWorld(t, db) })
	a := &console{q: storage.New(db), enabled: true}
	initial, err := a.q.Current(t.Context())
	if err != nil || !initial.Paused {
		t.Fatal(initial, err)
	}
	a.settings.Store(&initial)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); a.run(ctx) }()
	defer func() { cancel(); <-done }()
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- request(a, "admin", valid) }()
	}
	x, y := <-results, <-results
	if min(x, y) != 204 || max(x, y) != 409 {
		t.Fatal(x, y)
	}
	rows, err := a.q.History(ctx)
	if err != nil || len(rows) != 1 || rows[0].Agents != 1700 || rows[0].Actor != "owner" {
		t.Fatal(rows, err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for a.status().Active != 1700 {
		if time.Now().After(deadline) {
			t.Fatal(a.status())
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	t.Run("world control", func(t *testing.T) { testWorldControl(t, db, dsn) })
	t.Run("world isolation", func(t *testing.T) { testWorldIsolation(t, db, dsn) })
	t.Run("warehouse isolation", func(t *testing.T) { testWarehouseIsolation(t, db) })
	t.Run("world ports", func(t *testing.T) { testWorldPorts(t, db) })
	t.Run("player portal", func(t *testing.T) { testPortal(t, db) })
	if t.Failed() {
		return
	}
	if err := goose.DownTo(db, "migrations", 40); err != nil {
		t.Fatal(err)
	}
	if err := goose.Down(db, "migrations"); err == nil {
		t.Fatal("unsafe downgrade allowed")
	}
	// Only the disposable fixtures created by this suite.
	if _, err := db.ExecContext(t.Context(), `DELETE FROM game_servers WHERE id IN (3,9,11,12);
 DROP SCHEMA world_3,world_9,world_11,world_12 CASCADE`); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownTo(db, "migrations", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.q.Current(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := goose.Down(db, "migrations"); err != nil {
		t.Fatal(err)
	}
}

func TestLoginStatusCompatibility(t *testing.T) {
	const prefix = "Solo · Interlude\nLogin Server · TCP 2106\nGame Server · "
	if got := loginStatus("2106", nil); got != prefix+"OFFLINE\n" {
		t.Fatalf("offline status %q", got)
	}
	for _, ids := range [][]int32{{1}, {2, 1}, {3}} {
		if got := loginStatus("2106", ids); got != prefix+"ONLINE · character preview\n" {
			t.Fatalf("status for %v: %q", ids, got)
		}
	}
}
