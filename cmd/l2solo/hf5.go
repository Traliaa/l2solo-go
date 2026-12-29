package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"l2solo/internal/storage"
)

// This endpoint has no world parameter. All High Five servers share one catalog.
func hf5Catalog(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			w.WriteHeader(400)
			return
		}
		for k, v := range p {
			if len(v) != 1 || (k != "kind" && k != "id" && k != "q" && k != "page") {
				w.WriteHeader(400)
				return
			}
		}
		section := p.Get("kind")
		raids := section == "raids"
		switch section {
		case "raids":
			section = "npcs"
		case "items", "npcs", "skills", "recipes", "classes", "doors", "sets", "options", "pets", "transformations":
		case "":
			if len(p) > 0 {
				w.WriteHeader(400)
				return
			}
		default:
			w.WriteHeader(400)
			return
		}
		term := strings.TrimSpace(p.Get("q"))
		if !utf8.ValidString(term) || strings.ContainsRune(term, 0) || len(term) > 256 {
			w.WriteHeader(400)
			return
		}
		page := int64(1)
		if p.Has("page") {
			page, err = strconv.ParseInt(p.Get("page"), 10, 16)
			if err != nil || page < 1 {
				w.WriteHeader(400)
				return
			}
		}
		var id int64
		if p.Has("id") {
			id, err = strconv.ParseInt(p.Get("id"), 10, 32)
			if id < 0 || err != nil || p.Has("q") || p.Has("page") {
				w.WriteHeader(400)
				return
			}
		}
		if db == nil {
			w.WriteHeader(503)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		q := storage.New(db)
		var body any
		switch {
		case section == "":
			var counts []storage.HF5CountsRow
			counts, err = q.HF5Counts(ctx)
			if len(counts) < 2 {
				w.WriteHeader(503)
				return
			}
			body = counts
		case p.Has("id"):
			body, err = q.HF5Entry(ctx, storage.HF5EntryParams{Section: section, ID: int32(id), Raids: raids})
		default:
			var rows []storage.HF5PageRow
			rows, err = q.HF5Page(ctx, storage.HF5PageParams{Section: section, Term: term, Raids: raids, SkipRows: int32((page - 1) * 30)})
			if err == nil && len(rows) == 0 && page > 1 {
				w.WriteHeader(404)
				return
			}
			body = rows
		}
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(404)
			return
		}
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
}
