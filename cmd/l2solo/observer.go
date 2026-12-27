package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/interlude"
)

// The snapshot is anonymous. A separate route serves the live atlas. Never expose a
// generic proxy or pass browser headers to the game process.
const worldAddr = "127.0.0.1:18090"

func worldSource(g *interlude.Game) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /actors", atlasSource(g))
	limit := rate.NewLimiter(4, 8)
	mux.HandleFunc("GET /snapshot", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != worldAddr || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
			w.WriteHeader(403)
			return
		}
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(g.Observe())
	})
	return mux
}

func startWorldSource(g *interlude.Game) func() {
	ln, err := net.Listen("tcp4", worldAddr)
	if err != nil {
		slog.Warn("world observer unavailable", "error", err)
		return func() {}
	}
	srv := &http.Server{Handler: worldSource(g), ReadTimeout: 2 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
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

func serveWorldSnapshot(w http.ResponseWriter, r *http.Request, client *http.Client) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://"+worldAddr+"/snapshot", nil)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	res, err := client.Do(req)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		w.WriteHeader(503)
		return
	}
	var data interlude.WorldSnapshot
	const maxBytes = 2 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes || json.Unmarshal(body, &data) != nil || data.Server <= 0 || data.Cells == nil || time.Since(data.At).Abs() > 10*time.Second {
		w.WriteHeader(503)
		return
	}
	_ = json.NewEncoder(w).Encode(data)
}
