package interlude

import (
	"testing"
	"time"
)

func checkSecondPassive(t *testing.T, d skillDefinition) {
	t.Helper()
	apply := func(weapon string) template {
		var h held
		h.EquippedSlot = 7
		h.def.weaponType = weapon
		h.def.pole = weapon == "POLE"
		stats, _, _ := (bag{h}).attributes(template{mods: &statMods{}, skills: []skillDefinition{d}})
		return stats
	}
	switch d.ID {
	case 216:
		p, other := apply("POLE"), apply("SWORD")
		bonus, attack := int32(10), 129.3
		if d.DisplayLevel == 8 {
			bonus, attack = 5, 20.5
		} else if d.DisplayLevel != 45 {
			t.Fatal("unexpected mastery rank", d.DisplayLevel)
		}
		if p.pass.poleBonus != bonus || p.attack != attack || other.pass.poleBonus != 0 || other.attack != 0 {
			t.Fatal("polearm ranks", d.DisplayLevel, p.attack, p.pass.poleBonus, other.attack)
		}
	case 164:
		p := apply("SWORD")
		spell := skillDefinition{ID: 1069, MagicKind: "1", Delay: 10000, Attack: &attackSkill{reuse: 10000}}
		v := p.castDefinition(spell)
		if d.DisplayLevel != 3 || v.Delay != 7000 || v.Attack.reuse != 7000 || spell.Attack.reuse != 10000 {
			t.Fatal("magic reuse", d.DisplayLevel, v.Delay, v.Attack.reuse)
		}
		spell.StaticReuse = "true"
		if p.castDefinition(spell).Attack.reuse != 10000 {
			t.Fatal("static reuse")
		}
		spell.StaticReuse = ""
		spell.MagicKind = ""
		if p.castDefinition(spell).Attack.reuse != 10000 {
			t.Fatal("physical reuse")
		}
	default:
		t.Fatal("unknown passive", d.ID)
	}
}

func TestPoleMasteryLimits(t *testing.T) {
	for _, tc := range []struct {
		extra, bonus int32
		total        int
	}{
		{0, 0, 1}, {4, 0, 6}, {0, 5, 7}, {4, 5, 11}, {4, 10, 16},
	} {
		a := spellFixture(t, skillDefinition{}, 21)
		n := a.visible[29]
		weapon := itemDef{pole: true, mask: 16384, poleAngle: 120, poleExtra: tc.extra}
		equipTestWeapon(a, weapon)
		for _, v := range a.visible {
			v.x, v.y = a.selected.PosX+30, a.selected.PosY
			v.heading = 0x8000
			v.data.Level = 11
			v.data.Stats.Defence.Physical = 76
		}
		stats := template{attack: 100, pSpeed: 500, reach: 80, pass: passiveState{poleBonus: tc.bonus}}
		now := time.Now()
		if err := a.strike(now, n, stats, func(int32) int32 { return 0 }); err != nil {
			t.Fatal(err)
		}
		if len(a.pending) != tc.total || a.pending[0].target != n || a.pending[0].damage != 100 {
			t.Fatal(tc, len(a.pending), a.pending[0].damage)
		}
		seen := map[int32]bool{n.id: true}
		percent := 85.0
		for _, h := range a.pending[1:] {
			if !h.poleSecondary || seen[h.target.id] || !h.at.Equal(now.Add(500*time.Millisecond)) || h.damage != int32(100*percent/100) {
				t.Fatal("secondary", h)
			}
			seen[h.target.id] = true
			percent /= 1.15
		}
	}
}

func TestPoleSecondaryVisibility(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 6)
	now := time.Now()
	n := a.visible[29]
	a.selected.Heading = combatHeading(position(a.selected), n.location())
	a.visible[31].x += 100
	a.visible[32].hp = 0
	a.visible[33].y -= 66
	a.visible[34].dwarfOwner = a.actor.id + 1
	stats := template{reach: 80}
	weapon := itemDef{pole: true, poleExtra: 4, poleAngle: 120}
	targets := a.poleTargets(n, stats, weapon, now)
	if len(targets) != 1 || targets[0] != a.visible[30] {
		t.Fatal("secondary targets", targets)
	}
	victim := targets[0]
	a.pending = []impact{{target: n, damage: 18, melee: true, at: now}, {target: victim, damage: 15, melee: true, at: now, poleSecondary: true}}
	a.actor = nil
	if err := a.tickWithNPCs(now, func(*play, time.Time) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if n.hp != 9982 || victim.hp != 9985 {
		t.Fatal(n.hp, victim.hp)
	}
	delete(a.visible, victim.id)
	a.pending = []impact{{target: victim, damage: 15, melee: true, at: now, poleSecondary: true}}
	if err := a.tickWithNPCs(now, func(*play, time.Time) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if victim.hp != 9985 {
		t.Fatal("stale target", victim.hp)
	}
}

func TestSecondPassiveStats(t *testing.T) {
	checkSecondPassive(t, skillDefinition{ID: 164, DisplayLevel: 3, passive: []passiveOp{{stat: "mReuse", value: .7, multiply: true}}})
	checkSecondPassive(t, skillDefinition{ID: 216, DisplayLevel: 45, passive: []passiveOp{{stat: "atkCountMax", when: "POLE", value: 10}, {stat: "pAtk", when: "POLE", value: 129.3}}})
}
