package main

import "encoding/json"

type catalogPage struct {
	Total  int                       `json:"total"`
	Groups map[string]map[string]int `json:"groups"`
	Items  []catalogRow              `json:"items"`
}
type catalogRow struct {
	Role                    string `json:"role,omitempty"`
	category, grade, search string
	Code                    string          `json:"code"`
	Source                  string          `json:"source"`
	Seq                     int             `json:"seq"`
	Name                    string          `json:"name"`
	Tag                     string          `json:"tag"`
	Loot                    lootTable       `json:"loot,omitempty"`
	Props                   json.RawMessage `json:"props"`
	// An empty map is authoritative. A missing field allows legacy media fallback.
	Stats map[string]string `json:"stats,omitzero"`
}
