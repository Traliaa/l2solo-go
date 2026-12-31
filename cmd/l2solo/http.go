package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/time/rate"
	"io"
	"io/fs"
	"l2solo"
	"l2solo/internal/botconfig"
	players "l2solo/internal/login"
	"l2solo/internal/storage"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

type snapshot struct {
	Active    int
	Delivered uint64
	TickUS    int64
	Revision  int64
}
type console struct {
	confirmations worldConfirmations
	db            *sql.DB
	gateway       botconfig.Gateway
	accounts      *players.Service
	q             *storage.Queries
	start         time.Time
	enabled       bool
	settings      atomic.Pointer[storage.CurrentRow]
	live          atomic.Pointer[snapshot]
}

func (a *console) status() snapshot {
	if s := a.live.Load(); s != nil {
		return *s
	}
	return snapshot{}
}
func (a *console) handler(login *auth) http.Handler {
	mux := http.NewServeMux()
	login.routes(mux)
	files, err := fs.Sub(l2solo.Assets, "web/dist")
	if err != nil {
		panic(err)
	}
	world := http.NewServeMux()
	world.HandleFunc("GET /{$}", siteIndex)
	world.HandleFunc("GET /world/{$}", siteIndex)
	assets := http.FileServerFS(files)
	world.HandleFunc("GET /assets/{asset}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("asset")
		if strings.Contains(name, "/") || (!strings.HasPrefix(name, "world-") && !strings.HasPrefix(name, "disclose-version-")) {
			http.NotFound(w, r)
			return
		}
		assets.ServeHTTP(w, r)
	})
	// Public reads never share the panel's session middleware or rate budget.
	guestLimit := rate.NewLimiter(100, 160)
	slots := make(chan struct{}, 16)
	guest := func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > 2048 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/world/api/actors", "/world/api/snapshot", "/world/api/heroes":
			// Never fall back to the legacy single-world target for guests.
			if r.URL.Query().Get("server_id") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		if !guestLimit.Allow() {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		siteProxy(w, r)
	}
	for _, name := range []string{"servers", "snapshot", "actors", "heroes", "meta", "catalog", "media", "hf5"} {
		world.HandleFunc("GET /world/api/"+name, guest)
	}
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if _, err := a.q.Current(ctx); err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: "simulation_active_agents", Help: "Active couriers"}, func() float64 { return float64(a.status().Active) }))
	metrics := promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
	limit := rate.NewLimiter(20, 40)
	private := func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		user, ok := login.lookup(r, sessionName, false)
		if !ok {
			w.WriteHeader(401)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/world/api/") {
			siteProxy(w, r)
			return
		}
		if r.URL.Path == "/observer/api/snapshot" {
			w.Header().Set("Content-Type", "application/json")
			legacyTarget.snapshot(w, r, worldClient)
			return
		}
		admin := user.admin
		if r.URL.Path == "/metrics" {
			metrics.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" || r.Method == "PUT" {
			if !admin || r.Header.Get("Origin") != login.origin {
				w.WriteHeader(403)
				return
			}
		}
		if r.URL.Path == "/api/directory/gm" {
			if !admin || user.subject == "" {
				w.WriteHeader(403)
				return
			}
			a.gmAccess(ctx, w, r, user.subject)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/bots") {
			if !admin {
				w.WriteHeader(403)
				return
			}
			if r.URL.Path == "/api/bots/runtime" {
				a.botRuntime(ctx, w)
				return
			}
			a.bots(ctx, w, r, user.subject)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/directory") {
			a.directory(ctx, w, r, user.subject, admin)
			return
		}
		if r.Method == "PUT" {
			a.save(ctx, w, r, user.subject)
			return
		}
		cfg, err := a.q.Current(ctx)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		history, err := a.q.History(ctx)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"settings": cfg, "history": history, "simulation": a.status(), "enabled": a.enabled, "admin": admin, "uptime": int(time.Since(a.start).Seconds()), "goroutines": runtime.NumGoroutine(), "version": "0.4.1"}); err != nil {
			return
		}
	}
	mux.HandleFunc("GET /world/{$}", siteIndex)
	mux.HandleFunc("GET /world/api/", private)
	mux.HandleFunc("GET /observer/api/snapshot", private)
	mux.HandleFunc("GET /observer/{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/#observer", http.StatusFound) })
	mux.HandleFunc("GET /api/bots", private)
	mux.HandleFunc("GET /api/bots/runtime", private)
	mux.HandleFunc("PUT /api/bots", private)
	mux.HandleFunc("POST /api/bots/test", private)
	mux.HandleFunc("GET /api/directory", private)
	mux.HandleFunc("GET /api/directory/gm", private)
	mux.HandleFunc("PUT /api/directory/gm", private)
	mux.HandleFunc("POST /api/directory/players", private)
	mux.HandleFunc("PUT /api/directory/block", private)
	mux.HandleFunc("POST /api/directory/servers", private)
	mux.HandleFunc("POST /api/directory/control", private)
	mux.HandleFunc("POST /api/directory/world-action", private)
	mux.HandleFunc("GET /api/directory/servers", private)
	mux.HandleFunc("GET /metrics", private)
	mux.HandleFunc("GET /api/status", private)
	mux.HandleFunc("PUT /api/settings", private)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/world/" || r.URL.Path == "/world.html" {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		}
		if login.origin == panelOrigin {
			if "https://"+r.Host == worldOrigin {
				w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; connect-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
				world.ServeHTTP(w, r)
				return
			}
		}
		if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" && !strings.HasSuffix(login.origin, "://"+r.Host) {
			w.WriteHeader(403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func (a *console) save(ctx context.Context, w http.ResponseWriter, r *http.Request, subject string) {
	var body struct {
		Revision int64
		Agents   *int32
		Paused   *bool
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if r.Header.Get("Content-Type") != "application/json" || d.Decode(&body) != nil || d.Decode(new(any)) != io.EOF || body.Revision < 1 || body.Agents == nil || *body.Agents < 0 || *body.Agents > 3000 || body.Paused == nil {
		w.WriteHeader(400)
		return
	}
	_, err := a.q.Save(ctx, storage.SaveParams{Revision: body.Revision, Actor: subject, Agents: *body.Agents, Paused: *body.Paused})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		w.WriteHeader(409)
	case err != nil:
		w.WriteHeader(503)
	default:
		w.WriteHeader(204)
	}
}
