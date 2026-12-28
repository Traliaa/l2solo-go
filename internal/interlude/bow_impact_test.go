package interlude

import (
	"os"
	"testing"
	"time"
)

// CT0 Creature.doAttack: 500000 / 333 = 1501 ms, melee truncates to 750.
func TestBowImpactTime(t *testing.T) {
	for _, tc := range []struct {
		name   string
		weapon itemDef
		miss   bool
		delay  time.Duration
	}{
		{"bow hit", itemDef{bow: true, mask: 16384}, false, 1501 * time.Millisecond},
		{"bow miss", itemDef{bow: true, mask: 16384}, true, 1501 * time.Millisecond},
		{"sword hit", itemDef{mask: 128}, false, 750 * time.Millisecond},
		{"sword miss", itemDef{mask: 128}, true, 750 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			n := &npc{id: 2, hp: 100, maxHP: 100, point: point{x: 10}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
			n.data.Stats.Defence.Physical = 76
			sink := &packetSink{}
			s := &play{
				game: &Game{reference: now}, selected: &character{ObjectID: 1},
				stream: &stream{Conn: sink}, target: n.id, visible: map[int32]*npc{n.id: n},
			}
			equipTestWeapon(s, tc.weapon)
			stats := template{accuracy: 11, attack: 37, pSpeed: 333}
			roll := func(bound int32) int32 {
				if tc.miss {
					return bound - 1
				}
				return 0
			}
			// DistanceBowDamage is disabled in CT0 0.1.27.
			if tc.weapon.bow {
				n.x = 500
			}
			if err := s.strike(now, n, stats, roll); err != nil {
				t.Fatal(err)
			}
			if len(s.pending) != 1 || !s.pending[0].at.Equal(now.Add(tc.delay)) || !s.ready.Equal(now.Add(1501*time.Millisecond)) {
				t.Fatalf("impacts %v ready %v", s.pending, s.ready)
			}
			frame := sink.buf.Bytes()
			if len(frame) < 30 || frame[2] != 5 || le.Uint16(frame[28:]) != 0 || (frame[15]&0x80 != 0) != tc.miss {
				t.Fatalf("attack %x", frame)
			}
			at := now.Add(tc.delay)
			if err := s.tick(at.Add(-time.Millisecond)); err != nil || n.hp != 100 || len(s.pending) != 1 {
				t.Fatal("early impact", n.hp, err)
			}
			want := int32(63)
			if tc.miss {
				want = 100
			}
			if err := s.tick(at); err != nil || n.hp != want || len(s.pending) != 0 {
				t.Fatal("wrong impact", n.hp, err)
			}
		})
	}
}

func TestBowImpactPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	var p gamePack
	bow, err := p.readItem(root, 14)
	if err != nil || !bow.bow || bow.slot != 7 || bow.mask != 16384 {
		t.Fatalf("bow metadata: slot=%d mask=%d bow=%t err=%v", bow.slot, bow.mask, bow.bow, err)
	}
}
