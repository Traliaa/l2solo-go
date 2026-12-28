package interlude

import (
	"testing"
	"time"
)

func equipTestWeapon(s *play, def itemDef) {
	gear := bag{{def: def}}
	gear[0].EquippedSlot = 7
	s.bags = map[int32]bag{s.selected.ObjectID: gear}
}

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
		{"dual both miss", true, true, 10, []int32{999, 999}, []int32{0, 0}, []byte{0x90, 0x90}},
		{"dual first miss", true, true, 10, []int32{999, 0, 999, 10, 10}, []int32{0, 37}, []byte{0x90, 0x10}},
		{"dual second miss", false, true, 10, []int32{0, 999, 999, 10, 10}, []int32{18, 0}, []byte{0, 0x80}},
		{"dual", false, true, 10, []int32{0, 0, 999, 20, 20, 999, 0, 0}, []int32{22, 14}, []byte{0, 0}},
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
				if (!tc.dual && i >= 2) || (tc.dual && i >= 2 && (i-2)%3 != 0) {
					want = 2*tc.spread + 1
				}
				if bound != want || tc.draws[i] >= bound {
					t.Fatalf("draw %d bound %d want %d", i, bound, want)
				}
				i++
				return tc.draws[i-1]
			}
			if tc.dual {
				equipTestWeapon(s, itemDef{mask: 16384})
			}
			if err := s.strike(now, n, stats, roll); err != nil {
				t.Fatal(err)
			}
			if len(s.pending) != len(tc.damage) {
				t.Fatal("impact count")
			}
			frame := sink.buf.Bytes()
			for j, h := range s.pending {
				if tc.dual && h.at.Sub(now) != time.Duration(j+1)*250*time.Millisecond {
					t.Fatalf("dual impact %d after %v", j, h.at.Sub(now))
				}
				off := 11 + j*23
				if h.damage != tc.damage[j] || h.flags != tc.flags[j] || len(frame) < off+5 || frame[2] != 5 || int32(le.Uint32(frame[off:])) != h.damage || frame[off+4] != h.flags {
					t.Fatalf("impact %d: damage %d want %d flags %x frame %x", j, h.damage, tc.damage[j], h.flags, frame)
				}
			}
			if i != len(tc.draws) {
				t.Fatalf("used %d of %d rolls", i, len(tc.draws))
			}
			allMissed := true
			for _, flag := range tc.flags {
				allMissed = allMissed && flag&0x80 != 0
			}
			if (s.shots.loaded[1] != 0) != (tc.charged && allMissed) {
				t.Fatal("shot consumption")
			}
		})
	}
}

func TestMonsterHitFloor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		attack float64
		hit    int32
		dual   bool
		want   int32
		miss   bool
	}{
		{"zero", 0, 0, false, 0, false},
		{"fraction", 1, 0, false, 1, false},
		{"one", 10, 0, false, 1, false},
		{"truncate", 19, 0, false, 1, false},
		{"two", 20, 0, false, 2, false},
		{"threshold", 1, 800, false, 1, false},
		{"miss", 1, 801, false, 0, true},
		{"dual divides after floor", 1, 0, true, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &npc{id: 2, point: point{x: 10}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
			n.data.Stats.Defence.Physical = 760
			s := &play{game: &Game{}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}}
			stats := template{accuracy: 11, attack: tc.attack, pSpeed: 500}
			roll := func(bound int32) int32 {
				if bound == 1000 {
					return tc.hit
				}
				return 0
			}
			if tc.dual {
				equipTestWeapon(s, itemDef{mask: 16384})
			}
			if err := s.strike(time.Unix(100, 0), n, stats, roll); err != nil {
				t.Fatal(err)
			}
			if len(s.pending) == 0 {
				t.Fatal("missing impact")
			}
			for _, h := range s.pending {
				if h.damage != tc.want || (h.flags&0x80 != 0) != tc.miss {
					t.Fatalf("damage %d flags %x", h.damage, h.flags)
				}
			}
		})
	}
}

func TestMonsterCounterHitFloor(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, pDef: 1000, mods: mods}
	n := &npc{id: 2, point: point{regionX + 8, regionY + 8, 0}, data: &npcData{Type: "Monster", Level: 1}}
	n.data.Stats.Attack.Power = 1
	n.data.Stats.Attack.Speed = 300
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
	defer s.leave()
	for _, tc := range []struct {
		armed        bool
		roll, damage int32
	}{{false, 800, 1}, {true, 800, 1}, {false, 801, 0}, {true, 801, 0}} {
		n.data.armed = tc.armed
		msg, _ := s.counterWithRoll(n, time.Unix(100, 0), func(bound int32) int32 {
			if bound == 1000 {
				return tc.roll
			}
			return 0
		})
		if len(msg) < 14 || n.amount != tc.damage || int32(le.Uint32(msg[9:])) != tc.damage {
			t.Fatalf("counter roll %d damage %d packet %x", tc.roll, n.amount, msg)
		}
	}
}

func TestHitRateConditions(t *testing.T) {
	for _, tc := range []struct{ mod, want int }{{100, 800}, {90, 720}, {110, 880}, {105, 840}, {103, 824}, {97, 776}, {0, 200}, {150, 980}} {
		if got := hitRate(11, 11, tc.mod); got != tc.want {
			t.Fatalf("mod %d got %d want %d", tc.mod, got, tc.want)
		}
	}
}
