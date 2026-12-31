package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"l2solo/internal/storage"
)

// The same backend checks the worker fence at both steps.
type worldWiper interface {
	previewWorldWipe(context.Context, int32, string) (int64, string, error)
	executeWorldWipe(context.Context, int32, string, string) error
}
type worldStatus struct {
	Paused         bool   `json:"paused"`
	ProfileEnabled bool   `json:"profile_enabled"`
	WipeReady      bool   `json:"wipe_ready"`
	Action         string `json:"action"`
	Status         string `json:"status"`
	Disconnected   int    `json:"disconnected"`
	revision       int64
	request        string
}

func (v worldStatus) refusal(action string) string {
	if action == "wipe" {
		if !v.WipeReady {
			return "stop_unconfirmed"
		}
		// 081 independently fences the worker, checks the digest and invalidates
		// an expired operation only if the transaction commits.
		return ""
	}
	if v.Status == "queued" || v.Status == "saving" || v.Status == "unknown" {
		return "pending"
	}
	if action == "resume" {
		if !v.Paused {
			return "not_paused"
		}
		if !v.ProfileEnabled {
			return "profile_disabled"
		}
	}
	return ""
}

// Like 081 and ListServers, use the supervisor after the first heartbeat.
// The legacy online flag alone can never prove a stop. A fresh request
// still fences a wipe even when it belongs to a previous world revision.
func (a *console) controlStates(ctx context.Context, id int32) (states map[int32]worldStatus, retErr error) {
	rows, err := a.db.QueryContext(ctx, `SELECT g.id,g.command_revision,coalesce(c.request,''),coalesce(c.paused,false),
 coalesce(p.settings->>'BotPopulation.enabled'='true',false),
 NOT g.wanted AND g.runtime_state='offline' AND g.command_revision>0
 AND coalesce(g.reported_at>now()-interval '15 seconds' AND g.reported_at<=now(),false)
 AND NOT coalesce((c.status='queued' AND c.requested_at>now()-interval '15 seconds')
 OR (c.status='saving' AND c.requested_at>now()-interval '2 minutes'),false),
 coalesce(c.action,''),CASE
 WHEN c.revision<>g.command_revision THEN 'idle'
 WHEN c.status='queued' AND c.requested_at<=now()-interval '15 seconds' THEN 'expired'
 WHEN c.status='saving' AND c.requested_at<=now()-interval '2 minutes' THEN 'unknown'
 ELSE coalesce(c.status,'idle') END,coalesce(c.disconnected,0)
 FROM public.game_servers g LEFT JOIN public.world_session_control c ON c.server_id=g.id
 LEFT JOIN public.bot_profile p ON p.server_id=g.id
 WHERE g.chronicle='interlude' AND ($1::integer=0 OR g.id=$1)`, id)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			states = nil
			retErr = errors.Join(retErr, err)
		}
	}()
	statuses := map[int32]worldStatus{}
	for rows.Next() {
		var server int32
		var v worldStatus
		if err := rows.Scan(&server, &v.revision, &v.request, &v.Paused, &v.ProfileEnabled, &v.WipeReady, &v.Action, &v.Status, &v.Disconnected); err != nil {
			return nil, err
		}
		if v.Status == "idle" {
			v.Action = ""
			v.Disconnected = 0
		}
		statuses[server] = v
	}
	return statuses, rows.Err()
}

func (a *console) controlPresence(ctx context.Context, servers []storage.ListServersRow) []directoryServer {
	out := withPresence(ctx, servers)
	if a.db == nil {
		return out
	}
	statuses, err := a.controlStates(ctx, 0)
	if err != nil {
		return out
	}
	for i, s := range out {
		if v, ok := statuses[s.ID]; ok && v.revision == s.CommandRevision {
			out[i].Control = &v
		}
	}
	return out
}

type worldActionForm struct {
	ID                        int32
	Action, Step, Name, Token string
}
type confirmation struct {
	actor, name, action, fingerprint, previous string
	id                                         int32
	revision                                   int64
	expires                                    time.Time
}
type worldConfirmations struct {
	mu    sync.Mutex
	items map[string]confirmation
}

func (c *worldConfirmations) issue(v confirmation) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.items == nil {
		c.items = make(map[string]confirmation)
	}
	for k, x := range c.items {
		if !x.expires.After(now) || x.actor == v.actor && x.id == v.id {
			delete(c.items, k)
		}
	}
	if len(c.items) >= 512 {
		return ""
	}
	token := rand.Text()
	v.expires = now.Add(90 * time.Second)
	c.items[token] = v
	return token
}

func (c *worldConfirmations) consume(f worldActionForm, actor string) (confirmation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.items[f.Token]
	delete(c.items, f.Token)
	return v, ok && v.expires.After(time.Now()) && v.actor == actor && v.id == f.ID && v.action == f.Action && v.name == f.Name
}

func canWorldAction(s storage.ListServersRow, action string) bool {
	if s.Chronicle != "interlude" || s.ID < 1 || s.ID > 255 {
		return false
	}
	switch action {
	case "wipe":
		return !s.Wanted && !s.Online && s.State == "offline"
	case "logout", "resume":
		return s.Wanted && s.Online && s.State == "online"
	}
	return false
}

func (a *console) worldAction(ctx context.Context, w http.ResponseWriter, r *http.Request, actor string) {
	w.Header().Set("Cache-Control", "no-store")
	var f worldActionForm
	if !decodeForm(w, r, &f) || f.ID < 1 || f.ID > 255 || (f.Step != "preview" && f.Step != "execute") || (f.Action != "wipe" && f.Action != "logout" && f.Action != "resume") {
		w.WriteHeader(400)
		return
	}
	result := "rejected"
	defer func() {
		slog.Info("world administration", "actor", actor, "world", f.ID, "action", f.Action, "step", f.Step, "result", result)
	}()
	var v confirmation
	if f.Step == "execute" {
		var ok bool
		v, ok = a.confirmations.consume(f, actor)
		if !ok {
			w.WriteHeader(409)
			return
		}
	} else if f.Token != "" || f.Name != "" {
		w.WriteHeader(400)
		return
	}
	rows, err := a.q.ListServers(ctx)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	var s storage.ListServersRow
	for _, row := range rows {
		if row.ID == f.ID {
			s = row
			break
		}
	}
	if !canWorldAction(s, f.Action) {
		w.WriteHeader(409)
		return
	}
	states, err := a.controlStates(ctx, s.ID)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	state, found := states[s.ID]
	if !found || state.revision != s.CommandRevision {
		w.WriteHeader(409)
		return
	}
	if reason := state.refusal(f.Action); reason != "" {
		result = reason
		w.WriteHeader(409)
		_ = json.NewEncoder(w).Encode(map[string]string{"reason": reason})
		return
	}
	backend := a
	if f.Step == "preview" {
		v = confirmation{id: s.ID, name: s.Name, actor: actor, action: f.Action, revision: s.CommandRevision}
		var count int64
		if f.Action == "wipe" {
			count, v.fingerprint, err = backend.previewWorldWipe(ctx, s.ID, actor)
			if err != nil || count < 0 || v.fingerprint == "" {
				w.WriteHeader(409)
				return
			}
		} else {
			v.previous = state.request
		}
		token := a.confirmations.issue(v)
		if token == "" {
			w.WriteHeader(429)
			return
		}
		result = "preview"
		_ = json.NewEncoder(w).Encode(map[string]any{"token": token, "id": s.ID, "name": s.Name, "count": count})
		return
	}
	if s.Name != v.name || s.CommandRevision != v.revision {
		w.WriteHeader(409)
		return
	}
	if f.Action == "wipe" {
		// 081 binds the preview to the prior pause. All writes, including
		// pausing the population, belong to the backend transaction.
		q, cancel := context.WithTimeout(r.Context(), 9*time.Second)
		defer cancel()
		if !v.applyWipe(q, backend) {
			result = "unconfirmed"
			w.WriteHeader(409)
			return
		}
		result = "wiped"
		w.WriteHeader(204)
		return
	}
	if !a.enqueueWorldAction(ctx, v) {
		w.WriteHeader(409)
		return
	}
	result = "queued"
	w.WriteHeader(202)
}

func (a *console) enqueueWorldAction(ctx context.Context, v confirmation) bool {
	res, err := a.db.ExecContext(ctx, `INSERT INTO public.world_session_control AS c(server_id,action,request,status,revision)
 SELECT id,$2,$3,'queued',command_revision FROM public.game_servers AS g
 WHERE id=$1 AND command_revision=$4 AND wanted AND runtime_state='online'
 AND reported_at>now()-interval '15 seconds' AND chronicle='interlude'
 AND ($2='logout' OR EXISTS(SELECT FROM public.bot_profile WHERE server_id=$1 AND settings->>'BotPopulation.enabled'='true'))
 AND ($2='logout' AND $5='' OR EXISTS(SELECT FROM public.world_session_control WHERE server_id=$1 AND request=$5))
 FOR SHARE OF g
 ON CONFLICT(server_id) DO UPDATE SET request=excluded.request,action=excluded.action,
 status='queued',revision=excluded.revision,requested_at=now(),disconnected=0
 WHERE c.request=$5 AND (excluded.action='logout' OR c.paused)
 AND (c.revision<>excluded.revision OR c.status NOT IN ('queued','saving') OR c.status='queued' AND c.requested_at<=now()-interval '15 seconds')`, v.id, v.action, rand.Text(), v.revision, v.previous)
	if err != nil {
		return false
	}
	n, err := res.RowsAffected()
	return err == nil && n == 1
}

// Recheck expiry after the directory lookup. No independent control write
// may survive a rejected or rolled-back wipe.
func (v confirmation) applyWipe(ctx context.Context, backend worldWiper) bool {
	return v.action == "wipe" && v.fingerprint != "" && v.expires.After(time.Now()) &&
		backend.executeWorldWipe(ctx, v.id, v.actor, v.fingerprint) == nil
}
