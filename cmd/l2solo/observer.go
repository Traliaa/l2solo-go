package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"
	"l2solo/internal/interlude"
)

// The snapshot is anonymous. A separate route serves the live atlas. Never expose a
// generic proxy or pass browser headers to the game process.
const worldAddr = "127.0.0.1:18090"

type observerTarget struct {
	id   int32
	addr string
}

var legacyTarget = observerTarget{addr: worldAddr}

// Only the five allocated Interlude slots can be contacted, always on loopback.
func workerTarget(id, port int32) (observerTarget, bool) {
	if id < 1 || id > 255 || port < 7777 || port > 7781 {
		return observerTarget{}, false
	}
	return observerTarget{id, "127.0.0.1:" + strconv.Itoa(18100+int(port)-7777)}, true
}

type heroFrame struct {
	Server int32     `json:"server"`
	Heroes []heroRow `json:"heroes"`
}

func (target observerTarget) source(g *interlude.Game, db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /actors", atlasSource(g))
	limit := rate.NewLimiter(4, 8)
	mux.HandleFunc("GET /snapshot", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(g.Observe())
	})
	if db != nil {
		mux.HandleFunc("GET /presence", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(g.Presence())
		})
		heroLimit := rate.NewLimiter(3, 6)
		mux.HandleFunc("GET /heroes", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query().Get("q")
			if len(q) > 256 || strings.ContainsRune(q, 0) || !utf8.ValidString(q) {
				w.WriteHeader(400)
				return
			}
			if !heroLimit.Allow() {
				w.WriteHeader(429)
				return
			}
			rows, err := queryHeroes(r.Context(), db, workerHeroesSQL, q)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(heroFrame{target.id, rows})
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != target.addr || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
			w.WriteHeader(403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func startWorldSource(g *interlude.Game, db *sql.DB, target observerTarget) func() {
	ln, err := net.Listen("tcp4", target.addr)
	if err != nil {
		slog.Warn("world observer unavailable", "server", target.id, "addr", target.addr, "error", err)
		return func() {}
	}
	srv := &http.Server{Handler: target.source(g, db), ReadTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
	go func() {
		if e := srv.Serve(ln); e != nil && e != http.ErrServerClosed {
			slog.Warn("observer stopped", "error", e)
		}
	}()
	return func() { _ = srv.Close() }
}

var worldClient = &http.Client{
	Timeout:       2 * time.Second,
	Transport:     &http.Transport{MaxConnsPerHost: 4, IdleConnTimeout: 10 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (target observerTarget) read(ctx context.Context, client *http.Client, path string, limit int64, out any) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+target.addr+path, nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	return err == nil && int64(len(body)) <= limit && json.Unmarshal(body, out) == nil
}

func (target observerTarget) heroes(r *http.Request, q string) ([]heroRow, bool) {
	var frame heroFrame
	if !target.read(r.Context(), worldClient, "/heroes?q="+url.QueryEscape(q), 256<<10, &frame) || frame.Server != target.id || frame.Heroes == nil || len(frame.Heroes) > 100 {
		return nil, false
	}
	return frame.Heroes, true
}

func (target observerTarget) snapshot(w http.ResponseWriter, r *http.Request, client *http.Client) {
	var data interlude.WorldSnapshot
	if !target.read(r.Context(), client, "/snapshot", 2<<20, &data) || data.Server <= 0 || (target.id != 0 && data.Server != target.id) || data.Cells == nil || time.Since(data.At).Abs() > 10*time.Second {
		w.WriteHeader(503)
		return
	}
	_ = json.NewEncoder(w).Encode(data)
}
