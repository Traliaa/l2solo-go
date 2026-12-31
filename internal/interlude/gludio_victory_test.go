package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

func TestGludioImmediateVictory(t *testing.T) {
	type side = storage.SiegeClansRow
	a, b := side{Clan: 1, Alliance: 7}, side{Clan: 2, Alliance: 7}
	independent := side{Clan: 2}
	for _, tc := range []struct {
		name         string
		lord, winner int32
		sides        []side
		want         bool
	}{
		{"one alliance", 0, 1, []side{a, b}, true},
		{"winner last", 0, 2, []side{a, b}, true},
		{"unaffiliated", 0, 1, []side{{Clan: 1}, independent}, false},
		{"two alliances", 0, 1, []side{a, {Clan: 2, Alliance: 8}}, false},
		{"one independent", 0, 1, []side{a, independent}, false},
		{"defended", 0, 1, []side{a, b, {Clan: 3, Defending: true, Alliance: 7}}, false},
		{"incumbent without registration", 3, 1, []side{a, b}, false},
		{"solo without alliance", 0, 2, []side{independent}, true},
		{"solo with alliance", 0, 1, []side{a}, true},
		{"defender alone", 0, 1, []side{{Clan: 1, Defending: true}}, false},
		{"winner absent", 0, 3, []side{a, b}, false},
		{"no attackers", 0, 1, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gludioImmediateVictory(tc.lord, tc.winner, tc.sides); got != tc.want {
				t.Fatalf("immediate victory = %v, want %v", got, tc.want)
			}
		})
	}
}
