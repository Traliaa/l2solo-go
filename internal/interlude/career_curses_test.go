package interlude

import (
	"testing"
	"time"
)

func TestCareerCurseSlots(t *testing.T) {
	now := time.Now()
	n := &npc{data: &npcData{Level: 78}}
	doom := &npcCurse{group: "ULTIMATE_DEBUFF", priority: 1, value: .7, life: time.Minute}
	abyss := &npcCurse{group: doom.group, priority: 1, value: 1, abyss: true, life: 30 * time.Second}
	n.setCurse(now, doom, point{}, nil)
	n.setCurse(now, abyss, point{}, nil)
	if n.accuracyPenalty() != 0 || n.combatEvasion(now) != 72 || n.curseFactor("critRate") != 1 || n.spellDefence(now) != 1 || n.activeFactor("PD_UP", now) != .7 {
		t.Fatal("Abyss must replace Doom")
	}
	n.setCurse(now, &npcCurse{group: "PD_UP", priority: 10, value: .9, life: time.Second}, point{}, nil)
	n.setCurse(now, &npcCurse{group: "PD_UP", priority: 3, value: 1.2, life: time.Minute}, point{}, nil)
	if n.activeFactor("PD_UP", now) != .63 {
		t.Fatal("stacking")
	}
	n.setCurse(now, doom, point{}, nil)
	if n.combatEvasion(now) != 78 || n.activeFactor("PD_UP", now) != .9 || n.curseFactor("MA_DOWN") != 1 || n.spellDefence(now) != .7 {
		t.Fatal("Doom must replace Abyss")
	}
	n.tickCurses(now.Add(time.Minute))
	if n.activeFactor("PD_UP", now) != 1 || len(n.curses) != 0 {
		t.Fatal("expiry")
	}
}
func TestCareerSpellTurning(t *testing.T) {
	now := time.Now()
	w := &attackSkill{id: 1412, magicLevel: 79, activation: 50}
	for _, tc := range []struct {
		id       int32
		ms, draw int
		stop     bool
	}{{4035, 201, 49, true}, {4035, 201, 50, false}, {4035, 200, 0, false}, {4180, 201, 0, false}} {
		n := &npc{data: &npcData{Level: 79}}
		n.magic = &monsterMagic{target: &participant{}, spell: &attackSkill{id: tc.id}}
		n.ready = now.Add(time.Duration(tc.ms) * time.Millisecond)
		n.data.Stats.Int = 30
		n.spellTurning(w, now, 1, func(int) int { return tc.draw })
		if (n.magic.target == nil) != tc.stop {
			t.Fatal(tc)
		}
	}
}
