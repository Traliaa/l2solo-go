package main

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/interlude"
	"strconv"
)

// Coalesce reads across tabs. Keep serialization outside game locks.
func atlasSource(g *interlude.Game) http.HandlerFunc {
	var mu sync.Mutex
	var body []byte
	var expires time.Time
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != worldAddr || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		if time.Now().After(expires) {
			body, _ = json.Marshal(g.Atlas())
			expires = time.Now().Add(800 * time.Millisecond)
		}
		data := body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}
func liveAtlas(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), "GET", "http://"+worldAddr+"/actors", nil)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	res, err := worldClient.Do(req)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer func() { _ = res.Body.Close() }()
	const limit = 8 << 20
	var frame interlude.Atlas
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit || res.StatusCode != 200 || json.Unmarshal(raw, &frame) != nil || frame.Actors == nil || time.Since(frame.At).Abs() > 6*time.Second {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(frame)
}

var mediaFile = regexp.MustCompile(`^(overview\.json|logo\.png|tiles\.json|icons\.json|training\.json|atlas\.png|relief\.jpg|places\.json|skill[0-9]{1,6}\.json|item[0-9]{1,6}\.json)$`)

func atlasMedia(dir string, items *gamedata.Catalog) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("file")
		if !mediaFile.MatchString(name) {
			w.WriteHeader(400)
			return
		}
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			w.WriteHeader(404)
			return
		}
		defer func() { _ = file.Close() }()
		if name == "relief.jpg" {
			w.Header().Set("Content-Type", "image/jpeg")
		} else if strings.HasSuffix(name, ".png") {
			w.Header().Set("Content-Type", "image/png")
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		if items != nil && strings.HasPrefix(name, "item") {
			id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(name, "item"), ".json"), 10, 32)
			i, ok := items.Lookup(int32(id))
			if err == nil && ok {
				var detail struct {
					Sources json.RawMessage   `json:"sources"`
					Stats   map[string]string `json:"stats"`
				}
				if json.NewDecoder(file).Decode(&detail) != nil || len(detail.Sources) == 0 {
					w.WriteHeader(503)
					return
				}
				detail.Stats = i.StatsMap()
				_ = json.NewEncoder(w).Encode(detail)
				return
			}
		}
		_, _ = io.Copy(w, file)
	}
}
func sendAtlas(w http.ResponseWriter, r *http.Request, res *http.Response) {
	w.Header().Add("Vary", "Accept-Encoding")
	if res.StatusCode == 200 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip;q=0") {
		w.Header().Set("Content-Encoding", "gzip")
		z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		_, _ = io.Copy(z, res.Body)
		_ = z.Close()
		return
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}
