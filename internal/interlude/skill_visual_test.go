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
	got := peerPackets(t, s, 0x48, 0x6d, 0x76)
	if !bytes.Equal(got[1], packet{0x6d}.ints(0, 1250, 1250)) {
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
