// Copyright (c) 2013 L2jMobius
// SPDX-License-Identifier: GPL-3.0-or-later
// Ported from Living Worlds 485ebb43 BotTraits and BotLook.

// Package livingpop contains rules ported from the supplied Living Worlds
// livingpop sources. It has no dependency on the local sandbox simulation.
package livingpop

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
)

// java.util.Random's deterministic sequence, for simulation only.
type dice uint64

const multiplier = 0x5deece66d

func seeded(seed int64) dice { return dice((uint64(seed) ^ multiplier) & ((1 << 48) - 1)) }
func (r *dice) next(bits uint) uint32 {
	*r = (*r*multiplier + 11) & ((1 << 48) - 1)
	return uint32(*r >> (48 - bits))
}
func (r *dice) bounded(n uint32) int {
	for {
		bits := r.next(31)
		if n&(n-1) == 0 {
			return int(uint64(bits) * uint64(n) >> 31)
		}
		v := bits % n
		if int32(bits-v+n-1) >= 0 {
			return int(v)
		}
	}
}

type Traits struct {
	Sociability int `json:"sociability"`
	Ambition    int `json:"ambition"`
	Loyalty     int `json:"loyalty"`
	Aggression  int `json:"aggression"`
	Greed       int `json:"greed"`
}

func clamp(v int) int { return max(0, min(100, v)) }
func Roll(id int64) Traits {
	r := seeded(id ^ multiplier ^ 0x7472616974)
	trait := func() int { return (r.bounded(101) + r.bounded(101) + 1) / 2 }
	return Traits{trait(), trait(), trait(), trait(), trait()}
}

func StoredTraits(data []byte, id int64) (Traits, bool) {
	var v map[string]json.RawMessage
	if json.Unmarshal(data, &v) != nil {
		return Traits{}, false
	}
	read := func(key string) (int, bool) {
		var n *float64
		if json.Unmarshal(v[key], &n) != nil || n == nil {
			return 0, false
		}
		return clamp(int(*n)), true
	}
	var t Traits
	for key, dst := range map[string]*int{"sociability": &t.Sociability, "ambition": &t.Ambition, "loyalty": &t.Loyalty, "aggression": &t.Aggression} {
		n, ok := read(key)
		if !ok {
			return Traits{}, false
		}
		*dst = n
	}
	if n, ok := read("greed"); ok {
		t.Greed = n
	} else {
		t.Greed = Roll(id).Greed
	}
	return t, true
}
func (t Traits) Describe() string {
	return fmt.Sprintf("sociability %d, ambition %d, loyalty %d, aggression %d, greed %d", t.Sociability, t.Ambition, t.Loyalty, t.Aggression, t.Greed)
}

func Look(name string) [4]int {
	key := strings.ToLower(name)
	var hash int32
	for _, c := range utf16.Encode([]rune(key)) {
		hash = 31*hash + int32(c)
	}
	r := seeded(multiplier ^ int64(hash))
	coin := r.next(1) != 0
	female := 0
	if key == "sateya" || key != "aisateriok" && key != "aisonofzion" && coin {
		female = 1
	}
	return [4]int{female, r.bounded(3), r.bounded(uint32(5 + 2*female)), r.bounded(4)}
}
