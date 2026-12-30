package interlude

import (
	"testing"
	"time"
)

func TestCollarRecovery(t *testing.T) {
	for _, id := range []int32{1013, 1020, 1217, 1401} {
		w := &attackSkill{id: id, rank: 1, heal: 49, magicLevel: 15, reach: 600, escape: 1100, initial: 10, cost: 39, hit: 5000, reuse: 10000}
		if id == 1217 {
			w.hot = 9
		}
		s, _ := shieldPair(t, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: w}, 32)
		s.game.wolf = &wolfPack{}
		wolf := &s.game.wolf.petTemplate
		wolf.controlID = collarID
		wolf.npc = &npcData{Level: 15}
		wolf.stats = map[string]int32{"org_hp": 100, "org_mp": 80}
		s.petControl = 73
		s.bags = map[int32]bag{s.actor.id: {{}}}
		item := &s.bag()[0]
		item.ItemID, item.ObjectID, item.Quantity, item.EquippedSlot = collarID, 73, 1, -1
		s.pet = petView{id: 37, template: wolf, pos: position(s.selected)}
		s.companion.hp, s.companion.mp = 10, 10
		now := time.Now()
		s.regen = now.Add(time.Minute)
		clickPlayer(t, s, s.pet.id)
		if s.target != 37 || s.validPetCast(37, &attackSkill{id: 1086}, now) {
			t.Fatal("selection or unsupported buff")
		}
		castShield(t, s, now)
		if len(s.pending) != 1 || s.pending[0].servitorID != 37 || s.mp != 70 {
			t.Fatal("start", id, s.mp)
		}
		tickShield(t, s, s.ready.Add(-shieldFlight))
		tickShield(t, s, s.ready)
		c := &s.companion
		if s.mp != 31 || id == 1013 && (c.hp != 10 || c.mp != 59) || id != 1013 && (c.hp <= 10 || c.mp != 10) {
			t.Fatal(id, s.mp, c.hp, c.mp)
		}
		if id == 1217 {
			at := c.recovery.next
			c.hp = 10
			for range 2 {
				if err := s.tickCollarHeal(at); err != nil || c.hp != 27 {
					t.Fatal("periodic recovery", err, c.hp)
				}
			}
			if ok, err := s.deliverPartyPets(impact{spell: lifeChantFixture(), at: at, servitorID: s.pet.id}, 0); err != nil || !ok || c.recovery.id != 1217 || c.chantRecovery.id != 1229 {
				t.Fatal("separate collar effects", err)
			}
			for range 2 {
				if err := s.tickCollarHeal(at.Add(666 * time.Millisecond)); err != nil || c.hp != 34 {
					t.Fatal("collar chant", err, c.hp)
				}
			}
		}
		v := summonHealing{id: 37, amount: 200, mana: 200, magicLevel: 15}
		s.pet.id++
		if ok, err := s.receivePetHeal(v, s.ready); ok || err != nil {
			t.Fatal("replacement", err)
		}
		s.pet.id--
		item.ObjectID++
		if ok, err := s.receivePetHeal(v, s.ready); ok || err != nil {
			t.Fatal("wrong collar", err)
		}
		item.ObjectID--
		if ok, err := s.receivePetHeal(v, s.ready); !ok || err != nil || c.hp != 100 || c.mp != 80 {
			t.Fatal("limits", err, c.hp, c.mp)
		}
		c.hp = 0
		if ok, err := s.receivePetHeal(v, s.ready); ok || err != nil || c.hp != 0 {
			t.Fatal("dead", err)
		}
	}
}

func TestCollarPetrificationBoundToActivePet(t *testing.T) {
	s, _ := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	s.pet.id = 37
	s.career = &career{}
	p := &s.career.pet
	p.actor = &participant{id: 37, master: s.actor}
	p.effects = map[int32]time.Time{4515: now.Add(time.Minute)}
	if !s.blocksServitorRecovery(now) || s.blocksServitorRecovery(now.Add(time.Minute)) {
		t.Fatal("petrification interval")
	}
	s.pet.id++
	if s.blocksServitorRecovery(now) {
		t.Fatal("stale petrification")
	}
}
