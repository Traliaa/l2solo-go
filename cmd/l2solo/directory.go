package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func decodeForm(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	return r.Header.Get("Content-Type") == "application/json" && d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

func (a *console) directory(ctx context.Context, w http.ResponseWriter, r *http.Request, actor string) {
	var err error
	switch r.URL.Path {
	case "/api/directory":
		cursor := r.URL.Query().Get("after")
		if len(cursor) > 32 {
			w.WriteHeader(400)
			return
		}
		players, e := a.q.DirectoryPlayers(ctx, cursor)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		next := ""
		if len(players) > 50 {
			players = players[:50]
			next = players[49].Username
		}
		servers, e := a.q.ListServers(ctx)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		events, e := a.q.DirectoryEvents(ctx)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"players": players, "next": next, "servers": servers, "events": events}); err != nil {
			return
		}
		return
	case "/api/directory/players":
		var body struct{ Username, Password string }
		if !decodeForm(w, r, &body) {
			w.WriteHeader(400)
			return
		}
		password := []byte(body.Password)
		defer clear(password)
		err = a.accounts.RegisterBy(ctx, body.Username, password, actor)
	case "/api/directory/servers":
		var body struct {
			ID             int32
			Name, Endpoint string
		}
		if !decodeForm(w, r, &body) {
			w.WriteHeader(400)
			return
		}
		err = addServer(ctx, a.q, body.ID, body.Name, body.Endpoint, actor)
	case "/api/directory/block":
		var body struct {
			Username string
			Revision int64
			Disabled *bool
		}
		if !decodeForm(w, r, &body) || body.Disabled == nil || body.Username == "" || body.Revision < 1 {
			w.WriteHeader(400)
			return
		}
		var n int64
		n, err = a.q.ChangeBlock(ctx, storage.ChangeBlockParams{Actor: actor, Player: body.Username, Blocked: *body.Disabled, Expected: body.Revision})
		if err == nil && n == 0 {
			w.WriteHeader(409)
			return
		}
	default:
		w.WriteHeader(404)
		return
	}
	var pg *pgconn.PgError
	switch {
	case err == nil:
		w.WriteHeader(204)
	case errors.Is(err, login.ErrDenied) || errors.Is(err, errServer):
		w.WriteHeader(400)
	case errors.Is(err, login.ErrDuplicate) || errors.As(err, &pg) && pg.Code == "23505":
		w.WriteHeader(409)
	case errors.Is(err, login.ErrBusy):
		w.WriteHeader(429)
	default:
		w.WriteHeader(503)
	}
}
