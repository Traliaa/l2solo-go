// Copyright (c) 2013 L2jMobius
// SPDX-License-Identifier: GPL-3.0-or-later
// Ported from Living Worlds 485ebb43 ColdProgression, PotionPlanner,
// PartyRoomRules and the eligibility checks in BotDuels.
package livingpop

import (
	"math"
	"strings"
	"unicode/utf16"
)

type Progress struct {
	Level        int
	ExpIntoLevel int64
}
type Rate func(level int) int64

func Resolve(level int, exp, elapsed int64, capLevel int, required, perMinute Rate) Progress {
	level = max(1, level)
	exp = max(0, exp)
	if level >= capLevel {
		return Progress{capLevel, 0}
	}
	if elapsed <= 0 || required == nil || perMinute == nil {
		return Progress{level, exp}
	}
	for level < capLevel && elapsed > 0 {
		target := max(1, required(level))
		if exp >= target {
			exp -= target
			level++
			continue
		}
		rate := perMinute(level)
		if rate <= 0 {
			break
		}
		perMS := float64(rate) / 60000
		cost := float64(target-exp) / perMS
		if cost <= float64(elapsed) {
			elapsed -= int64(math.Ceil(cost))
			level++
			exp = 0
		} else {
			exp += int64(math.Floor(perMS * float64(elapsed)))
			elapsed = 0
		}
	}
	if level >= capLevel {
		return Progress{capLevel, 0}
	}
	return Progress{level, max(0, min(exp, max(1, required(level))-1))}
}

func ChoosePotions(killsPerMinute func(float64) float64, need, value, price float64) float64 {
	if need <= 0 {
		return 0
	}
	if value <= 0 || price <= 0 {
		return need
	}
	best, profit := 0.0, math.Inf(-1)
	for _, share := range [...]float64{0, 0.25, 0.5, 0.75, 1} {
		amount := need * share
		gain := killsPerMinute(amount)*60*value - amount*price
		if gain > profit+1e-9 {
			profit = gain
			best = amount
		}
	}
	return best
}

type Show int

const (
	Nothing Show = iota
	WaitingList
	Room
)
const MaxMembers = 9

func PartyRoom(wants bool, members int, leads, serving, hunting, blocked bool) Show {
	if serving || !hunting || blocked || !leads {
		return Nothing
	}
	if members < 2 {
		if wants {
			return WaitingList
		}
		return Nothing
	}
	if members < MaxMembers {
		return Room
	}
	return Nothing
}
func PlayableCap(configured int) int     { return configured - 1 }
func MinLevel(level, gap int) int        { return max(1, level-gap) }
func MaxLevel(level, gap, limit int) int { return min(max(limit, level), level+gap) }
func RoomTitle(zone string) string {
	if strings.TrimSpace(zone) == "" {
		return "Hunting party"
	}
	units := utf16.Encode([]rune("Hunting " + strings.TrimFunc(zone, func(r rune) bool { return r <= 32 })))
	return string(utf16.Decode(units[:min(len(units), 30)]))
}

func (t *Traits) AcceptsDuel(enabled bool, level, challenger int) bool {
	return enabled && t != nil && t.Aggression >= 30 && level-challenger <= 5 && challenger-level <= 5
}
func (t *Traits) MayChallenge(enabled bool) bool { return enabled && t != nil && t.Aggression >= 60 }
