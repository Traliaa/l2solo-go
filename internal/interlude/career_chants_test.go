package interlude

import (
	"testing"
	"time"
)

func checkChant(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	w := d.Attack
	if w.id == 1429 {
		checkGate(t, s, d)
		return
	}
	a, b := shieldPair(t, d, 32)
	cls := a.game.classes[0]
	cls.mAtk = 100
	cls.cp = 100
	cls.mp = 500
	cls.hp = 500
	a.game.classes[0] = cls
	a.mp = 500
	if w.consumeID != 0 {
		castShield(t, a, now)
		if len(a.pending) > 0 || a.mp != 500 {
			t.Fatal("missing spirit ore", w.id)
		}
		s.ready = time.Time{}
		before := s.count(3031)
		if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
		if len(s.pending) != 1 || before-s.count(3031) != w.consumeCount {
			t.Fatal("chant reagent", w.id, before, s.count(3031), s.mp)
		}
		for range 2 {
			h := s.pending[0]
			s.pending = nil
			if err := s.elementImpact(h, h.at, nil); err != nil {
				t.Fatal(err)
			}
		}
		want := w.id
		if w.id == 1413 {
			want = 1363
		}
		if s.boosts[want].id != want {
			t.Fatal("self chant", w.id, s.boosts)
		}
	}
	p := a.peers[b.actor.id]
	if a.chantPeer(p, w) != nil {
		t.Fatal("outsider")
	}
	a.actor.clan.id = 3
	b.actor.clan.id = 3
	b.publishPeer()
	if (a.chantPeer(p, w) != nil) != clanChant(w.id) {
		t.Fatal("clan", w.id)
	}
	party := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(party)
	b.actor.party.Store(party)
	if a.chantPeer(p, w) == nil {
		t.Fatal("party")
	}
	before, _, _ := b.attributes()
	h := impact{launch: true, at: now, spell: w}
	if w.id == 1229 {
		a.capturePartyHeal(&h, now)
	}
	if song(w.id) {
		if w.id >= 365 {
			castShield(t, a, now)
			if len(a.pending) > 0 {
				t.Fatal("dance without duals")
			}
			equipTestWeapon(a, itemDef{weaponType: "DUAL", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		}
		castShield(t, a, now)
		if len(a.pending) != 1 {
			t.Fatal("song cast", w.id)
		}
		h = a.pending[0]
		a.pending = nil
		now = h.at
	}
	if err := a.chantImpact(h, now); err != nil {
		t.Fatal(err)
	}
	h = a.pending[0]
	a.pending = nil
	if err := a.chantImpact(h, h.at); err != nil {
		t.Fatal(err)
	}
	tickShield(t, b, h.at)
	v, _, _ := b.attributes()
	if b.boosts[w.id].id != w.id || a.boosts[w.id].id != w.id {
		t.Fatal("delivery", w.id)
	}
	switch w.id {
	case 349, 363, 364:
		magic := v.castDefinition(skillDefinition{MagicKind: "1", Attack: &attackSkill{cost: 100, reuse: 1000}})
		phys := v.castDefinition(skillDefinition{Attack: &attackSkill{cost: 100, reuse: 1000}})
		if w.id == 349 && (magic.Attack.cost != 95 || phys.Attack.reuse != 700) || w.id == 363 && (magic.Attack.cost != 90 || v.mpFactor != 1.2) || w.id == 364 && (phys.Attack.cost != 80 || phys.Attack.reuse != 700) {
			t.Fatal("song modifiers", w.id)
		}
	case 365:
		if v.magicCriticalBase() != 10 {
			t.Fatal("siren")
		}
	case 366:
		if v.run != before.run/2 {
			t.Fatal("shadows")
		}
	case 1362, 1415:
		if v.traits.cancel != -30 || v.traits.debuffFactor() != .81 {
			t.Fatal("ward")
		}
	case 1363, 1414:
		if v.hp != before.hp*1.2 || v.mDef < before.mDef || v.accuracy != before.accuracy+4 || v.traits.criticalDamage != 1.2 {
			t.Fatal("victory")
		}
	case 1364:
		if v.traits.criticalDamage != 1.35 {
			t.Fatal("eye")
		}
	case 1365:
		if v.magic != before.magic*1.75 {
			t.Fatal("soul")
		}
	case 1413:
		if v.mp != before.mp*1.15 || v.pass.magicCost != .8 || v.pass.mpRegen != 20 {
			t.Fatal("magnus")
		}
	case 1416:
		if v.cp != before.cp+800 {
			t.Fatal("fist")
		}
	}
	if !b.expireBoosts(h.at.Add(w.modifier.duration)) {
		t.Fatal("chant expiry")
	}
}

func checkBlessing(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	w := d.Attack
	a, b := shieldPair(t, d, 32)
	if a.shieldView(a.peers[b.actor.id], w) != nil {
		t.Fatal("unrelated target")
	}
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	if a.shieldView(a.peers[b.actor.id], w) == nil {
		t.Fatal("party target")
	}
	old := s.count(3031)
	s.target = s.actor.id
	s.ready = time.Time{}
	if err := s.action(packet{0x2f}.ints(w.id, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 1 || old-s.count(3031) != w.consumeCount {
		t.Fatal("party cast", w.id, s.mp, old)
	}
	h := s.pending[0]
	s.pending = nil
	if err := s.modifierImpact(h.at, h, 0); err != nil {
		t.Fatal(err)
	}
	if s.boosts[w.id].id != w.id {
		t.Fatal("no self blessing", w.id)
	}
	now = h.at
	h = impact{spell: w, recipient: a.peers[b.actor.id]}
	b.actor.party.Store(nil)
	if a.deliverShield(now, h) {
		t.Fatal("party left")
	}
	b.actor.party.Store(r)
	if !a.deliverShield(now, h) {
		t.Fatal("delivery")
	}
	tickShield(t, b, now)
	v, _, _ := b.attributes()
	if b.boosts[w.id].id != w.id {
		t.Fatal("missing blessing")
	}
	switch w.id {
	case 1355:
		if v.magicCriticalBase() != 10 || v.mpFactor != 1.2 {
			t.Fatal("water")
		}
	case 1356:
		if v.regenHPFactor() != 1.2 {
			t.Fatal("fire")
		}
	case 1357:
		if v.criticalPosition(1) != 1 || v.criticalPosition(1.2) != 1.2 {
			t.Fatal("wind")
		}
	case 1411:
		if v.traits.debuffFactor() != 0 {
			t.Fatal("immunity")
		}
	}
}

func TestChantPriority(t *testing.T) {
	a, _ := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	victory := herbEffect{id: 1363, group: "MULTI_BUFF", priority: 2, until: now.Add(time.Minute)}
	magnus := herbEffect{id: 1413, group: victory.group, priority: 1, until: victory.until}
	original := a.base()
	if !a.applyModifier(now, magnus) {
		t.Fatal("magnus")
	}
	a.setMana(a.base().mp)
	if !a.applyModifier(now, victory) || a.applyModifier(now, magnus) || a.mp > int32(original.mp) {
		t.Fatal("priority or mana cap")
	}
	a.health = a.base().hp
	if !a.expireBoosts(victory.until) || a.health != original.hp {
		t.Fatal("health cap")
	}
}

func TestSongCombination(t *testing.T) {
	v := template{boosts: map[int32]herbEffect{349: {id: 349}, 363: {id: 363}, 364: {id: 364}}}
	v.pass.rhythm = .9
	d := skillDefinition{ID: 365, MagicKind: "3", Attack: &attackSkill{cost: 60, reuse: 10000}}
	cast := v.castDefinition(d)
	if cast.Attack.cost != 135 || cast.Attack.reuse != 10000 || d.Attack.cost != 60 {
		t.Fatal("dance count, rhythm or shared definition")
	}
	d = skillDefinition{ID: 352, Attack: &attackSkill{cost: 100, reuse: 10000}}
	p := v.castDefinition(d)
	if p.Attack.cost != 76 || p.Attack.reuse != 4899 { // Java multiplies both double rates before truncating the delay.
		t.Fatal("physical rates", p.Attack.cost, p.Attack.reuse)
	}
}

func checkRestoration(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	s.ready = time.Time{}
	before := s.count(8876)
	cast := func() {
		if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	force := func(rank int32) { f := forceBuff(427, rank); f.until = now.Add(f.duration); s.applyModifier(now, f) }
	delete(s.boosts, 5105)
	force(requiredForce(d.ID) - 1)
	cast()
	if len(s.pending) != 0 || s.count(8876) != before {
		t.Fatal("weak spell force", d.ID)
	}
	force(requiredForce(d.ID))
	mp, hp, ready := s.mp, s.health, s.ready
	defer func() { s.mp, s.health, s.ready = mp, hp, ready }()
	s.health = 1
	s.mp = 100
	if d.ID == 1425 {
		s.mp = 250
		s.applyModifier(now, herbEffect{id: 99999, cleansable: true, until: now.Add(time.Minute)})
	}
	cast()
	if len(s.pending) != 1 || before-s.count(8876) != 1 || s.skillReuse[d.ID].Sub(now) != time.Duration(d.Attack.reuse)*time.Millisecond {
		t.Fatal("restoration", d.ID, before, s.count(8876), len(s.pending), s.skillReuse[d.ID].Sub(now))
	}
	cost := s.pending[0].spell.cost
	for range 2 {
		h := s.pending[0]
		s.pending = nil
		if err := s.elementImpact(h, h.at, nil); err != nil {
			t.Fatal(err)
		}
	}
	v, _, _ := s.attributes()
	if d.ID == 1425 && s.boosts[99999].id != 0 {
		t.Fatal("purification field")
	}
	if d.ID == 1427 && !s.invincible(s.ready) {
		t.Fatal("missing flames")
	}
	if d.ID == 1426 && s.health != v.hp || d.ID == 1428 && s.mp != min(int32(v.mp), 1600-cost) {
		t.Fatal("restore", d.ID, s.health, s.mp, v.hp, v.mp)
	}
}

func TestRestorationRecipients(t *testing.T) {
	for _, id := range []int32{1426, 1428} {
		w := &attackSkill{id: id, rank: 1, area: 900, aura: true}
		a, b := shieldPair(t, skillDefinition{ID: id, Attack: w}, 32)
		cls := a.game.classes[0]
		cls.hp, cls.mp = 500, 3000
		a.game.classes[0] = cls
		b.game.classes[0] = cls
		b.health, b.mp = 100, 200
		b.publishPeer()
		p := a.peers[b.actor.id]
		if a.chantPeer(p, w) != nil {
			t.Fatal("unrelated player", id)
		}
		a.actor.clan.id, b.actor.clan.id = 3, 3
		b.publishPeer()
		if (a.chantPeer(p, w) != nil) != (id == 1426) {
			t.Fatal("clan", id)
		}
		if id == 1428 {
			roster := &partyRoster{members: []*participant{a.actor, b.actor}}
			a.actor.party.Store(roster)
			b.actor.party.Store(roster)
		}
		now := time.Now()
		if err := a.chantImpact(impact{spell: w, allies: []knownPeer{p}}, now); err != nil {
			t.Fatal(err)
		}
		tickShield(t, b, now)
		if id == 1426 && b.health != 500 || id == 1428 && b.mp != 1700 {
			t.Fatal(id, b.health, b.mp)
		}
		b.health = 0
		b.restoreChant(id, now)
		if b.health != 0 {
			t.Fatal("revived", id)
		}
	}
}
