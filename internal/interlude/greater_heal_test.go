package interlude

import (
	"testing"
	"time"
)

func checkGreaterLessons(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	total := 0
	for _, c := range []int32{16, 17, 30, 43} {
		cls := p.classes[c]
		for _, id := range []int32{1217, 1219} {
			limit := int32(0)
			if c == 16 {
				limit = 33
			} else if c == 43 || c == 30 && id == 1217 {
				limit = 29
			}
			seen := map[int32]bool{}
			for _, v := range s.lessons(cls, nil) {
				if v.ID != id {
					continue
				}
				if seen[v.Level] || v.Level < 1 || v.Level > limit || !combatBook(v) || v.Cost <= 0 {
					t.Fatal("lesson", c, id, v.Level)
				}
				seen[v.Level] = true
				total++
				w := v.Def.Attack
				if w == nil || w.heal <= 0 || w.hot <= 0 || w.cost <= 0 || w.initial <= 0 || w.reuse <= 0 || w.rank != v.Level {
					t.Fatal("effect", c, id, v.Level)
				}
				cls.training = []skillLearn{v}
				offered := func(level, known int32) bool {
					cls.level = level
					return len(s.lessons(cls, map[int32]int32{id: known})) == 1
				}
				if !offered(v.Required, v.Level-1) || offered(v.Required-1, v.Level-1) || offered(v.Required, v.Level) || v.Level > 1 && offered(v.Required, v.Level-2) {
					t.Fatal("prerequisites", c, id, v.Level)
				}
				if v.Level == 1 {
					cls.training[0].Books = nil
					if offered(v.Required, 0) {
						t.Fatal("missing book", id)
					}
				}
				if c == 16 && v.Level == 33 {
					if id == 1217 && (w.heal != 721 || w.hot != 21 || w.cost != 96 || w.initial != 24) || id == 1219 && (w.heal != 577 || w.hot != 16 || w.cost != 191 || w.initial != 48) {
						t.Fatal("endpoint", id)
					}
				}
			}
			if int32(len(seen)) != limit {
				t.Fatal("ranks", c, id, len(seen))
			}
			cls = p.classes[c]
		}
	}
	if total != 153 {
		t.Fatal(total)
	}
}

func TestGreaterHealing(t *testing.T) {
	for _, id := range []int32{1217, 1219} {
		w := &attackSkill{id: id, rank: 1, hit: 5000, reuse: 10000, initial: 12, cost: 46, reach: 600, escape: 1100, heal: 312, hot: 9}
		if id == 1219 {
			w.hit, w.reuse, w.area, w.initial, w.cost, w.heal, w.hot = 7000, 25000, 1000, 23, 92, 249, 7
		}
		a, b := shieldPair(t, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: w}, 32)
		now := time.Now()
		cls := a.game.classes[0]
		cls.hp, cls.mp, cls.mAtk = 2000, 500, 100
		a.game.classes[0] = cls
		a.health, b.health = 100, 100
		a.mp = w.initial + w.cost - 1
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != w.initial+w.cost-1 {
			t.Fatal("insufficient MP", id)
		}
		a.mp = 500
		a.regen = now.Add(time.Minute)
		party := &partyRoster{members: []*participant{a.actor, b.actor}}
		a.actor.party.Store(party)
		b.actor.party.Store(party)
		castShield(t, a, now)
		if len(a.pending) != 1 || a.mp != 500-w.initial {
			t.Fatal("launch", id)
		}
		tickShield(t, a, a.ready)
		if a.mp != 500-w.initial-w.cost || len(a.pending) != 0 {
			t.Fatal("cost", id, a.mp)
		}
		if (a.boosts[id].id == id) != (id == 1219) {
			t.Fatal("self target", id)
		}
		if err := b.updateLife(a.ready); err != nil {
			t.Fatal(err)
		}
		h := b.boosts[id]
		if b.health < 100+w.heal || h.period != 1998*time.Millisecond || h.amount != w.hot {
			t.Fatal("recipient", id, h, b.health)
		}
		before := b.health
		b.tickDots(h.next.Add(-time.Nanosecond))
		if b.health != before {
			t.Fatal("early tick")
		}
		b.tickDots(h.next)
		if b.health != before+w.hot*float64(float32(1.998)) {
			t.Fatal("tick", b.health)
		}
		other := *w
		other.id = 1219
		if id == 1219 {
			other.id = 1217
		}
		if !b.applyModifier(h.next, other.greaterEffect(h.next)) || b.boosts[id].id != 0 {
			t.Fatal("stacking")
		}
		b.health = 1999
		b.tickDots(h.next.Add(15 * time.Second))
		if b.health != 2000 {
			t.Fatal("overheal", b.health)
		}
		b.expireBoosts(h.next.Add(15 * time.Second))
		if _, ok := b.boosts[other.id]; ok {
			t.Fatal("expiry")
		}
		castShield(t, a, a.ready)
		if len(a.pending) != 0 {
			t.Fatal("repeated cast")
		}
	}
}

func TestGreaterGroupLeave(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	w := &attackSkill{id: 1219, rank: 1, area: 1000, heal: 249, hot: 7, cost: 92}
	a.mp = 500
	party := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(party)
	b.actor.party.Store(party)
	h := impact{at: now, spell: w, launch: true}
	a.capturePartyHeal(&h, now)
	if err := a.finishRestoration(h); err != nil || len(a.pending) != 1 || len(a.pending[0].allies) != 1 {
		t.Fatal("targets", err)
	}
	b.actor.party.Store(nil)
	if err := a.finishRestoration(a.pending[0]); err != nil {
		t.Fatal(err)
	}
	if hp, _, _ := b.actor.shields.takeHealing(); hp != 0 {
		t.Fatal("left group", hp)
	}
	if _, q := b.actor.shields.take(); len(q) != 0 {
		t.Fatal("late effect")
	}
}

func TestGreaterHealResume(t *testing.T) {
	now := time.Unix(100, 0)
	w := &attackSkill{id: 1217, rank: 33, hot: 21, heal: 721}
	g := &Game{}
	g.classes = roster{16: {training: []skillLearn{{Def: skillDefinition{ID: w.id, DisplayLevel: w.rank, Attack: w}}}}}
	s := &play{game: g}
	s.health = 100
	s.applyModifier(now, w.greaterEffect(now))
	rows, _ := s.snapshotSkills(now.Add(6 * time.Second))
	later := now.Add(time.Hour)
	r := &play{game: g}
	if err := r.resumeSkills(rows, later); err != nil {
		t.Fatal(err)
	}
	h := r.boosts[w.id]
	if len(r.boosts) != 1 || h.amount != 21 || !h.until.Equal(later.Add(9*time.Second)) || !h.next.Equal(later.Add(1998*time.Millisecond)) {
		t.Fatal(h)
	}
}
