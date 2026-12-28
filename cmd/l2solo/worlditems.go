package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"l2solo/internal/gamedata"
	"strconv"
	"strings"
)

// PostgreSQL remains the search and pagination index. Check all fields that
// affect ordering, categories and grades before accepting indexed results.
func verifyItemIndex(ctx context.Context, db *sql.DB, c *gamedata.Catalog) error {
	rows, err := db.QueryContext(ctx, `SELECT code::integer,name,tag,props FROM world_observer.catalog
 WHERE kind='items' AND path NOT LIKE 'stats/items/custom/%'`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	seen := make(map[int32]bool)
	for rows.Next() {
		var id int32
		var name, tag string
		var raw json.RawMessage
		if err := rows.Scan(&id, &name, &tag, &raw); err != nil {
			return err
		}
		i, ok := c.Lookup(id)
		if !ok || seen[id] || name != i.Name || tag != i.Type {
			return fmt.Errorf("item index mismatch %d", id)
		}
		seen[id] = true
		var props map[string]any
		if err := json.Unmarshal(raw, &props); err != nil {
			return err
		}
		expected := i.Props()
		for _, k := range []string{"bodypart", "etcitem_type", "is_questitem", "handler", "crystal_type"} {
			if props[k] != expected[k] {
				return fmt.Errorf("item index mismatch %d %s", id, k)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(seen) != gamedata.Count {
		return fmt.Errorf("incomplete item index: %d", len(seen))
	}
	return nil
}

type catalogPage struct {
	Total  int             `json:"total"`
	Groups json.RawMessage `json:"groups"`
	Items  []struct {
		Code   string          `json:"code"`
		Source string          `json:"source"`
		Seq    int             `json:"seq"`
		Name   string          `json:"name"`
		Tag    string          `json:"tag"`
		Loot   lootTable       `json:"loot,omitempty"`
		Props  json.RawMessage `json:"props"`
		// An empty map is authoritative. A missing field allows legacy media fallback.
		Stats map[string]string `json:"stats,omitzero"`
	} `json:"items"`
}

func itemPage(body json.RawMessage, c *gamedata.Catalog) (json.RawMessage, error) {
	var page catalogPage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	for n := range page.Items {
		r := &page.Items[n]
		if strings.HasPrefix(r.Source, "stats/items/custom/") {
			continue
		}
		id, err := strconv.ParseInt(r.Code, 10, 32)
		if err != nil {
			return nil, err
		}
		i, ok := c.Lookup(int32(id))
		if !ok {
			return nil, fmt.Errorf("unknown indexed item %d", id)
		}
		r.Name, r.Tag = i.Name, i.Type
		r.Stats = i.StatsMap()
		r.Props, err = json.Marshal(i.Props())
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(page)
}
