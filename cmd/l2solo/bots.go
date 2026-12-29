package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	bc "l2solo/internal/botconfig"
	"l2solo/internal/storage"
)

type change struct {
	ServerID int32     `json:"server_id"`
	Revision int64     `json:"revision"`
	Values   bc.Values `json:"values"`
	Key      string    `json:"key"`
	Clear    bool      `json:"clear"`
	NPC      bool      `json:"npc"`
	Party    bool      `json:"party"`
}

func secret(blob []byte, url string) (string, error) {
	if len(blob) == 0 {
		return "", nil
	}
	vault, e := bc.Vault()
	if e != nil {
		return "", e
	}
	raw, e := vault.Open(nil, nil, blob, []byte(url))
	return string(raw), e
}
func invalid(w http.ResponseWriter, id string) {
	w.WriteHeader(400)
	_ = json.NewEncoder(w).Encode(map[string]string{"field": id})
}

// A request without parameters is the original single-profile API.
func profileTarget(ctx context.Context, w http.ResponseWriter, r *http.Request, q *storage.Queries) (storage.BotSettingsRow, int32, bool) {
	target := int32(1)
	if r.URL.RawQuery != "" {
		args, err := url.ParseQuery(r.URL.RawQuery)
		id, e := strconv.ParseUint(args.Get("server_id"), 10, 8)
		if err != nil || len(args) != 1 || len(args["server_id"]) != 1 || e != nil || id == 0 {
			invalid(w, "server_id")
			return storage.BotSettingsRow{}, 0, false
		}
		target = int32(id)
		supported, err := q.HasInterludeServer(ctx, target)
		if err != nil {
			w.WriteHeader(503)
			return storage.BotSettingsRow{}, 0, false
		}
		if !supported {
			w.WriteHeader(404)
			return storage.BotSettingsRow{}, 0, false
		}
	}
	row, err := q.BotSettings(ctx, target)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(404)
		} else {
			w.WriteHeader(503)
		}
		return row, 0, false
	}
	return row, target, true
}

func (a *console) bots(ctx context.Context, w http.ResponseWriter, r *http.Request, subject string) {
	row, id, ok := profileTarget(ctx, w, r, a.q)
	if !ok {
		return
	}
	v, e := bc.Decode(row.Settings)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		_, err := bc.Vault()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"server_id": id, "postgres": map[string]any{"database": row.DatabaseName, "version": row.ServerVersion, "canUpdate": row.CanUpdate},
			"revision": row.Revision, "values": v, "fields": bc.Catalog, "hasKey": len(row.Credential) > 0, "vault": err == nil, "endpoints": bc.Endpoints()})
		return
	}
	var c change
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	d.DisallowUnknownFields()
	if r.Header.Get("Content-Type") != "application/json" || d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		invalid(w, "profile")
		return
	}
	if (r.URL.RawQuery != "" || c.ServerID != 0) && c.ServerID != id {
		invalid(w, "server_id")
		return
	}
	if row.Revision != c.Revision {
		w.WriteHeader(409)
		return
	}
	if k := c.Values.Invalid(); k != "" {
		invalid(w, k)
		return
	}
	const population = "BotPopulation.maxPlayingPopulation"
	if (id == 1 || id == 2) && a.db != nil {
		var expanded bool
		view := "public.world_one_population_ready"
		if id == 2 {
			view = "public.world_two_population_ready"
		}
		if err := a.db.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, view).Scan(&expanded); err != nil {
			w.WriteHeader(503)
			return
		}
		if limit, _ := strconv.Atoi(c.Values[population]); expanded && limit > 3000 {
			invalid(w, population)
			return
		}
	}
	url := c.Values["AI.apiUrl"]
	if c.Clear || v["AI.apiUrl"] != url {
		row.Credential = []byte{}
	}
	if len(c.Key) > 4096 || strings.ContainsAny(c.Key, "\r\n\x00 ") || c.Clear && c.Key != "" || c.Key != "" && strings.HasPrefix(url, "http:") {
		invalid(w, "AI.apiKey")
		return
	}
	if c.Key != "" {
		vault, err := bc.Vault()
		if err != nil {
			invalid(w, "AI.apiKey")
			return
		}
		row.Credential = vault.Seal(nil, nil, []byte(c.Key), []byte(url))
	}
	probe := r.Method == http.MethodPost
	if (probe || c.Values.On("AI.enabled")) && (url == bc.Router || url == "https://api.openai.com/v1/chat/completions") && len(row.Credential) == 0 {
		invalid(w, "AI.apiKey")
		return
	}
	if probe {
		key, err := secret(row.Credential, url)
		if err != nil {
			invalid(w, "AI.apiKey")
			return
		}
		query := bc.Request{Model: "dialogue", Tokens: 128, Messages: []bc.Message{{Role: "user", Content: "Reply only with the JSON object {\"ok\":true}."}}, Format: json.RawMessage(`{"type":"json_schema","json_schema":{"name":"check","schema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}}}`)}
		if c.NPC && c.Party {
			invalid(w, "profile")
			return
		}
		if c.NPC {
			query.Model = "npc"
		} else if c.Party {
			query.Model = "party"
		}
		start := time.Now()
		_ = http.NewResponseController(w).SetWriteDeadline(start.Add(125 * time.Second))
		reply, err := a.gateway.Chat(r.Context(), c.Values, key, query)
		if errors.Is(err, bc.ErrBusy) {
			w.WriteHeader(429)
			return
		}
		var ack struct{ OK bool }
		if err != nil || json.Unmarshal([]byte(reply.Choices[0].Message.Content), &ack) != nil || !ack.OK {
			w.WriteHeader(502)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ms": time.Since(start).Milliseconds(), "tokens": reply.Usage.Total})
		return
	}
	raw, _ := json.Marshal(c.Values)
	rev, e := a.q.UpdateBotSettings(ctx, storage.UpdateBotSettingsParams{ServerID: id, Settings: raw, Credential: append([]byte{}, row.Credential...), Actor: subject, Revision: c.Revision})
	if errors.Is(e, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if e != nil {
		w.WriteHeader(503)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"revision": rev, "hasKey": len(row.Credential) > 0})
}

func botHandler(q *storage.Queries, token string) http.Handler {
	var gateway bc.Gateway
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if len(token) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(401)
			return
		}
		var req bc.Request
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
			w.WriteHeader(400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		row, _, ok := profileTarget(ctx, w, r, q)
		if !ok {
			return
		}
		v, e := bc.Decode(row.Settings)
		if e != nil || !v.On("AI.enabled") || !v.On("BotPopulation.enabled") {
			w.WriteHeader(503)
			return
		}
		key, e := secret(row.Credential, v["AI.apiUrl"])
		if e != nil {
			w.WriteHeader(503)
			return
		}
		resp, e := gateway.Chat(r.Context(), v, key, req)
		switch {
		case errors.Is(e, bc.ErrBusy):
			w.WriteHeader(429)
		case errors.Is(e, bc.ErrInvalid):
			w.WriteHeader(400)
		case e != nil:
			w.WriteHeader(502)
		default:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		}
	})
	return mux
}
func runBots(ctx context.Context, db *sql.DB) error {
	token := os.Getenv("SOLO_BOT_TOKEN")
	if len(token) < 32 {
		return errors.New("SOLO_BOT_TOKEN requires at least 32 characters")
	}
	server := http.Server{Addr: "127.0.0.1:18089", Handler: botHandler(storage.New(db), token), ReadTimeout: 8 * time.Second, WriteTimeout: 135 * time.Second, IdleTimeout: 30 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Runtime data is optional. Only opt-in worlds publish it.
func (a *console) botRuntime(ctx context.Context, w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	type status struct {
		World      int    `json:"world"`
		Population bool   `json:"population,omitempty"`
		Trio       bool   `json:"trio,omitempty"`
		Revision   int64  `json:"revision"`
		Active     int    `json:"active"`
		State      string `json:"state"`
	}
	result := []status{}
	var available bool
	if a.db != nil {
		if err := a.db.QueryRowContext(ctx, "SELECT to_regclass('public.local_bot_runtime') IS NOT NULL").Scan(&available); err != nil {
			w.WriteHeader(503)
			return
		}
	}
	if available {
		rows, err := a.db.QueryContext(ctx, `SELECT world,revision,active,state,
 world=1 AND to_regclass('public.world_one_trio_ready') IS NOT NULL,
 CASE world WHEN 1 THEN to_regclass('public.world_one_population_ready') IS NOT NULL
 WHEN 2 THEN to_regclass('public.world_two_population_ready') IS NOT NULL ELSE false END FROM public.local_bot_runtime WHERE seen>now()-interval '10 seconds' ORDER BY world`)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var v status
			if rows.Scan(&v.World, &v.Revision, &v.Active, &v.State, &v.Trio, &v.Population) != nil {
				w.WriteHeader(503)
				return
			}
			result = append(result, v)
		}
		if rows.Err() != nil {
			w.WriteHeader(503)
			return
		}
	}
	_ = json.NewEncoder(w).Encode(result)
}
