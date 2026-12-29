package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"l2solo/internal/interlude"
	"l2solo/internal/login"
)

func testSite() *publicPortal {
	return &publicPortal{auth: &auth{origin: "https://l2.etk3.xyz", sessions: map[string]ticket{}, flows: map[string]ticket{}}}
}

func TestPublicSurface(t *testing.T) {
	p := testSite()
	p.dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(p.dir, "HighFive-5.zip"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORTAL_HF5_SHA256", "")
	frame := interlude.WorldSnapshot{Server: 2, At: time.Now(), Online: 1, Cells: []interlude.WorldCell{{X: 500, Y: 720, NPCs: 34, Alive: 67}}}
	if publicSnapshot(1, frame) != nil {
		t.Fatal("cross-world statistics")
	}
	p.worlds.Store(&[]publicWorld{{ID: 2, Name: "Solo 2", Snapshot: publicSnapshot(2, frame)}})
	frame.At = time.Now().Add(-30 * time.Second)
	if publicSnapshot(2, frame) != nil {
		t.Fatal("stale statistics")
	}
	h := p.handler()
	for path, code := range map[string]int{"/": 200, "/portal.css": 200, "/api/worlds": 200, "/api/me": 200, "/api/directory": 404, "/api/directory/gm": 404, "/world/api/heroes": 404, "/index.html": 404, "/download/other.zip": 404, "/download/HighFive-5.zip": 404, "/auth/callback?code=fake": 303} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != code {
			t.Errorf("%s got %d", path, w.Code)
		}
		if path == "/" && (strings.Contains(w.Body.String(), "подтвердите почту") || !strings.Contains(w.Body.String(), "без почты")) {
			t.Fatal("incorrect login instructions")
		}
		if path == "/api/worlds" && (strings.Contains(w.Body.String(), "cells") || !strings.Contains(w.Body.String(), `"npcs":34`)) {
			t.Fatal(w.Body.String())
		}
	}
}

func testPortal(t *testing.T, db *sql.DB) {
	p := testSite()
	p.db = db
	var err error
	p.accounts, err = login.New(db)
	if err != nil {
		t.Fatal(err)
	}
	p.auth.sessions["one"] = ticket{subject: "test-portal-1", expires: time.Now().Add(time.Minute)}
	p.auth.sessions["two"] = ticket{subject: "test-portal-2", expires: time.Now().Add(time.Minute)}
	h := p.handler()
	create := func(cookie, origin, name string, code int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/register", strings.NewReader(`{"username":"`+name+`","password":"testing-only"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.AddCookie(&http.Cookie{Name: playerCookie, Value: cookie})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("expected %d, got %d", code, w.Code)
		}
	}
	origin := p.auth.origin
	create("one", "https://other.invalid", "portalqa", 403)
	create("", origin, "portalqa", 401)
	create("one", origin, "name_is_far_too_long", 400)
	create("one", origin, "PortalQA", 201)
	create("two", origin, "portalqa", 409)
	create("one", origin, "secondqa", 409)
	if _, err = p.accounts.OpenDirectory(t.Context(), "portalqa", []byte("testing-only")); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRowContext(t.Context(), "SELECT count(*) FROM player_accounts WHERE username='secondqa'").Scan(&count); err != nil || count != 0 {
		t.Fatal("orphaned account", err)
	}
	// Exercise the identity guard on 059 even with newer loot migrations.
	if err = goose.DownTo(db, "migrations", 59); err != nil {
		t.Fatal(err)
	}
	if err = goose.Down(db, "migrations"); err == nil || !strings.Contains(err.Error(), "preserve linked Keycloak profiles") {
		t.Fatal("unsafe identity downgrade")
	}
	if _, err = db.ExecContext(t.Context(), "DELETE FROM player_identities WHERE subject='test-portal-1'"); err != nil {
		t.Fatal(err)
	}
}

func TestPortalUpdateRoutes(t *testing.T) {
	p := testSite()
	p.dir = t.TempDir()
	srv := httptest.NewServer(p.handler())
	defer srv.Close()
	for _, tc := range []struct {
		name, kind string
		code       int
	}{
		{"Patch-Interlude.json", "application/json", 200},
		{"Patch-HighFive.zip", "application/zip", 200},
		{"Patch-Other.zip", "", 404},
		{"portal-patch.pem", "", 404},
	} {
		if err := os.WriteFile(filepath.Join(p.dir, tc.name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		res, err := srv.Client().Get(srv.URL + "/download/" + tc.name)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.code || (tc.kind != "" && res.Header.Get("Content-Type") != tc.kind) {
			t.Fatalf("%s: %d %v", tc.name, res.StatusCode, res.Header)
		}
	}
}

func TestPortalObserverRedirect(t *testing.T) {
	h := testSite().handler()
	for _, path := range []string{"/observer", "/observer/", "/observer?server=2&next=https://example.com"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest(method, "https://l2.etk3.xyz"+path, nil))
			if res.Code != http.StatusFound || res.Header().Get("Location") != "https://l2-world.etk3.xyz/" {
				t.Fatalf("%s %s: %d %v", method, path, res.Code, res.Header())
			}
		}
	}
}
