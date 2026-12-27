package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	bc "l2solo/internal/botconfig"
	"l2solo/internal/storage"
)

type change struct {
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
func (a *console) bots(ctx context.Context, w http.ResponseWriter, r *http.Request, subject string) {
	row, e := a.q.BotSettings(ctx)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	v, e := bc.Decode(row.Settings)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	if string(row.Settings) == "{}" && len(row.Credential) == 0 {
		v["AI.apiUrl"] = bc.Local
		v["AI.model"] = "lineage2-user:latest"
		v["AI.partyRouterModel"] = "lineage2-user:fast"
		v["AI.npcModel"] = "lineage2-npc:latest"
		v["AI.reasoningEffort"] = "off"
		v["AI.maxConcurrentRequests"] = "1"
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if r.URL.Path == "/api/bots/local.ini" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=local.ini")
			_, _ = io.WriteString(w, v.INI())
			return
		}
		_, err := bc.Vault()
		_ = json.NewEncoder(w).Encode(map[string]any{"revision": row.Revision, "values": v, "fields": bc.Catalog, "hasKey": len(row.Credential) > 0, "vault": err == nil, "endpoints": bc.Endpoints()})
		return
	}
	var c change
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	d.DisallowUnknownFields()
	if r.Header.Get("Content-Type") != "application/json" || d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		invalid(w, "profile")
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
	rev, e := a.q.UpdateBotSettings(ctx, storage.UpdateBotSettingsParams{Settings: raw, Credential: append([]byte{}, row.Credential...), Actor: subject, Revision: c.Revision})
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
		row, e := q.BotSettings(ctx)
		if e != nil {
			w.WriteHeader(503)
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
