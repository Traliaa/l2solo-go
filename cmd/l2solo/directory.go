package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

var playerFragment = regexp.MustCompile(`^[a-zA-Z0-9_]{0,32}$`)

// Interlude has fixed-width login and password fields. Reject incompatible
// credentials before creating a player that cannot sign in.
var gameLogin = regexp.MustCompile(`^[A-Za-z0-9_]{3,14}$`)
var gamePassword = regexp.MustCompile(`^[!-~]{8,16}$`)

func directoryFilter(raw string) (storage.DirectoryPlayersParams, bool) {
	values, err := url.ParseQuery(raw)
	cursor, fragment, status := values.Get("after"), values.Get("q"), values.Get("status")
	if err != nil || len(values["after"]) > 1 || len(values["q"]) > 1 || len(values["status"]) > 1 ||
		!playerFragment.MatchString(cursor) || !playerFragment.MatchString(fragment) ||
		(status != "" && status != "active" && status != "blocked") {
		return storage.DirectoryPlayersParams{}, false
	}
	return storage.DirectoryPlayersParams{CursorName: cursor, Fragment: strings.ToLower(fragment), StatusFilter: status}, true
}

func decodeForm(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	return r.Header.Get("Content-Type") == "application/json" && d.Decode(target) == nil && d.Decode(new(any)) == io.EOF
}

func (a *console) directory(ctx context.Context, w http.ResponseWriter, r *http.Request, actor string, admin bool) {
	var err error
	switch r.URL.Path {
	case "/api/directory":
		filter, ok := directoryFilter(r.URL.RawQuery)
		if !ok {
			w.WriteHeader(400)
			return
		}
		players, e := a.q.DirectoryPlayers(ctx, filter)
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
		body := map[string]any{"players": players, "next": next, "servers": servers, "events": events}
		if admin {
			body["characters"], body["unavailable"] = a.accountWorlds(ctx, players, servers)
			body["servers"] = a.controlPresence(ctx, servers)
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			return
		}
		return
	case "/api/directory/players":
		var body struct{ Username, Password string }
		if !decodeForm(w, r, &body) || !gameLogin.MatchString(body.Username) || !gamePassword.MatchString(body.Password) {
			w.WriteHeader(400)
			return
		}
		password := []byte(body.Password)
		defer clear(password)
		err = a.accounts.RegisterBy(ctx, body.Username, password, actor)
	case "/api/directory/world-action":
		if !admin || actor == "" || r.Method != http.MethodPost {
			w.WriteHeader(403)
			return
		}
		a.worldAction(ctx, w, r, actor)
		return
	case "/api/directory/control":
		var body struct {
			ID       int32
			Running  *bool
			Revision *int64
		}
		if !decodeForm(w, r, &body) || body.ID < 1 || body.ID > 255 || body.Running == nil || body.Revision == nil || *body.Revision < 0 {
			w.WriteHeader(400)
			return
		}
		var n int64
		n, err = a.q.RequestWorld(ctx, storage.RequestWorldParams{ServerID: body.ID, Running: *body.Running, Expected: *body.Revision, Actor: actor})
		if err == nil && n == 0 {
			w.WriteHeader(409)
			return
		}
	case "/api/directory/servers":
		if r.Method == "GET" {
			rows, e := a.q.ListServers(ctx)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			if admin && r.URL.Query().Get("presence") == "1" {
				_ = json.NewEncoder(w).Encode(a.controlPresence(ctx, rows))
				return
			}
			_ = json.NewEncoder(w).Encode(rows)
			return
		}
		var body struct {
			ID                        int32
			Name, Endpoint, Chronicle string
		}
		if !decodeForm(w, r, &body) {
			w.WriteHeader(400)
			return
		}
		err = addServer(ctx, a.q, body.ID, body.Name, body.Endpoint, actor, body.Chronicle)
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
