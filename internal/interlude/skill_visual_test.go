package interlude

import (
	"bytes"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestLevelUpVisual(t *testing.T) {
	s, w, _ := animationFixture(t)
	cls := s.game.classes[0]
	cls.curve = &experienceData{Max: 4, ToLevel: []int64{0, 0, 68, 200}}
	cls.gains = map[int]levelGain{2: {HP: 120}, 3: {HP: 145}}
	s.game.classes[0] = cls
	tick := func() {
		t.Helper()
		if err := s.updateLife(time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	peerPackets(t, s)
	peerPackets(t, w)
	s.actor.progress.Store(&storage.AwardInterludeRow{Xp: 68})
	tick()
	own := peerPackets(t, s, 4, 0x58, 0x2d)
	seen := peerPackets(t, w, 0x2d)
	if !bytes.Equal(own[2], packet{0x2d}.ints(s.actor.id, 15)) || !bytes.Equal(own[2], seen[0]) {
		t.Fatal("level up")
	}
	tick()
	peerPackets(t, s)
	peerPackets(t, w)
	// Quest rewards may update the character before the life tick.
	s.selected.Xp = 201
	tick()
	peerPackets(t, w, 0x2d)
	tick()
	peerPackets(t, w)
}

func TestSkillVisual(t *testing.T) {
	s, w, n := animationFixture(t)
	cast := packet{0x48}.ints(s.actor.id, n.id, 1177, 1, 1250, 3500, 0, 0, 0, 0, 0, 0, 0)
	launch := packet{0x76}.ints(s.actor.id, 1177, 1, 1, n.id)
	if err := s.send(cast, launch); err != nil {
		t.Fatal(err)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	got := peerPackets(t, s, 0x48, 0x76, 0x6d)
	if !bytes.Equal(got[2], packet{0x6d}.ints(0, 1250, 1250)) {
		t.Fatal("wrong gauge")
	}
	seen := peerPackets(t, w, 0x48, 0x76)
	if !bytes.Equal(cast, seen[0]) || !bytes.Equal(launch, seen[1]) {
		t.Fatal("wrong visual")
	}
	delete(w.visible, n.id)
	if err := s.send(cast, packet{0x49}.ints(s.actor.id)); err != nil {
		t.Fatal(err)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w, 0x49)
	peerPackets(t, s, 0x48, 0x6d, 0x49)
	instant := packet{0x48}.ints(s.actor.id, s.actor.id, 1001, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if err := s.send(instant); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s, 0x48)
}

func TestCastGaugeSession(t *testing.T) {
	for _, name := range []string{"complete", "cancel"} {
		t.Run(name, func(t *testing.T) {
			s, w, n := animationFixture(t)
			cls := s.game.classes[0]
			cls.mSpeed = 333
			cls.skills = []skillDefinition{{ID: 1216, DisplayID: 1216, DisplayLevel: 1, Hit: 2000, Delay: 4000, MagicKind: "1", Initial: 2, Cost: 5}}
			s.game.classes[0] = cls
			s.mp, s.health, s.target = 50, 50, n.id
			now := time.Now()
			if err := s.processAt(s.ctx, packet{0x2f}.ints(1216, 0).bytes(0), now); err != nil {
				t.Fatal(err)
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			seen := peerPackets(t, w, 0x48, 0x76)
			own := peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
			ms := int32(s.ready.Sub(now).Milliseconds())
			if !bytes.Equal(own[0], seen[0]) || !bytes.Equal(own[1], seen[1]) ||
				!bytes.Equal(own[1], packet{0x76}.ints(s.actor.id, 1216, 1, 1, s.actor.id)) {
				t.Fatal("heal launch")
			}
			if ms <= 0 || s.mp != 48 || int32(le.Uint32(own[0][17:])) != ms || !bytes.Equal(own[2], packet{0x6d}.ints(0, ms, ms)) {
				t.Fatal("cast", ms, s.mp)
			}
			if name == "cancel" {
				if err := s.processAt(s.ctx, packet{0x37}.short(0), now.Add(time.Millisecond*100)); err != nil {
					t.Fatal(err)
				}
				if err := w.flushAnimations(); err != nil {
					t.Fatal(err)
				}
				own = peerPackets(t, s, 0x49, 0x25, 0x2a)
				seen = peerPackets(t, w, 0x49)
				if !bytes.Equal(own[0], seen[0]) || len(s.pending) != 0 || s.target != 0 || s.mp != 48 || !s.skillReuse[1216].After(now) {
					t.Fatal("abort")
				}
				return
			}
			if err := s.tick(s.ready); err != nil {
				t.Fatal(err)
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			peerPackets(t, w)
			peerPackets(t, s, 14, 14)
			if s.mp != 43 {
				t.Fatal(s.mp)
			}
		})
	}
}

func TestCastGaugeShield(t *testing.T) {
	a, b := shieldPair(t, shieldSkill(1040), 100)
	a.Conn.(*packetSink).buf.Reset()
	b.Conn.(*packetSink).buf.Reset()
	a.watchAnimations()
	b.watchAnimations()
	now := time.Now()
	for _, target := range []*play{b, a} {
		a.target = target.actor.id
		now = now.Add(6 * time.Second)
		castShield(t, a, now)
		if err := b.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		own := peerPackets(t, a, 0x48, 0x76, 0x6d, 14)
		seen := peerPackets(t, b, 0x48, 0x76)
		if !bytes.Equal(own[0], seen[0]) || !bytes.Equal(own[1], seen[1]) || !bytes.Equal(own[1], packet{0x76}.ints(a.actor.id, 1040, 1, 1, target.actor.id)) || len(target.boosts) != 0 {
			t.Fatal("shield start")
		}
		tickShield(t, a, a.ready)
		tickShield(t, b, a.ready)
		if err := b.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		if len(target.boosts) != 1 {
			t.Fatal("shield effect")
		}
		if target == b {
			peerPackets(t, a, 14)
			peerPackets(t, b, 0x7f, 4)
		} else {
			peerPackets(t, a, 14, 14, 0x7f, 4)
			peerPackets(t, b)
		}
	}
}

func TestCastGaugeWindStrike(t *testing.T) {
	s, w, n := animationFixture(t)
	cls := s.game.classes[0]
	cls.mSpeed, cls.magic = 333, 10
	cls.skills = []skillDefinition{{ID: 1177, DisplayID: 1177, DisplayLevel: 1, Attack: &attackSkill{id: 1177, rank: 1, hit: 2000, reuse: 4000, initial: 2, cost: 5, power: 4, magicLevel: 1, reach: 600}}}
	s.game.classes[0] = cls
	n.data.Stats.Defence.Magic = 100
	s.mp, s.health, s.target = 50, 50, n.id
	now := time.Now()
	if err := s.processAt(s.ctx, packet{0x2f}.ints(1177, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	seen := peerPackets(t, w, 0x48, 0x76)
	own := peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
	if !bytes.Equal(own[0], seen[0]) || !bytes.Equal(own[1], seen[1]) || !bytes.Equal(own[1], packet{0x76}.ints(s.actor.id, 1177, 1, 1, n.id)) || s.mp != 48 || n.hp != 100 {
		t.Fatal("wind strike start")
	}
	// Keep the NPC on cooldown through impact. Its counterattack would
	// otherwise add an unrelated Attack packet to the observer's stream.
	n.ready = s.ready.Add(time.Second)
	tickShield(t, s, s.ready)
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w)
	if s.mp != 43 || len(s.pending) != 0 {
		t.Fatal("wind strike impact", s.mp, len(s.pending))
	}
}

func TestHumanMysticLevelRecovery(t *testing.T) {
	s, _, _ := animationFixture(t)
	cls := s.game.classes[0]
	cls.curve = &experienceData{Max: 5, ToLevel: []int64{0, 0, 68, 200, 400}}
	cls.gains = map[int]levelGain{2: {HP: 120, MP: 90}, 3: {HP: 145, MP: 105}, 4: {HP: 170, MP: 130}}
	s.game.classes[10] = cls
	s.selected.ClassID = 10
	tick := func() {
		t.Helper()
		if err := s.updateLife(time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() { s.health = 18; s.setMana(3.5); s.regen = time.Now().Add(time.Hour) }
	full := func() {
		t.Helper()
		caps, _, _ := s.attributes()
		if caps.hp <= 18 || caps.mp <= 3 || s.health != caps.hp || float64(s.mp)+s.mpPart != caps.mp {
			t.Fatalf("hp %v/%v mp %v/%v", s.health, caps.hp, float64(s.mp)+s.mpPart, caps.mp)
		}
	}
	drain()
	tick()
	if s.health != 18 || s.mp != 3 {
		t.Fatal("entry")
	}
	s.actor.progress.Store(&storage.AwardInterludeRow{Xp: 68})
	tick()
	full()
	drain()
	tick()
	if s.health != 18 || s.mp != 3 {
		t.Fatal("duplicate refill")
	}
	s.selected.Xp = 400
	tick()
	full()
}
