package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"l2solo"
	"l2solo/internal/interlude"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

type publicWorld struct {
	ID       int32        `json:"id"`
	Name     string       `json:"name"`
	Snapshot *publicStats `json:"snapshot"`
}

type publicStats struct {
	At      time.Time `json:"at"`
	Players int       `json:"players"`
	NPCs    int       `json:"npcs"`
	Alive   int       `json:"alive"`
	Dead    int       `json:"dead"`
	Ground  int       `json:"ground"`
	Minutes int32     `json:"minutes"`
}

func publicSnapshot(id int32, s interlude.WorldSnapshot) *publicStats {
	if s.Server != id || s.Cells == nil || time.Since(s.At).Abs() > 10*time.Second {
		return nil
	}
	stats := &publicStats{At: s.At, Players: s.Online, Ground: s.Ground, Minutes: s.Minutes}
	for _, cell := range s.Cells {
		stats.NPCs += cell.NPCs
		stats.Alive += cell.Alive
		stats.Dead += cell.Dead
	}
	return stats
}

type publicPortal struct {
	dir      string
	auth     *auth
	db       *sql.DB
	accounts *login.Service
	worlds   atomic.Pointer[[]publicWorld]
}

// Poll once per interval, irrespective of visitor count. ID and port come from
// the trusted directory, never from browser parameters or request headers.
func (p *publicPortal) refresh(parent context.Context, q *storage.Queries) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	rows, err := q.ListServers(ctx)
	if err != nil {
		p.worlds.Store(nil)
		return
	}
	rows = slices.DeleteFunc(rows, func(row storage.ListServersRow) bool { return row.Chronicle != "interlude" })
	list := make([]publicWorld, len(rows))
	var wg sync.WaitGroup
	for index, row := range rows {
		list[index] = publicWorld{ID: row.ID, Name: row.Name}
		if target, ok := workerTarget(row.ID, row.Port); ok {
			wg.Go(func() {
				var snap interlude.WorldSnapshot
				if target.read(ctx, worldClient, "/snapshot", 2<<20, &snap) {
					list[index].Snapshot = publicSnapshot(row.ID, snap)
				}
			})
		}
	}
	wg.Wait()
	p.worlds.Store(&list)
}

func (p *publicPortal) register(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != p.auth.origin {
		w.WriteHeader(403)
		return
	}
	f, ok := p.auth.lookup(r, playerCookie, false)
	if !ok {
		w.WriteHeader(401)
		return
	}
	var b struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeForm(w, r, &b) || !gameLogin.MatchString(b.Username) || !gamePassword.MatchString(b.Password) {
		w.WriteHeader(400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	password := []byte(b.Password)
	defer clear(password)
	err := p.link(ctx, f.subject, b.Username, password)
	switch {
	case err == nil:
		w.WriteHeader(201)
	case errors.Is(err, login.ErrDuplicate):
		w.WriteHeader(409)
	case errors.Is(err, login.ErrDenied):
		w.WriteHeader(400)
	case errors.Is(err, login.ErrBusy):
		w.WriteHeader(429)
	default:
		slog.Warn("portal registration unavailable")
		w.WriteHeader(503)
	}
}

var portalFiles = []string{
	"Patch-Interlude.json", "Patch-Interlude.zip", "Patch-HighFive.json", "Patch-HighFive.zip",
	"Solo-Interlude.zip", "Solo-HighFive.zip", "Interlude-Mac.zip", "Solo746-Windows.zip", "Interlude-C6.zip", "HighFive-5.zip"}

func clientDigest(name string) string {
	var key string
	switch name {
	case "Interlude-C6.zip":
		key = "PORTAL_INTERLUDE_SHA256"
	case "HighFive-5.zip":
		key = "PORTAL_HF5_SHA256"
	default:
		return ""
	}
	sum := strings.ToLower(os.Getenv(key))
	if _, err := hex.DecodeString(sum); err != nil || len(sum) != 64 {
		return ""
	}
	return sum
}

func (p *publicPortal) available(name string) bool {
	if (name == "Interlude-C6.zip" || name == "HighFive-5.zip") && clientDigest(name) == "" {
		return false
	}
	if p.dir == "" {
		return false
	}
	info, err := os.Lstat(filepath.Join(p.dir, name))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func (p *publicPortal) handler() http.Handler {
	mux := http.NewServeMux()
	p.authRoutes(mux)
	files := http.FileServerFS(mustPortalFS())
	for _, path := range []string{"/{$}", "/portal.css", "/portal.js", "/aden.svg"} {
		mux.Handle("GET "+path, files)
	}
	for _, route := range []string{"GET /observer", "GET /observer/{$}"} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, worldOrigin+"/", http.StatusFound)
		})
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("GET /api/worlds", func(w http.ResponseWriter, r *http.Request) {
		list := p.worlds.Load()
		if list == nil {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(*list)
	})
	mux.HandleFunc("GET /api/releases", func(w http.ResponseWriter, _ *http.Request) {
		available := map[string]bool{}
		for _, name := range portalFiles {
			available[name] = p.available(name)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(available)
	})
	for _, name := range portalFiles {
		if name == "Interlude-C6.zip" || name == "HighFive-5.zip" {
			mux.HandleFunc("GET /download/"+name+".sha256", func(w http.ResponseWriter, r *http.Request) {
				if !p.available(name) {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte(clientDigest(name)))
			})
		}
		mux.HandleFunc("GET /download/"+name, func(w http.ResponseWriter, r *http.Request) {
			if !p.available(name) {
				http.NotFound(w, r)
				return
			}
			serveArchive(w, r, p.dir, name)
		})
	}
	limit := rate.NewLimiter(rate.Every(2*time.Second), 6)
	mux.HandleFunc("POST /api/register", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		p.register(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}

func mustPortalFS() fs.FS {
	files, err := fs.Sub(l2solo.Assets, "web/portal")
	if err != nil {
		panic(err)
	}
	return files
}

func runPortal(ctx context.Context, db *sql.DB) error {
	accounts, err := login.New(db)
	if err != nil {
		return err
	}
	addr := os.Getenv("PORTAL_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8091"
	}
	p := &publicPortal{dir: os.Getenv("PORTAL_RELEASE_DIR"), db: db, auth: &auth{origin: "https://l2.etk3.xyz", issuer: "https://auth.etk3.xyz/realms/l2-players", client: "l2-portal", sessions: map[string]ticket{}, flows: map[string]ticket{}}, accounts: accounts}
	server := http.Server{Addr: addr, Handler: p.handler(), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for run.Err() == nil {
			p.refresh(run, storage.New(db))
			select {
			case <-run.Done():
				return
			case <-ticker.C:
			}
		}
	})
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
		stop, finish := context.WithTimeout(context.Background(), 8*time.Second)
		defer finish()
		err = server.Shutdown(stop)
	case err = <-done:
	}
	cancel()
	wg.Wait()
	return err
}
