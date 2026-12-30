package interlude

import (
	"testing"
	"time"
)

func TestInstantRecoveryGuards(t *testing.T) {
	now := time.Now()
	for _, id := range []int32{367, 442, 443, 1427} {
		s, _ := shieldPair(t, skillDefinition{}, 32)
		s.health, s.mp = 10, 80
		s.boosts = map[int32]herbEffect{id: {id: id, until: now.Add(time.Minute)}, 4088: {id: 4088, group: "BLEEDING", priority: 3, until: now.Add(time.Minute)}}
		w := &attackSkill{id: 1020, rank: 1, cost: 10, heal: 440, cure: 3}
		if err := s.finishRestoration(impact{at: now, spell: w}); err != nil || s.health != 10 || s.mp != 70 || s.boosts[4088].id != 0 {
			t.Fatal("Vitalize", id, err, s.health, s.mp)
		}
		if err := s.receiveRecharge(&attackSkill{id: 1013, magicLevel: 28, heal: 49}, now); err != nil || s.mp != 70 {
			t.Fatal("Recharge", id, err, s.mp)
		}
		if s.recoverHP(100, 5) != 15 {
			t.Fatal("ordinary recovery blocked")
		}
		if err := s.finishRestoration(impact{at: now.Add(time.Minute), spell: w}); err != nil || s.health != 100 {
			t.Fatal("expired", id, err)
		}
	}
}

func TestPartyHealInvulnerability(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	a.health, b.health = 10, 10
	party := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(party)
	b.actor.party.Store(party)
	h := impact{at: now, launch: true, spell: &attackSkill{id: 1219, rank: 1, area: 1000, heal: 249, hot: 7, cost: 12}}
	a.capturePartyHeal(&h, now)
	if err := a.finishRestoration(h); err != nil || len(a.pending) != 1 {
		t.Fatal(err)
	}
	b.boosts = map[int32]herbEffect{442: {id: 442, until: now.Add(time.Minute)}}
	hit := a.pending[0]
	if err := a.finishRestoration(hit); err != nil || a.health != 100 || a.mp != 68 {
		t.Fatal("caster", err, a.health, a.mp)
	}
	if err := b.updateLife(hit.at); err != nil || b.health != 10 || b.boosts[1219].id != 1219 {
		t.Fatal("instant or continuous", err, b.health, b.boosts)
	}
	b.tickDots(b.boosts[1219].next)
	if b.health <= 10 {
		t.Fatal("HealOverTime suppressed")
	}
}

func TestSummonRecoveryProtection(t *testing.T) {
	s := boonOwner(t, skillDefinition{})
	now := time.Now()
	s.summonSpawnUntil = now.Add(600 * time.Second)
	s.companion.hp, s.companion.mp = 10, 10
	s.pet.template.stats["org_mp"] = 100
	w := &attackSkill{id: 1217, rank: 1, hot: 9, heal: 20}
	s.healSummon(summonHealing{id: s.pet.id, amount: 20, effect: w.greaterEffect(now)}, now)
	s.recoverServitor(&attackSkill{id: 1013, magicLevel: 77, heal: 49}, now, 0, 1)
	if s.companion.hp != 10 || s.companion.mp != 10 || s.blocksServitorRecovery(s.summonSpawnUntil) {
		t.Fatal("spawn protection")
	}
	s.expireServitor(now.Add(2 * time.Second))
	if s.companion.hp != 27 {
		t.Fatal("periodic recovery", s.companion.hp)
	}
	s.boosts = map[int32]herbEffect{443: {id: 443, until: now.Add(time.Minute)}}
	clickPlayer(t, s, s.actor.id)
	if s.blocksServitorRecovery(now) {
		t.Fatal("owner action")
	}
	s.healSummon(summonHealing{id: s.pet.id, amount: 20}, now.Add(3*time.Second))
	if s.companion.hp != 47 {
		t.Fatal("owner barrier leaked to summon")
	}
}

func TestSummonProtectionSkillRequest(t *testing.T) {
	s := boonOwner(t, skillDefinition{ID: 1322, DisplayLevel: 1})
	now := time.Now()
	s.summonSpawnUntil = now.Add(time.Minute)
	for _, b := range []packet{packet{0x2f}.ints(1322, 0), packet{0x2f}.ints(99999, 0).bytes(0)} {
		_ = s.action(b, now)
		if !s.blocksServitorRecovery(now) {
			t.Fatal("invalid request removed protection", b)
		}
	}
	castShield(t, s, now)
	if s.blocksServitorRecovery(now) {
		t.Fatal("known skill retained protection")
	}
}

func TestSummonOwnBarrier(t *testing.T) {
	s := boonOwner(t, skillDefinition{})
	now := time.Now()
	s.companion.hp, s.companion.mp = 10, 10
	s.pet.template.stats["org_mp"] = 100
	s.companion.boons = map[int32]herbEffect{442: {id: 442, until: now.Add(time.Second)}}
	w := &attackSkill{id: 1013, magicLevel: 77, heal: 49}
	v := summonHealing{id: s.pet.id, amount: 20}
	s.healSummon(v, now)
	s.recoverServitor(w, now, 0, 1)
	if s.companion.hp != 10 || s.companion.mp != 10 {
		t.Fatal("own barrier ignored")
	}
	now = now.Add(time.Second)
	s.healSummon(v, now)
	s.recoverServitor(w, now, 0, 1)
	if s.companion.hp != 30 || s.companion.mp != 59 {
		t.Fatal("expired barrier", s.companion.hp, s.companion.mp)
	}
}

func TestSummonProtectionActionTarget(t *testing.T) {
	for _, op := range []byte{4, 10} {
		s, peer := shieldPair(t, skillDefinition{}, 32)
		now := time.Now()
		s.summonSpawnUntil = now.Add(time.Minute)
		request := func(id int32, protected bool) {
			t.Helper()
			if err := s.action(packet{op}.ints(id, 0, 0, 0).bytes(0), now); err != nil {
				t.Fatal(err)
			}
			if s.blocksServitorRecovery(now) != protected {
				t.Fatal("protection", op, id, protected)
			}
		}
		s.target = 999
		request(999, true)
		s.visible = map[int32]*npc{29: {id: 29, data: &npcData{Type: "EffectPoint"}}}
		request(29, true)
		old := peer.actor.view.Swap(nil)
		request(peer.actor.id, true)
		fresh := *old
		fresh.generation++
		peer.actor.view.Store(&fresh)
		request(peer.actor.id, true)
		peer.actor.view.Store(old)
		request(peer.actor.id, false)
		s.summonSpawnUntil = now.Add(time.Minute)
		s.visible[30] = &npc{id: 30, data: &npcData{Type: "Npc"}}
		request(30, false)
		s.summonSpawnUntil = now.Add(time.Minute)
		request(s.selected.ObjectID, false)
	}
}
