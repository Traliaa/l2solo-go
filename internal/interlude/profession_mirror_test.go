package interlude

import (
	"testing"
	"time"
)

func checkMirror(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	a := spellFixture(t, d, 1)
	if d.Attack.cost != 36 || d.Attack.reuse != 600000 || d.Attack.hit != 2000 {
		t.Fatal("mirror timing", d.ID)
	}
	equipTestWeapon(a, itemDef{weaponType: "SWORD", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	gear := a.bags[a.selected.ObjectID]
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 500 || !a.skillReuse[d.ID].IsZero() {
		t.Fatal("mirror without shield")
	}
	shield := held{def: itemDef{kind: 1, slot: 8, stats: map[string]int32{"rShld": 20, "sDef": 47}}}
	shield.EquippedSlot = 8
	a.bags[a.selected.ObjectID] = append(gear, shield)
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("mirror cast", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	h := a.boosts[d.ID]
	if a.mp != 464 || !h.until.Equal(a.ready.Add(300*time.Second)) || !a.skillReuse[d.ID].After(now) {
		t.Fatal("mirror resources or duration", d.ID, a.mp, h.until, a.ready)
	}
	check := func(phys, magic int32) {
		t.Helper()
		v, _, _ := a.attributes()
		if v.traits.mirrorPhys != phys || v.traits.mirrorMagic != magic || v.traits.reflect != 0 {
			t.Fatal("mirror stats", d.ID, v.traits)
		}
	}
	phys, magic := int32(30), int32(10)
	if d.ID == 351 {
		phys, magic = magic, phys
	}
	check(phys, magic)
	a.bags[a.selected.ObjectID] = gear
	check(0, 0)
	a.bags[a.selected.ObjectID] = append(gear, shield)
	check(phys, magic)
	a.expireBoosts(h.until)
	check(0, 0)
}

func TestMirrorThresholds(t *testing.T) {
	for _, tc := range []struct{ id, phys, magic, want int32 }{{4180, 30, 10, 30}, {4035, 30, 10, 10}, {4180, 10, 30, 10}, {4036, 10, 30, 30}} {
		for _, riposte := range []int32{0, 30} {
			v := template{traits: professionTraits{mirrorPhys: tc.phys, mirrorMagic: tc.magic, reflect: riposte}}
			for _, eligible := range []bool{false, true} {
				for _, r := range []int32{tc.want + riposte - 1, tc.want + riposte} {
					n := &npc{data: &npcData{}}
					w := &attackSkill{id: tc.id, reflectable: eligible, activation: 100, curse: &npcCurse{group: "STUN", life: time.Second}}
					reflected := eligible && r < tc.want+riposte
					if n.acceptDebuff(w, v, nil, time.Unix(1, 0), func(int32) int32 { return r }) == reflected || (len(n.curses) > 0) != reflected {
						t.Fatal(tc, r, riposte, eligible)
					}
				}
			}
		}
	}
}

func TestMirrorDuelRecipient(t *testing.T) {
	w := attackSkill{id: 281, magicLevel: 40, activation: 50, levelBonus: 1, trait: "SHOCK", curse: &npcCurse{group: "STUN"}}
	target := &peerView{level: 40, con: 40, traits: professionTraits{mirrorPhys: 30, mirrorMagic: 10}}
	caster := template{level: 40, con: 40, traits: professionTraits{shock: 1.8, mirrorPhys: 30}}
	for _, tc := range []struct {
		chance, activation int
		landed, reflected  bool
	}{{29, 8, true, true}, {29, 9, false, true}, {30, 24, true, false}, {30, 25, false, false}} {
		draws := []int{tc.chance, tc.activation}
		landed, reflected := w.strikeDebuff(target, caster, func(int) int { v := draws[0]; draws = draws[1:]; return v })
		if landed != tc.landed || reflected != tc.reflected || len(draws) != 0 {
			t.Fatal(tc, landed, reflected)
		}
	}
}
