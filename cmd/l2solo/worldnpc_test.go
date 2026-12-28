package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"l2solo/internal/gamedata"
)

func TestNPCObserverProjection(t *testing.T) {
	root := os.Getenv("TEST_OBSERVER_JSON")
	if root == "" {
		t.Skip("requires private CT0 JSON pack")
	}
	data, err := loadWorldCatalog(t.Context(), root, os.Getenv("TEST_ITEMS_JSON"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, kind := range []string{"npcs", "raids"} {
		for _, r := range data.rows[kind] {
			if strings.HasPrefix(r.Source, "stats/npcs/custom/") {
				continue
			}
			var p struct{ ID, Name, Type, Level string }
			if err := json.Unmarshal(r.Props, &p); err != nil || p.ID != r.Code || p.Type != r.Tag || p.Name != "" && p.Name != r.Name || p.Level == "" || seen[r.Code] {
				t.Fatal(r.Code, err)
			}
			seen[r.Code] = true
		}
	}
	if len(seen) != gamedata.NPCCount {
		t.Fatal(len(seen))
	}
	for _, q := range []string{"35060", "13015", "Monster"} {
		if data.page("npcs", q, "", "", 0, nil).Total == 0 {
			t.Fatal(q)
		}
	}
}
