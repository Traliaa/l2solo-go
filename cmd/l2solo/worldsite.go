package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"l2solo"
)

const panelOrigin = "https://l2-admin.etk3.xyz"
const worldOrigin = "https://l2-world.etk3.xyz"

func worldSocket() string {
	if path := os.Getenv("CT0_OBSERVER_SOCKET"); path != "" {
		return path
	}
	return "/run/l2world/observer.sock"
}

var siteClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
	MaxConnsPerHost: 8, IdleConnTimeout: 15 * time.Second,
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", worldSocket())
	},
}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var mediaClient = &http.Client{Timeout: 28 * time.Second, Transport: siteClient.Transport, CheckRedirect: siteClient.CheckRedirect}

// Forward only catalog reads. Session cookies and forwarded headers stay at the OIDC boundary.
func siteProxy(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch path {
	case "/world/api/media", "/world/api/actors", "/world/api/meta", "/world/api/heroes", "/world/api/catalog", "/world/api/snapshot":
	default:
		w.WriteHeader(404)
		return
	}
	client := siteClient
	if path == "/world/api/media" {
		client = mediaClient
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", "http://observer"+path+"?"+r.URL.Query().Encode(), nil)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	w.Header().Set("Content-Type", "application/json")
	if path == "/world/api/actors" {
		sendAtlas(w, r, resp)
		return
	}
	if path == "/world/api/media" {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			w.WriteHeader(503)
			return
		}
	}
	if path == "/world/api/media" && resp.StatusCode == 200 && (resp.Header.Get("Content-Type") == "image/png" || resp.Header.Get("Content-Type") == "image/jpeg") {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func siteIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, l2solo.Assets, "web/dist/world.html")
}

// Pin the comparison to a complete L2Solo C4 snapshot. A partial list would
// incorrectly mark existing items as new.
func c4Index(path string) map[string]bool {
	raw, err := os.ReadFile(path)
	sum := sha256.Sum256(raw)
	if err != nil || hex.EncodeToString(sum[:]) != "f7a0c5f42052f350791683e0187636b7bb5e4730fa38ea724097f98c5c51f377" {
		return nil
	}
	var ids []int
	if json.Unmarshal(raw, &ids) != nil {
		return nil
	}
	codes := make(map[string]bool, len(ids))
	for _, id := range ids {
		codes[strconv.Itoa(id)] = true
	}
	return codes
}

func validCatalogFilter(kind, category, grade string) bool {
	if category == "" {
		return grade == ""
	}
	if kind == "skills" {
		return grade == "" && slices.Contains([]string{"player", "npc", "pet", "item", "effect", "unconfirmed", "service", "all"}, category)
	}
	if kind != "items" {
		return false
	}
	switch category {
	case "weapons", "armor", "jewelry":
		return slices.Contains([]string{"", "NG", "D", "C", "B", "A", "S"}, grade)
	case "groups", "recipes", "quest", "materials", "consumables", "other":
		return grade == ""
	}
	return false
}

func siteData(db *sql.DB, baseline map[string]bool, data *worldCatalog) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /world/api/actors", liveAtlas)
	mux.HandleFunc("GET /world/api/media", atlasMedia(data.mediaDir, data.items))
	mux.HandleFunc("GET /world/api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		serveWorldSnapshot(w, r, worldClient)
	})
	mux.HandleFunc("GET /world/api/{name}", func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) > 256 || strings.ContainsRune(q, 0) {
			w.WriteHeader(400)
			return
		}
		var body json.RawMessage
		var err error
		switch r.PathValue("name") {
		case "meta":
			body, err = json.Marshal(data.meta)
		case "heroes":
			body, err = data.heroes(r.Context(), db, q)
		case "catalog":
			kind := r.URL.Query().Get("kind")
			page, e := strconv.ParseUint(r.URL.Query().Get("page"), 10, 16)
			if e != nil || page < 1 || kind == "" || len(kind) > 32 || strings.ContainsRune(kind, 0) {
				w.WriteHeader(400)
				return
			}
			var exclude map[string]bool
			if compare := r.URL.Query().Get("compare"); compare != "" {
				if compare != "c4" || kind != "items" {
					w.WriteHeader(400)
					return
				}
				if baseline == nil {
					w.WriteHeader(503)
					return
				}
				exclude = baseline
			}
			category, grade := r.URL.Query().Get("category"), r.URL.Query().Get("grade")
			if !validCatalogFilter(kind, category, grade) {
				w.WriteHeader(400)
				return
			}
			body, err = json.Marshal(data.page(kind, q, category, grade, int(page-1)*30, exclude))
		default:
			w.WriteHeader(404)
			return
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	return mux
}

func runWorldSite(ctx context.Context, db *sql.DB) error {
	root := os.Getenv("CT0_DATAPACK")
	data, err := loadWorldCatalog(ctx, root, os.Getenv("CT0_ITEMS_JSON"))
	if err != nil {
		return err
	}
	slog.Info("Observer JSON catalog ready", "counts", data.meta)
	ln, err := net.Listen("unix", worldSocket())
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	if err = os.Chmod(worldSocket(), 0600); err != nil {
		return err
	}
	srv := http.Server{Handler: siteData(db, c4Index(filepath.Join(root, "c4-items.json")), data), ReadTimeout: 4 * time.Second, WriteTimeout: 28 * time.Second, IdleTimeout: 15 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	}
}
