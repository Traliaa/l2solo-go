package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"l2solo/internal/interlude"
	"l2solo/internal/storage"
)

// The search path belongs to this transaction only. Never fall back to public
// for a missing secondary world. The shared player_accounts is schema-qualified.
func (a *console) worldTx(ctx context.Context, id int32, chronicle string, write bool) (*sql.Tx, error) {
	if id < 1 || id > 255 || a.db == nil {
		return nil, errors.New("invalid world connection")
	}
	path := "world_" + strconv.Itoa(int(id))
	if id == 1 && chronicle == "interlude" {
		path = "public"
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !write})
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "SET LOCAL search_path TO "+path+", pg_temp"); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func (a *console) gmTx(ctx context.Context, w http.ResponseWriter, id int32, write bool) *sql.Tx {
	if id < 1 || id > 255 {
		w.WriteHeader(400)
		return nil
	}
	worlds, err := a.q.InterludeServers(ctx)
	if err != nil {
		w.WriteHeader(503)
		return nil
	}
	for _, world := range worlds {
		if world.ID != id {
			continue
		}
		tx, e := a.worldTx(ctx, id, "interlude", write)
		if e != nil {
			w.WriteHeader(503)
			return nil
		}
		return tx
	}
	w.WriteHeader(404)
	return nil
}

type accountCharacter struct {
	Server int32  `json:"server_id"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	GM     bool   `json:"gm"`
}

func (a *console) charactersForPage(ctx context.Context, s storage.ListServersRow, owners []string) ([]storage.DirectoryCharactersRow, error) {
	tx, err := a.worldTx(ctx, s.ID, s.Chronicle, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if s.Chronicle == "interlude" {
		return storage.New(tx).DirectoryCharacters(ctx, strings.Join(owners, ","))
	}
	// Future High Five worlds have bigint IDs and no GM engine.
	rows, err := tx.QueryContext(ctx, "SELECT owner_name,id,name FROM characters WHERE owner_name=ANY($1::text[]) ORDER BY owner_name,id", owners)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []storage.DirectoryCharactersRow
	for rows.Next() {
		var row storage.DirectoryCharactersRow
		if err := rows.Scan(&row.OwnerName, &row.ID, &row.Name); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (a *console) accountWorlds(ctx context.Context, players []storage.DirectoryPlayersRow, servers []storage.ListServersRow) (map[string][]accountCharacter, []int32) {
	result := map[string][]accountCharacter{}
	failed := []int32{}
	if len(players) == 0 {
		return result, failed
	}
	owners := make([]string, 0, len(players))
	for _, p := range players {
		result[p.Username] = []accountCharacter{}
		owners = append(owners, p.Username)
	}
	for _, s := range servers {
		list, err := a.charactersForPage(ctx, s, owners)
		if err != nil {
			failed = append(failed, s.ID)
			continue
		}
		for _, c := range list {
			result[c.OwnerName] = append(result[c.OwnerName], accountCharacter{Server: s.ID, ID: c.ID, Name: c.Name, GM: c.Gm})
		}
	}
	return result, failed
}

type directoryServer struct {
	Control *worldStatus `json:"control,omitempty"`
	storage.ListServersRow
	Present []int32 `json:"present"`
}

// nil = unavailable. An empty slice means a confirmed empty world.
func withPresence(ctx context.Context, servers []storage.ListServersRow) []directoryServer {
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	out := make([]directoryServer, len(servers))
	var group sync.WaitGroup
	for i, s := range servers {
		out[i].ListServersRow = s
		target, ok := workerTarget(s.ID, s.Port)
		if !ok || s.Chronicle != "interlude" || !s.Online {
			continue
		}
		group.Go(func() {
			var p interlude.Presence
			if target.read(ctx, worldClient, "/presence", 256<<10, &p) && p.Server == s.ID && time.Since(p.At).Abs() < 6*time.Second {
				out[i].Present = p.IDs
			}
		})
	}
	group.Wait()
	return out
}
