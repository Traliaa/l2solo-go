package interlude

import (
	"testing"
	"time"
)

// CT0 0.1.27 Formulas.calcPhysDam, frontal hit, P.Atk 37, P.Def 76,
// neutral class, attribute and trait factors. Rolls are zero-based RNG outputs.
func TestMonsterAutoHitRolls(t *testing.T) {
	for _, tc := range []struct {
		name          string
		charged, dual bool
		spread        int32
		draws         []int32
		damage        []int32
		flags         []byte
	}{
		{"opposite", false, false, 10, []int32{0, 999, 0, 20}, []int32{36}, []byte{0}},
		{"maximum", false, false, 10, []int32{0, 999, 20, 20}, []int32{44}, []byte{0}},
		{"minimum", false, false, 10, []int32{0, 999, 0, 0}, []int32{29}, []byte{0}},
		{"no spread", false, false, 0, []int32{0, 999, 0, 0}, []int32{37}, []byte{0}},
		{"critical", false, false, 10, []int32{0, 0, 0, 20}, []int32{73}, []byte{0x20}},
		{"soulshot", true, false, 10, []int32{0, 999, 3, 14}, []int32{71}, []byte{0x10}},
		{"both", true, false, 10, []int32{0, 0, 3, 14}, []int32{143}, []byte{0x30}},
		{"miss", true, false, 10, []int32{999}, []int32{0}, []byte{0x90}},
		{"dual", false, true, 10, []int32{0, 999, 20, 20, 0, 999, 0, 0}, []int32{22, 14}, []byte{0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			n := &npc{id: 2, point: point{x: 10}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
			n.data.Stats.Defence.Physical = 76
			sink := &packetSink{}
			s := &play{game: &Game{reference: now}, selected: &character{ObjectID: 1}, stream: &stream{Conn: sink}}
			if tc.charged {
				s.shots.loaded[1] = 1835
			}
			stats := template{attack: 37, pSpeed: 500, crit: 10, spread: tc.spread}
			i := 0
			roll := func(bound int32) int32 {
				t.Helper()
				if i >= len(tc.draws) {
					t.Fatal("unexpected extra roll")
				}
				want := int32(1000)
				if i%4 >= 2 {
					want = 2*tc.spread + 1
				}
				if bound != want || tc.draws[i] >= bound {
					t.Fatalf("draw %d bound %d want %d", i, bound, want)
				}
				i++
				return tc.draws[i-1]
			}
			if err := s.strike(now, n, stats, tc.dual, roll); err != nil {
				t.Fatal(err)
			}
			if len(s.pending) != len(tc.damage) {
				t.Fatal("impact count")
			}
			frame := sink.buf.Bytes()
			for j, h := range s.pending {
				off := 11 + j*23
				if h.damage != tc.damage[j] || h.flags != tc.flags[j] || len(frame) < off+5 || frame[2] != 5 || int32(le.Uint32(frame[off:])) != h.damage || frame[off+4] != h.flags {
					t.Fatalf("impact %d: damage %d want %d flags %x frame %x", j, h.damage, tc.damage[j], h.flags, frame)
				}
			}
			if i != len(tc.draws) {
				t.Fatalf("used %d of %d rolls", i, len(tc.draws))
			}
			if (s.shots.loaded[1] != 0) != (tc.charged && tc.flags[0]&0x80 != 0) {
				t.Fatal("shot consumption")
			}
		})
	}
}
