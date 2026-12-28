package interlude

import (
	"bytes"
	"testing"
	"time"
)

func TestPlayerHitMessages(t *testing.T) {
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		name   string
		weapon itemDef
		crit   int32
		draws  []int32
		dead   bool
		want   [][]packet
	}{
		{"sword", itemDef{mask: 128}, 0, []int32{0, 999, 0, 0}, false, [][]packet{{packet{0x64}.ints(35, 1, 1, 37)}}},
		{"critical bow", itemDef{bow: true}, 1, []int32{0, 0, 0, 0}, false, [][]packet{{packet{0x64}.ints(44, 0), packet{0x64}.ints(35, 1, 1, 74)}}},
		{"bow miss", itemDef{bow: true}, 0, []int32{999}, false, [][]packet{{packet{0x64}.ints(43, 0)}}},
		{"dual", itemDef{mask: 16384}, 0, []int32{999, 0, 999, 0, 0}, false, [][]packet{{packet{0x64}.ints(43, 0)}, {packet{0x64}.ints(35, 1, 1, 18)}}},
		{"dead before impact", itemDef{bow: true}, 0, []int32{0, 999, 0, 0}, true, [][]packet{{packet{0x25}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &npc{id: 2, hp: 100, maxHP: 100, point: point{x: 10}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
			n.data.Stats.Defence.Physical = 76
			s := &play{game: &Game{reference: now}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, hp: map[int32]int32{n.id: n.hp}}
			equipTestWeapon(s, tc.weapon)
			draws := tc.draws
			if err := s.strike(now, n, template{accuracy: 11, attack: 37, pSpeed: 500, crit: tc.crit}, func(int32) int32 { v := draws[0]; draws = draws[1:]; return v }); err != nil {
				t.Fatal(err)
			}
			peerPackets(t, s, 5)
			if len(s.pending) != len(tc.want) {
				t.Fatal("impact count")
			}
			if tc.dead {
				n.hp = 0
				s.hp[n.id] = 0
			}
			tick := func(at time.Time) {
				t.Helper()
				if err := s.tick(at); err != nil {
					t.Fatal(err)
				}
			}
			for _, want := range tc.want {
				at := s.pending[0].at
				tick(at.Add(-time.Nanosecond))
				peerPackets(t, s)
				prev := n.hp
				tick(at)
				var ops []byte
				for _, p := range want {
					ops = append(ops, p[0])
				}
				if n.hp != prev {
					ops = append(ops, 14)
				}
				got := peerPackets(t, s, ops...)
				for i, p := range want {
					if !bytes.Equal(got[i], p) {
						t.Fatalf("got %x want %x", got[i], p)
					}
				}
				tick(at)
				peerPackets(t, s)
			}
		})
	}
}

func TestMonsterHitMessages(t *testing.T) {
	now := time.Unix(100, 0)
	for _, damage := range []int32{0, 7, 125} {
		a := &participant{id: 1}
		a.here.Store(&presence{})
		s := &play{selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}, life: life{actor: a, health: 100}}
		n := &npc{hp: 100, data: &npcData{Type: "Monster", Name: "Гремлин"}}
		n.hate = map[*participant]int64{a: 1}
		n.victim, n.hit, n.amount, n.ready = a, now, damage, now.Add(time.Second)
		respond := func(at time.Time) {
			t.Helper()
			if err := s.respond(n, at); err != nil {
				t.Fatal(err)
			}
		}
		respond(now.Add(-time.Nanosecond))
		peerPackets(t, s)
		respond(now)
		if damage == 0 {
			peerPackets(t, s)
		} else {
			ops := []byte{0x64, 14}
			if damage >= 100 {
				ops = append(ops, 6)
			}
			frames := peerPackets(t, s, ops...)
			want := packet{0x64}.ints(36, 2, 0).text("Гремлин").ints(1, damage)
			if !bytes.Equal(frames[0], want) || s.health != max(0, 100-float64(damage)) {
				t.Fatal(frames[0], s.health)
			}
		}
		respond(now)
		peerPackets(t, s)
	}
}
