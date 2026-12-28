package interlude

import (
	"testing"
	"time"
)

// CT0 0.1.27 CreatureAI.maybeMoveToPawn uses the template radius for
// either sex. Approach must stop strictly inside, not on the boundary.
func TestBowRangeApproach(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	s := &play{game: &Game{gamePack: gamePack{geo: geo}}, selected: &character{ObjectID: 1, PosX: regionX + 8, PosY: regionY + 8, Sex: 1}, stream: &stream{Conn: &packetSink{}}}
	s.actor = &participant{}
	n := &npc{id: 2, hp: 100, maxHP: 100, point: point{regionX + 8 + 519, regionY + 8, 0}, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Radius.Value = 11.8
	stats := template{reach: 500, radius: [2]float64{8.9, 6.25}}
	equipTestWeapon(s, itemDef{bow: true})
	limit := s.attackLimit(stats, n, nil)
	if !(518 <= limit && limit < 519) {
		t.Fatal(limit)
	}
	if err := s.attackOrFollow(time.Unix(100, 0), n, stats, 40, nil); err != nil {
		t.Fatal(err)
	}
	path := s.move.path
	if s.closingOn != n || len(path) == 0 || distance2(path[len(path)-1], n.point) >= 519 || len(s.pending) != 0 {
		t.Fatal("did not approach inside bow range")
	}
	if got := s.attackLimit(stats, n, &attackSkill{reach: 100}); got != 100+stats.radius[1]+n.data.Radius.Value {
		t.Fatal("skill", got)
	}
	equipTestWeapon(s, itemDef{})
	stats.reach = 40
	if got := s.attackLimit(stats, n, nil); got != 40+stats.radius[1]+n.data.Radius.Value {
		t.Fatal("melee", got)
	}
}

// Fixed Java arithmetic vectors, frontal shot with neutral traits,
// P.Atk 37.9, P.Def 76, spread rolls -5 and +5 percent, height delta 120.
func TestBowDamageDistance(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		x                           int32
		scale, crit, charged, melee bool
		want                        int32
	}{
		{"near", 16, false, false, false, false, 37},
		{"far", 500, false, false, false, false, 37},
		{"critical", 500, false, true, false, false, 75},
		{"soulshot", 500, false, false, true, false, 75},
		{"critical soulshot", 500, false, true, true, false, 151},
		{"near scaled", 16, true, false, false, false, 30},
		{"far scaled", 500, true, false, false, false, 34},
		{"critical scaled", 500, true, true, false, false, 69},
		{"both scaled", 500, true, true, true, false, 140},
		{"melee unchanged", 16, true, false, false, true, 37},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(100, 0)
			s := &play{game: &Game{reference: now, distanceBowDamage: tc.scale}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}}
			equipTestWeapon(s, itemDef{bow: !tc.melee})
			if tc.charged {
				s.shots.loaded[1] = 1835
			}
			n := &npc{id: 2, point: point{x: tc.x, z: 120}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
			n.data.Stats.Defence.Physical = 76
			draws := []int32{0, 999, 0, 10}
			if tc.crit {
				draws[1] = 0
			}
			roll := func(bound int32) int32 {
				if len(draws) == 0 || draws[0] >= bound {
					t.Fatal("unexpected roll")
				}
				v := draws[0]
				draws = draws[1:]
				return v
			}
			if err := s.strike(now, n, template{attack: 37.9, pSpeed: 500, crit: 10, spread: 5}, roll); err != nil {
				t.Fatal(err)
			}
			if len(draws) != 0 || len(s.pending) != 1 || s.pending[0].damage != tc.want {
				t.Fatalf("impacts %+v want %d", s.pending, tc.want)
			}
		})
	}
	if rangedBowDamage(1, point{}, point{x: 16}) != 0 {
		t.Fatal("unexpected second damage floor")
	}
}
