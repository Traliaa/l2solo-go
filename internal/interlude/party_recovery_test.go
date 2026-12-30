package interlude

import (
	"testing"
	"time"
)

func TestPartyHealCapturedTargets(t *testing.T) {
	for _, id := range []int32{1219, 1402} {
		for _, scenario := range []string{"together", "left after delivery", "joined late", "left", "replaced", "far", "summon replaced after delivery"} {
			t.Run(scenario, func(t *testing.T) {
				w := &attackSkill{id: id, rank: 1, heal: 249, hot: 7, area: 1000, hit: 7000, cost: 92, initial: 23, reuse: 25000}
				if id == 1402 {
					w.area = 750
					w.hot = 0
				}
				a, b := shieldPair(t, skillDefinition{}, 32)
				now := time.Now()
				a.mp = 500
				b.pet = blessingPet()
				b.pet.pos = position(b.selected)
				b.companion.hp = 30
				b.companion.expires = now.Add(time.Hour)
				b.publishPeer()
				join := func() {
					p := &partyRoster{members: []*participant{a.actor, b.actor}}
					a.actor.party.Store(p)
					b.actor.party.Store(p)
				}
				if scenario != "joined late" {
					join()
				}
				h := impact{at: now, spell: w, launch: true}
				a.capturePartyHeal(&h, now)
				join()
				if scenario == "far" {
					b.selected.PosX += w.area
					b.pet.pos = position(b.selected)
					b.publishPeer()
				}
				if err := a.finishRestoration(h); err != nil || len(a.pending) != 1 {
					t.Fatal(err)
				}
				if scenario == "left" {
					b.actor.party.Store(nil)
				}
				if scenario == "replaced" {
					b.pet.id++
					b.publishPeer()
				}
				if scenario == "together" {
					join()
				}
				if err := a.finishRestoration(a.pending[0]); err != nil || a.mp != 408 {
					t.Fatal(err, a.mp)
				}
				if b.companion.hp != 30 {
					t.Fatal("foreign session mutated")
				}
				if scenario == "left after delivery" {
					b.actor.party.Store(nil)
				}
				if scenario == "summon replaced after delivery" {
					b.pet.id++
				}
				b.health = 10
				if err := b.updateLife(now.Add(shieldFlight)); err != nil {
					t.Fatal(err)
				}
				player := scenario != "left" && scenario != "joined late" && scenario != "far"
				pet := scenario == "together" || scenario == "left after delivery"
				if (b.health > 10) != player || (b.companion.hp > 30) != pet || (b.companion.boons[1219].id != 0) != (pet && id == 1219) {
					t.Fatal(id, scenario, b.health, b.companion.hp)
				}
				if scenario == "left after delivery" {
					b.companion.hp = 10
					if err := b.updateLife(now.Add(shieldFlight)); err != nil || b.companion.hp != 10 {
						t.Fatal("replayed delivery", err, b.companion.hp)
					}
				}
			})
		}
	}
}

func TestDirectServitorRecovery(t *testing.T) {
	for _, id := range []int32{1013, 1020, 1217, 1401} {
		for _, replace := range []bool{false, true} {
			w := &attackSkill{id: id, rank: 1, heal: 49, magicLevel: 77, reach: 600, escape: 1100, initial: 10, cost: 39, hit: 5000, reuse: 10000}
			if id == 1217 {
				w.hot = 9
			}
			if id == 1020 {
				w.cure = 3
			}
			s := boonOwner(t, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: w})
			now := time.Now()
			s.companion.hp = 1
			s.companion.mp = 1
			s.pet.template.stats["org_mp"] = 100
			s.pet.template.stats["org_hp"] = 1000
			s.regen = now.Add(time.Minute)
			castShield(t, s, now)
			if len(s.pending) != 1 || s.mp != 70 || s.pending[0].servitorID != s.pet.id {
				t.Fatal("cast", id, s.mp)
			}
			tickShield(t, s, s.ready.Add(-shieldFlight))
			if replace {
				s.pet.id++
				s.target = s.pet.id
			}
			tickShield(t, s, s.ready)
			if replace {
				if s.mp != 70 || s.companion.hp != 1 || s.companion.mp != 1 {
					t.Fatal("replacement", id)
				}
				continue
			}
			if s.mp != 31 || (id == 1013 && (s.companion.mp != 50 || s.companion.hp != 1)) || (id != 1013 && s.companion.hp < 50) {
				t.Fatal("recovery", id, s.mp, s.companion.hp, s.companion.mp)
			}
			if id == 1217 {
				before := s.companion.hp
				h := s.companion.boons[1217]
				if h.id != 1217 || !s.expireServitor(h.next) || s.companion.hp != before+17 {
					t.Fatal("periodic recovery", h)
				}
				s.expireServitor(h.next)
				if s.companion.hp != before+17 {
					t.Fatal("duplicate tick")
				}
			}
		}
	}
}

func TestServitorGreaterResume(t *testing.T) {
	w := &attackSkill{id: 1217, rank: 1, hot: 9, heal: 312}
	d := skillDefinition{ID: w.id, DisplayLevel: w.rank, Attack: w}
	s := boonOwner(t, d)
	now := time.Now()
	s.game.classes[16] = template{training: []skillLearn{{Def: d}}}
	s.pet.template.summon.ID, s.pet.template.summon.Rank = 25, 1
	s.companion.boons = map[int32]herbEffect{1217: w.greaterEffect(now)}
	row := s.snapshotServitor(now.Add(6*time.Second), false)
	if row.Servitor == nil || len(row.Servitor.Effects) != 1 {
		t.Fatal("missing snapshot")
	}
	s.rememberServitor(row)
	s.companion.boons = nil
	later := now.Add(time.Minute)
	s.restoreServitorEffects(later)
	h := s.companion.boons[1217]
	if h.amount != 9 || !h.until.Equal(later.Add(9*time.Second)) || !h.next.Equal(later.Add(1998*time.Millisecond)) {
		t.Fatal(h)
	}
	s.companion.hp = 0
	if s.expireServitor(h.next) || s.companion.hp != 0 {
		t.Fatal("revived dead summon")
	}
}
