package interlude

import (
	"testing"
	"time"
)

func TestLethalThresholds(t *testing.T) {
	for _, full := range []int32{6, 8} {
		w := attackSkill{magicLevel: 76, fullLethal: full, halfLethal: 2}
		for _, f := range []float64{.75, 1, 1.25} {
			first, last := int(float64(full)*f*10000), int(float64(full+2)*f*10000)
			for draw, want := range map[int]lethalResult{0: fullLethal, first - 1: fullLethal, first: halfLethal, last - 1: halfLethal, last: noLethal} {
				if got := w.lethalRoll(82, f, draw); got != want {
					t.Fatal(full, f, draw, got)
				}
			}
		}
		if w.lethalRoll(83, 1, 0) != noLethal || w.lethalRoll(76, 0, 0) != noLethal {
			t.Fatal("level or immunity")
		}
	}
}

func TestLethalPvE(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 1)
	n := s.visible[29]
	n.data.Stats.Defence.Physical = 100
	w := &attackSkill{id: 344, element: -1, magicLevel: 76, fullLethal: 8, halfLethal: 2, blow: 20, power: 200}
	now := time.Now()
	for _, tc := range []struct {
		draw int
		want int32
	}{{100000, 10000}, {80000, 5000}, {0, 1}, {85000, 1}} {
		tests := 0
		err := s.areaStrike(n, template{attack: 1}, w, now, false, func(k int) int {
			if k == 1000000 {
				tests++
				return tc.draw
			}
			return k - 1
		})
		if err != nil || n.hp != tc.want || tests != 1 || n.damage[s.actor] != 0 {
			t.Fatal("missed blow", tc, n.hp, err, tests)
		}
	}
	n.hp = 10000
	if err := s.landLethal(n, w, now, 200, 1, func(int) int { return 85000 }); err != nil || n.hp != 4900 || n.damage[s.actor] != 200 {
		t.Fatal("direct damage before half", err, n.hp)
	}
	for _, id := range []int32{35062, 35410, 35375, 35629, 35630, 35631} {
		n.data.ID = id
		if n.lethalAllowed() {
			t.Fatal("protected", id)
		}
	}
	n.data.ID = 20003
	n.raid = &raidParty{boss: n}
	if err := s.landLethal(n, w, now, 0, 1, func(int) int { t.Fatal("raid roll"); return 0 }); err != nil || n.hp != 4900 {
		t.Fatal(err, n.hp)
	}
}

func TestLethalDuel(t *testing.T) {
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
		effect lethalResult
		damage int32
		hp     float64
		cp     int32
	}{
		{noLethal, 30, 200, 70}, {halfLethal, 150, 150, 1}, {fullLethal, 0, 1, 1},
	} {
		b.health, b.matchCP = 200, 100
		b.seat.hits <- matchHit{damage: tc.damage, animation: packet{5}, lethal: tc.effect}
		if err := b.matchTick(); err != nil || b.health != tc.hp || b.matchCP != tc.cp || b.seat == nil {
			t.Fatal(tc, b.health, b.matchCP, err)
		}
		if tc.effect != noLethal {
			select {
			case msg := <-a.inbox:
				if string(msg) != string(tc.effect.notice(false)) {
					t.Fatal("notice", msg)
				}
			default:
				t.Fatal("missing confirmation")
			}
		}
	}
	b.health, b.matchCP = 10, 1
	b.seat.hits <- matchHit{damage: 20, animation: packet{5}, lethal: fullLethal}
	if err := b.matchTick(); err != nil || b.seat != nil || len(a.inbox) != 0 {
		t.Fatal("lethal confirmed after defeat", err)
	}
}
