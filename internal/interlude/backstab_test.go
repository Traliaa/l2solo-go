package interlude

import (
	"testing"
	"time"
)

func backstabFixture() *attackSkill {
	return &attackSkill{id: 30, rank: 1, power: 200, magicLevel: 38, blow: 30, physicalCrit: 20, fullLethal: 4, halfLethal: 1, element: -1, reach: 40}
}

func TestBackstabHeading(t *testing.T) {
	a, _ := peerPair(t)
	w := backstabFixture()
	v := &peerView{point: point{x: a.selected.PosX + 20}, defence: 77}
	for _, tc := range []struct {
		heading int32
		chance  int32
		shot    float64
		want    int32
	}{
		{0, 59, 1, 360}, {0, 60, 1, 0}, {0x1fff, 59, 2, 524}, {0x2000, 44, 1, 330}, {0x2000, 45, 1, 0},
		{0x6000, 44, 1, 330}, {0x6001, 0, 1, 0}, {0x8000, 0, 1, 0}, {0x9fff, 0, 1, 0},
		{0xa000, 44, 1, 330}, {0xe000, 44, 1, 330}, {0xe001, 59, 1, 360},
	} {
		v.heading = tc.heading
		draws := 0
		dmg, _ := a.matchDamage(time.Now(), template{attack: 100}, v, w, pvpPhysical, tc.shot, 1, func(k int32) int32 {
			draws++
			if k == 100 {
				return tc.chance
			}
			return k - 1
		})
		if dmg != tc.want || (tc.heading > 0x6000 && tc.heading < 0xa000 && draws != 0) {
			t.Fatal(tc, dmg, draws)
		}
	}
	v.heading = 0
	v.blockAngle, v.blockRate, v.blockDef = 360, 100, 77
	for _, tc := range []struct{ chance, critical, want int32 }{{90, 200, 180}, {90, 199, 360}, {91, 200, 1}, {91, 199, 2}} {
		draws := 0
		dmg, _ := a.matchDamage(time.Now(), template{attack: 100}, v, w, pvpPhysical, 1, 1, func(k int32) int32 {
			draws++
			if k == 1000 {
				return tc.critical
			}
			if draws == 2 {
				return tc.chance
			}
			return 0
		})
		if dmg != tc.want {
			t.Fatal(tc, dmg)
		}
	}
}

func TestBackstabSeparateLethal(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.heading = 0xc000
	n.data.Stats.Defence.Physical = 77
	n.data.Level = 11
	w := backstabFixture()
	for _, tc := range []struct {
		draw int
		want int32
	}{{50000, 10000}, {49999, 5000}, {40000, 5000}, {39999, 1}} {
		n.hp = 10000
		rolls := 0
		err := a.areaStrike(n, template{attack: 100}, w, time.Now(), true, func(k int) int {
			if k != 1000000 {
				t.Fatal("front position should skip primary blow", k)
			}
			rolls++
			return tc.draw
		})
		if err != nil || n.hp != tc.want || rolls != 1 || n.damage[a.actor] != 0 {
			t.Fatal(tc, n.hp, rolls, err)
		}
	}
	if w.lethalRoll(45, 1, 0) != noLethal || w.lethalRoll(44, 1, 0) != fullLethal {
		t.Fatal("level gap")
	}
}

func TestBackstabBypassesCP(t *testing.T) {
	a, b := peerPair(t)
	a.joinChat()
	a.publishPeer()
	b.publishPeer()
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, s := range []*play{a, b} {
		if err := s.syncMatch(); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		id     int32
		lethal lethalResult
		hp     float64
		cp     int32
	}{
		{263, noLethal, 200, 70}, {30, noLethal, 170, 100}, {30, halfLethal, 170, 1}, {30, fullLethal, 1, 1},
	} {
		b.health, b.matchCP = 200, 100
		w := backstabFixture()
		w.id = tc.id
		b.seat.hits <- matchHit{damage: 30, animation: packet{5}, attempt: a.physicalAttempt(template{}, w, 0), lethal: tc.lethal}
		if err := b.matchTick(); err != nil || b.health != tc.hp || b.matchCP != tc.cp {
			t.Fatal(tc, b.health, b.matchCP, err)
		}
	}
}
