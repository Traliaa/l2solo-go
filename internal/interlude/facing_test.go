package interlude

import (
	"testing"
	"time"
)

func TestCounterTurnsBeforeNextArrow(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, pDef: 1000, mods: mods}
	n := &npc{id: 2, hp: 100, maxHP: 100, respawn: time.Second, point: point{regionX + 104, regionY + 104, 0}, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Attack.Speed = 300
	n.data.Stats.Attack.Reach = 40
	n.data.Stats.Defence.Physical = 76
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
	defer s.leave()
	s.selected.PosX -= 32
	equipTestWeapon(s, itemDef{bow: true})
	now := time.Unix(100, 0)
	fire := func() {
		t.Helper()
		if err := s.strike(now, n, template{attack: 40, pSpeed: 500}, func(int32) int32 { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	fire()
	// Even a miss turns the defender. The previous arrow retains its damage.
	if msg := s.counterWithRoll(n, now, func(int32) int32 { return 999 }); len(msg) < 14 || msg[13] != 128 {
		t.Fatal("expected missed counter")
	}
	now = now.Add(time.Second)
	fire()
	if len(s.pending) != 2 || s.pending[0].damage != 48 || s.pending[1].damage != 40 {
		t.Fatal(s.pending)
	}
	if got := le.Uint32(n.info(mods)[25:]); got != 32767 {
		t.Fatal("observer heading", got)
	}
	n.health(now, 100)
	n.health(now.Add(time.Second), 0)
	if _, mult := (hitBonus{}).condition(position(s.selected), n, false); mult != 1.2 {
		t.Fatal("stale facing on respawn")
	}
}

func TestCombatHeadingSectors(t *testing.T) {
	for _, tc := range []struct {
		x, y, heading int32
		mult          float64
	}{
		{1, 0, 0, 1.2}, {1, 1, 8191, 1.2}, {0, 1, 16383, 1.1}, {-1, 1, 24575, 1.1}, {-1, 0, 32767, 1}, {-1, -1, 40959, 1}, {0, -1, 49151, 1.1}, {1, -1, 57343, 1.1},
	} {
		n := &npc{point: point{x: tc.x, y: tc.y}}
		if got := combatHeading(point{}, n.point); got != tc.heading {
			t.Fatal(tc, got)
		}
		if _, mult := (hitBonus{}).condition(point{}, n, false); mult != tc.mult {
			t.Fatal(tc, mult)
		}
	}
}
