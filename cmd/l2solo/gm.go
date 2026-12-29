package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"l2solo/internal/storage"
)

func (a *console) gmAccess(ctx context.Context, w http.ResponseWriter, r *http.Request, actor string) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPut {
		var b struct {
			ID       int32  `json:"object_id"`
			Owner    string `json:"owner_name"`
			Revision *int32 `json:"revision"`
			Enabled  *bool  `json:"enabled"`
		}
		if !decodeForm(w, r, &b) || b.ID <= 0 || b.Owner == "" || !playerFragment.MatchString(b.Owner) ||
			b.Enabled == nil || b.Revision == nil || *b.Revision < 0 || *b.Revision == math.MaxInt32 {
			w.WriteHeader(400)
			return
		}
		n, err := a.q.ChangeCharacterGM(ctx, storage.ChangeCharacterGMParams{Expected: *b.Revision, GrantGm: *b.Enabled, Actor: actor, CharacterID: b.ID, OwnerName: b.Owner})
		switch {
		case err != nil:
			w.WriteHeader(503)
		case n == 0:
			w.WriteHeader(409)
		default:
			w.WriteHeader(204)
		}
		return
	}
	v, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !playerFragment.MatchString(v.Get("q")) || !playerFragment.MatchString(v.Get("account")) ||
		len(v["account"]) > 1 || len(v["q"]) > 1 || len(v["after"]) > 1 || len(v["gm"]) > 1 || v.Get("gm") != "" && v.Get("gm") != "1" {
		w.WriteHeader(400)
		return
	}
	var cursor int64
	if v.Get("after") != "" {
		cursor, err = strconv.ParseInt(v.Get("after"), 10, 32)
		if err != nil || cursor < 0 {
			w.WriteHeader(400)
			return
		}
	}
	rows, err := a.q.GMCharacters(ctx, storage.GMCharactersParams{CursorID: int32(cursor), Account: v.Get("account"), OnlyGm: v.Get("gm") == "1", Fragment: strings.ToLower(v.Get("q"))})
	if err != nil {
		w.WriteHeader(503)
		return
	}
	var next int32
	if len(rows) > 50 {
		rows = rows[:50]
		next = rows[49].ObjectID
	}
	history, err := a.q.GMHistory(ctx)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"characters": rows, "next": next, "history": history})
}
