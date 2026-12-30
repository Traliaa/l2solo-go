package interlude

import (
	"slices"
	"testing"
	"time"
)

func siegePetMP(s *play) int32 {
	if s.career != nil {
		return s.career.pet.mp
	}
	return s.companion.mp
}

func checkSiegePetPower(t *testing.T, s *play, dummy *npc, action uint32, skill *companionPower) {
	t.Helper()
	v := &s.career.pet
	mp := v.mp
	order := func() {
		t.Helper()
		if err := s.process(s.ctx, packet{0x45}.ints(int32(action), 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	order()
	cast := v.cast
	if cast == nil || cast.skill.id != skill.ID || cast.at.IsZero() {
		t.Fatal("pet command", action, skill.ID, mp)
	}
	order()
	if v.cast != cast {
		t.Fatal("duplicate pet cast", action)
	}
	if err := s.duelTick(cast.at); err != nil {
		t.Fatal(err)
	}
	if v.cast != nil || v.mp != mp-skill.MPConsume-skill.MPInitialConsume {
		t.Fatal("pet power MP", action, mp, v.mp)
	}
	if skill.Power > 0 && dummy.hp == dummy.maxHP {
		t.Fatal("pet power did no damage", action)
	}
	if skill.ID == 4711 && !v.effects[4711].After(cast.at) {
		t.Fatal("pet defence")
	}
}

func siegeWolfStats(s *play, now time.Time) companionStats {
	if s.career == nil {
		return s.companionStats(now)
	}
	x := s.petStats(now)
	return companionStats{attack: x.attack, defence: x.defence}
}
func siegeWolfBag(s *play) petBag {
	if s.career == nil {
		return s.companion.gear
	}
	return s.career.pet.bag
}
func siegeWolfDeadline(s *play) int64 {
	if s.career == nil {
		return s.companion.stored.UntilMs
	}
	return s.career.pet.until.UnixMilli()
}

// The career bag uses separate object IDs and recreates the player's stack.
func returnedSiegeItem(s *play, item, old int32) bool {
	id := s.itemObject(item)
	if s.career == nil {
		return id == old
	}
	return id != 0 && id != old
}

// Keep the wolf alive for subsequent recall checks.
func siegeWolfFlame(s *play, mage *npc, now time.Time) *npc {
	skill := *mage.guardSkill
	skill.power = 1
	data := *mage.data
	data.Stats.Attack.Magic /= 16
	n := &npc{castleGuard: true, id: 997, data: &data, point: s.pet.pos, hp: mage.maxHP, maxHP: mage.maxHP, guardSkill: &skill}
	// Isolate the repeated spell tick from a new physical attack.
	n.ready = now.Add(time.Second)
	n.casting = &guardCast{finish: now, reuse: now.Add(time.Second), targets: map[*participant]flameVictim{
		s.actor: {generation: s.actor.view.Load().generation, pet: s.pet.id},
	}}
	return n
}

func checkMissedWolfFlame(t *testing.T, s *play, n *npc, now time.Time, roll func(int32) int32) {
	t.Helper()
	s.Conn.(*packetSink).buf.Reset()
	if err := s.respondWithRoll(n, now, roll); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s)
	if len(n.casting.targets) != 0 {
		t.Fatal("stale wolf target not consumed")
	}
}

func checkSiegeWolfMagic(t *testing.T, s *play, mage *npc, now time.Time, roll func(int32) int32) {
	t.Helper()
	n := siegeWolfFlame(s, mage, now)
	skill := n.guardSkill
	hp := checkStoredWolf(t, s, s.petControl)
	damage := s.flamePetDamage(n, skill, roll, now)
	if damage <= 0 || damage >= hp {
		t.Fatal("wolf magic fixture", damage, hp)
	}
	s.Conn.(*packetSink).buf.Reset()
	for i := range 2 {
		if err := s.respondWithRoll(n, now, roll); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			frames := peerPackets(t, s, 0x76, 0x0e)
			if !slices.Equal(frames[0], packet{0x76}.ints(n.id, skill.id, 1, 1, s.pet.id)) || len(frames[1]) < 17 || int32(le.Uint32(frames[1][1:])) != s.pet.id || le.Uint32(frames[1][9:]) != 9 || int32(le.Uint32(frames[1][13:])) != hp-damage {
				t.Fatal("wrong wolf launch or HP", frames)
			}
		} else {
			peerPackets(t, s)
		}
		if got := checkStoredWolf(t, s, s.petControl); got != hp-damage {
			t.Fatal("wolf flame", got, hp, damage)
		}
	}
}

func checkSiegeWolfObserver(t *testing.T, s, viewer *play, mage *npc, now time.Time, roll func(int32) int32) {
	t.Helper()
	n := siegeWolfFlame(s, mage, now)
	n.casting = nil
	n.ready = time.Time{}
	n.guardAggro(guardFocus{s.actor, s.pet.id}, 0, 100)
	s.publishPeer()
	oldPeers := viewer.peers
	viewer.peers = map[int32]knownPeer{s.actor.id: {s.actor, s.actor.view.Load()}}
	viewer.visible[n.id] = n
	viewer.watchAnimations()
	defer func() {
		viewer.stopAnimations()
		delete(viewer.visible, n.id)
		viewer.peers = oldPeers
	}()
	s.Conn.(*packetSink).buf.Reset()
	viewer.Conn.(*packetSink).buf.Reset()
	if err := s.respondWithRoll(n, now, roll); err != nil {
		t.Fatal(err)
	}
	use := peerPackets(t, s, 0x48)[0]
	if n.casting == nil || n.casting.targets[s.actor].pet != s.pet.id || int32(le.Uint32(use[5:])) != s.pet.id {
		t.Fatal("guard did not target wolf")
	}
	if err := viewer.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	frames := peerPackets(t, viewer, 0x48, 0x76)
	if !slices.Equal(frames[0], use) || !matchingLaunch(use, frames[1]) {
		t.Fatal("guard spell mismatch", frames)
	}
	if err := s.respondWithRoll(n, now, roll); err != nil {
		t.Fatal(err)
	}
	if err := viewer.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, viewer)
	peerPackets(t, s)
}
