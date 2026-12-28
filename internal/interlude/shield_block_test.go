package interlude

import (
	"bytes"
	"math"
	"os"
	"testing"
	"time"
)

func TestShieldSector(t *testing.T) {
	for _, tc := range []struct {
		dir            float64
		heading, width int32
		ok             bool
	}{
		{60, 0, 120, true}, {math.Nextafter(60, 61), 0, 120, false}, {60.1, 0, 121, false},
		{90, 0, 120, false}, {180, 0, 120, false}, {359, 0, 120, false}, {1, 65535, 120, false},
		{359, 0, 360, true}, {180, 32768, 120, true}, {120, 32768, 120, false},
	} {
		if shieldSector(tc.dir, tc.heading, tc.width) != tc.ok {
			t.Fatal(tc)
		}
	}
}

func TestMeleeShieldBlock(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, pDef: 100, mods: mods}
	n := &npc{id: 2, point: point{regionX + 104, regionY + 104, 0}, data: &npcData{Type: "Monster", Level: 1}}
	n.data.armed = true // No spread rolls.
	n.data.Stats.Attack.Power = 100
	n.data.Stats.Attack.Speed = 300
	n.data.Stats.Attack.Reach = 64
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
	defer s.leave()
	s.selected.PosX -= 32
	shield := held{def: itemDef{kind: 1, slot: 8, stats: map[string]int32{"rShld": 20, "sDef": 47}}}
	shield.EquippedSlot = 8
	sigil := shield
	sigil.def.sigil = true
	arrow := shield
	arrow.def.kind = 4
	for _, tc := range []struct {
		name           string
		gear           bag
		heading        int32
		rolls          []int32
		damage, notice int32
		flags          byte
	}{
		{"front", bag{shield}, 0, []int32{0, 90, 19, 999}, 49, 111, 64},
		{"rate boundary", bag{shield}, 0, []int32{0, 90, 20, 999}, 76, 0, 0},
		{"perfect", bag{shield}, 0, []int32{0, 91, 999}, 1, 1281, 64},
		{"miss", bag{shield}, 0, []int32{999}, 0, 0, 128},
		{"side", bag{shield}, 16384, []int32{0, 999}, 83, 0, 0},
		{"back", bag{shield}, 32768, []int32{0, 999}, 91, 0, 0},
		{"empty", nil, 0, []int32{0, 999}, 76, 0, 0},
		{"sigil", bag{sigil}, 0, []int32{0, 999}, 76, 0, 0},
		{"arrow", bag{arrow}, 0, []int32{0, 999}, 76, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.selected.Heading = tc.heading
			s.bags[s.selected.ObjectID] = tc.gear
			draws := tc.rolls
			msg, notice := s.counterWithRoll(n, time.Unix(100, 0), func(bound int32) int32 {
				if len(draws) == 0 || draws[0] >= bound {
					t.Fatalf("invalid draw %v bound %d", draws, bound)
				}
				v := draws[0]
				draws = draws[1:]
				return v
			})
			var want packet
			if tc.notice != 0 {
				want = packet{0x64}.ints(tc.notice, 0)
			}
			if len(draws) != 0 || len(msg) < 14 || msg[13] != tc.flags || n.amount != tc.damage || !bytes.Equal(notice, want) {
				t.Fatalf("damage %d, attack %x notice %x", n.amount, msg, notice)
			}
		})
	}
}

func TestLeatherShieldPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	var p gamePack
	d, err := p.readItem(root, 18)
	if err != nil {
		t.Fatal(err)
	}
	if d.kind != 1 || d.slot != 8 || d.sigil || d.stats["sDef"] != 47 || d.stats["rShld"] != 20 {
		t.Fatal(d)
	}
}
