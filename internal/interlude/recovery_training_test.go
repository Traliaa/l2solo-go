package interlude

import (
	"testing"
	"time"
)

func checkRecoveryLessons(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	total := 0
	for c, caps := range map[int32][4]int32{16: {0, 27, 11, 5}, 17: {}, 29: {4}, 30: {32, 27, 11}, 42: {4}, 43: {32}, 97: {0, 27, 11, 5}, 105: {32, 27, 11}, 112: {32}} {
		for i, id := range []int32{1013, 1020, 1401, 1402} {
			seen := map[int32]bool{}
			for _, v := range s.lessons(p.classes[c], nil) {
				if v.ID != id {
					continue
				}
				if seen[v.Level] || v.Level < 1 || v.Level > caps[i] || v.Cost <= 0 || !combatBook(v) {
					t.Fatal("class/rank", c, id, v.Level)
				}
				seen[v.Level] = true
				if c < 88 && c != 29 && c != 42 && (id != 1013 || v.Level > 4) {
					total++
				}
				w := v.Def.Attack
				if w == nil || w.heal <= 0 || w.initial <= 0 || w.cost <= 0 || w.hit <= 0 || w.reuse <= 0 {
					t.Fatal("binding", id, v.Level)
				}
				if id == 1020 {
					want := int32(3)
					if v.Level >= 6 {
						want = 7
					}
					if v.Level >= 19 {
						want = 9
					}
					if w.cure != want {
						t.Fatal("dispel", v.Level, w.cure)
					}
				}
				one := template{class: c, level: v.Required, training: []skillLearn{v}}
				eligible := func(k int32) bool { return len(s.lessons(one, map[int32]int32{id: k})) == 1 }
				if !eligible(v.Level-1) || eligible(v.Level) || v.Level > 1 && eligible(v.Level-2) {
					t.Fatal("rank order", c, id, v.Level)
				}
				one.level--
				if eligible(v.Level - 1) {
					t.Fatal("level", c, id, v.Level)
				}
			}
			if int32(len(seen)) != caps[i] {
				t.Fatal("missing", c, id, len(seen), caps[i])
			}
		}
	}
	if total != 137 {
		t.Fatal(total)
	}
}

func TestRechargeDelivery(t *testing.T) {
	w := &attackSkill{id: 1013, rank: 1, magicLevel: 28, initial: 10, cost: 39, heal: 49, reach: 400, escape: 900, hit: 6000, reuse: 12000}
	d := skillDefinition{ID: w.id, DisplayLevel: 1, DisplayID: w.id, Attack: w}
	a, b := shieldPair(t, d, 32)
	now := time.Now()
	a.target = a.actor.id
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 80 {
		t.Fatal("self")
	}
	a.target = b.actor.id
	b.learned = []skillDefinition{d}
	b.publishPeer()
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 80 {
		t.Fatal("knows Recharge")
	}
	b.learned = nil
	b.publishPeer()
	b.mp = 1
	a.regen = now.Add(time.Hour)
	castShield(t, a, now)
	if len(a.pending) != 1 || a.mp != 70 {
		t.Fatal("launch")
	}
	tickShield(t, a, a.ready)
	if a.mp != 31 || b.mp != 1 {
		t.Fatal("payment or foreign write")
	}
	if err := b.updateLife(a.ready); err != nil || b.mp != 50 {
		t.Fatal("recipient", err, b.mp)
	}
	if err := b.updateLife(a.ready); err != nil || b.mp != 50 {
		t.Fatal("duplicate", err, b.mp)
	}
}

func TestVitalizeAndMajorCost(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	a.mp = 500
	b.health = 10
	b.boosts = map[int32]herbEffect{1: {id: 1, group: "POISON", priority: 3, until: now.Add(time.Minute)}, 2: {id: 2, group: "BLEEDING", priority: 4, until: now.Add(time.Minute)}}
	w := &attackSkill{id: 1020, rank: 1, heal: 440, cure: 3, cost: 69}
	h := impact{at: now, spell: w, recipient: a.peers[b.actor.id]}
	a.target = a.actor.id
	if err := a.finishRestoration(h); err != nil || a.mp != 500 {
		t.Fatal("changed target", err)
	}
	a.target = b.actor.id
	if err := a.finishRestoration(h); err != nil || a.mp != 431 {
		t.Fatal(err)
	}
	if err := b.updateLife(now); err != nil || b.health != 100 || len(b.boosts) != 1 || b.boosts[2].id != 2 {
		t.Fatal(err, b.health, b.boosts)
	}
	for _, id := range []int32{1401, 1402} {
		major := &attackSkill{id: id, rank: 1, heal: 690, cost: 48, initial: 12, consumeID: 3031, consumeCount: 1, reach: 600}
		if id == 1402 {
			major.consumeCount = 4
		}
		a.learned = []skillDefinition{{ID: id, DisplayID: id, DisplayLevel: 1, Attack: major}}
		t0, _, _ := a.attributes()
		if err := a.castModifier(now, nil, t0, major); err != nil || a.mp != 431 || len(a.pending) != 0 || !a.skillReuse[id].IsZero() {
			t.Fatal("missing ore", id, err)
		}
	}
}
