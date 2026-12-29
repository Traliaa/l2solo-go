package interlude

import (
	"testing"
	"time"
)

// Run the learned definition through two game sessions, without rewriting the pack.
func checkCareerSpell(t *testing.T, s *play, spell int32) {
	t.Helper()
	var d skillDefinition
	for _, v := range s.learned {
		if v.ID == spell {
			d = v
		}
	}
	w := d.Attack
	if w == nil || w.rank != 1 {
		t.Fatal("missing spell", spell)
	}
	now := time.Now()
	a, b := shieldPair(t, d, 32)
	if spell == 1275 {
		if w.power != 26 || w.reach != 400 || w.escape != 900 || w.initial != 4 || w.cost != 14 {
			t.Fatal("aura bolt", w)
		}
		n := &npc{id: 29, hp: 10000, maxHP: 10000, point: position(a.selected), data: &npcData{Type: "Monster", Level: 1}}
		n.y += 32
		n.data.Stats.Defence.Magic = 50
		cls := a.game.classes[0]
		cls.mAtk = 30
		a.game.classes[0] = cls
		a.visible = map[int32]*npc{n.id: n}
		a.hp = map[int32]int32{n.id: n.maxHP}
		a.target = n.id
		cast := func() error { return a.action(packet{0x2f}.ints(spell, 0).bytes(0), now) }
		a.mp = 17
		if err := cast(); err != nil || len(a.pending) != 0 || a.mp != 17 {
			t.Fatal("insufficient MP", err)
		}
		a.mp = 80
		if err := cast(); err != nil || len(a.pending) != 1 || a.pending[0].damage <= 0 || a.mp != 76 || !a.skillReuse[spell].After(now) {
			t.Fatal("bolt launch", err, a.mp)
		}
		damage := a.pending[0].damage
		tickShield(t, a, a.ready)
		if n.hp != n.maxHP-damage || a.mp != 62 || len(a.pending) != 0 {
			t.Fatal("bolt impact", n.hp, damage, a.mp)
		}
		now = a.ready
		if err := cast(); err != nil || len(a.pending) != 0 || a.mp != 62 {
			t.Fatal("bolt reuse", err)
		}
		return
	}
	b.health = 1
	a.mp = 120
	castShield(t, a, now)
	if len(a.pending) != 1 || a.pending[0].recipient.actor != b.actor {
		t.Fatal("rejected heal", spell)
	}
	if spell == 262 {
		if w.heal != 236 || a.mp != 120 || w.cost != 92 || w.restoration(100, 4) != 256 {
			t.Fatal("holy blessing", w, a.mp)
		}
	} else {
		if w.heal != 371 || a.mp != 102 || w.cost != 69 {
			t.Fatal("greater battle heal", w, a.mp)
		}
		reduced := template{pass: passiveState{magicCost: .7}}.castDefinition(d)
		if reduced.Attack.cost != 48 || reduced.Attack.restoration(100, 2) != w.restoration(100, 2) {
			t.Fatal("shot bonus changed with cost")
		}
	}
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if b.health != b.base().hp || a.mp != 120-w.initial-w.cost || b.mp != 80 {
		t.Fatal("heal", spell, b.health, a.mp, b.mp)
	}
}
