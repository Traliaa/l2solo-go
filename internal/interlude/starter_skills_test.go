package interlude

import (
	"testing"
	"time"
)

func TestStarterMortalBlow(t *testing.T) {
	w := &attackSkill{blow: 30, power: 100}
	for pos, threshold := range map[float64]int{1: 30, 1.1: 45, 1.2: 60} {
		hit := func(roll int, ss bool) int32 { return (template{}).mortalBlow(w, 100, 1, pos, 100, 1, ss, roll, 0) }
		if hit(threshold, false) != 0 || hit(threshold-1, false) <= 0 || hit(0, true) <= hit(0, false) {
			t.Fatal(pos)
		}
	}
}

func TestStarterCurseTicks(t *testing.T) {
	now := time.Now()
	n := &npc{hp: 10}
	n.setCurse(now, &npcCurse{group: "SLEEP", life: time.Minute}, point{}, nil)
	n.setCurse(now, &npcCurse{group: "POISON", life: 10 * time.Second, period: time.Second, value: 5}, point{}, nil)
	n.tickCurses(now.Add(time.Second))
	if _, ok := n.curses["SLEEP"]; ok || n.hp != 5 {
		t.Fatal(n.hp, n.curses)
	}
	n.tickCurses(now.Add(time.Minute))
	if n.hp != 1 || len(n.curses) != 0 {
		t.Fatal(n.hp, n.curses)
	}
}

func TestStarterPeerHeal(t *testing.T) {
	d := shieldSkill(1011)
	d.Modifier = nil
	d.Attack.modifier = nil
	d.Attack.heal = 5
	a, b := shieldPair(t, d, 32)
	b.health = 1
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("heal rejected")
	}
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if b.health <= 1 || a.mp != 70 || b.mp != 80 {
		t.Fatal(b.health, a.mp, b.mp)
	}
}
