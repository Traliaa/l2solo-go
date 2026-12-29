package interlude

import (
	"testing"
	"time"
)

func TestFocusPositions(t *testing.T) {
	now := time.Unix(100, 0)
	a, _ := peerPair(t)
	a.selected.PosX, a.selected.PosY = 0, 0
	stats := template{attack: 1000, pSpeed: 500, crit: 100, focus: focusFactors{damage: [3]float64{.7, 1.3, 1.6}, rate: [3]float64{.7, 1.3, 1.6}}}
	n := &npc{id: 29, point: point{x: 50}, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Defence.Physical = 76
	for _, tc := range []struct{ heading, threshold, damage int32 }{
		{0x8000, 70, 1400}, {0x2000, 130, 2860}, {0x6000, 130, 2860}, {0xa000, 130, 2860}, {0xe000, 130, 2860}, {0, 160, 3840},
	} {
		n.heading = tc.heading
		_, pos := a.game.bonus.condition(position(a.selected), n, false)
		if !stats.autoCritical(pos, tc.threshold-1) || stats.autoCritical(pos, tc.threshold) {
			t.Fatal("threshold", tc, pos)
		}
		a.pending = nil
		zero := func(int32) int32 { return 0 }
		if err := a.strike(now, n, stats, zero); err != nil || len(a.pending) != 1 || a.pending[0].damage != tc.damage {
			t.Fatal("PvE", tc, a.pending, err)
		}
		v := &peerView{point: n.point, heading: n.heading, defence: 76}
		if dmg, flags := a.matchDamage(now, stats, v, nil, pvpPhysical, 1, 1, zero); dmg != tc.damage || flags != 0x20 {
			t.Fatal("duel", tc, dmg, flags)
		}
	}
	// Flat crit damage remains outside the positional modifier.
	stats.focus.damage = [3]float64{.7, 0, 1.9}
	for _, tc := range []struct {
		pos  float64
		want int32
	}{{1, 911}, {1.1, 1161}, {1.2, 1801}} {
		if got := stats.mortalBlow(&attackSkill{blow: 100}, 1000, 1, tc.pos, 77, 1, false, 0, 10); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func checkFocusEffects(t *testing.T, buff func(int32, int32) herbEffect, now time.Time) {
	t.Helper()
	var s play
	for _, id := range []int32{355, 356, 357} {
		h := buff(id, 1)
		if !s.applyModifier(now, h) || len(s.boosts) != 1 || !h.until.Equal(now.Add(120*time.Second)) {
			t.Fatal("focus replacement", id)
		}
		v := template{boosts: s.boosts}.spiritStats()
		ordinary := [3]float64{.7, 1.3, 1.6}
		switch id {
		case 355:
			if v.criticalRate != .7 || v.blowRate != 1.6 || v.focus.damage != [3]float64{.7, 0, 1.9} {
				t.Fatal(id, v)
			}
		case 356:
			if v.focus.rate != ordinary || v.focus.damage != [3]float64{} || v.blowRate != 1 || v.criticalRate != 1 {
				t.Fatal(id, v)
			}
		case 357:
			if v.focus.damage != ordinary || v.focus.rate != [3]float64{} {
				t.Fatal(id, v)
			}
		}
	}
}
