package interlude

import (
	"testing"
	"time"
)

func checkScriptFight(t *testing.T, s *play, enemy, ally int32) {
	t.Helper()
	if len(s.career.fights) != 1 {
		t.Fatal("expected a scripted fight", enemy)
	}
	for a, f := range s.career.fights {
		if a.data.ID != enemy || f.target.data.ID != ally {
			t.Fatal("wrong script pair")
		}
		if err := s.scriptFights(f.start.Add(-1)); err != nil || a.scriptedHate != 0 {
			t.Fatal("early", err)
		}
		if err := s.scriptFights(f.start); err != nil || a.scriptedHate != 99999 {
			t.Fatal("hate", err, a.scriptedHate)
		}
		if a.ready.IsZero() {
			t.Fatalf("no swing %d at %v -> %d at %v", enemy, a.location(), ally, f.target.location())
		}
	}
}

func TestRivalAttack(t *testing.T) {
	s, w, a := animationFixture(t)
	b := &npc{id: 65, data: &npcData{Type: "Folk", Level: 12}, point: a.point, hp: 200, maxHP: 200}
	b.x += 10
	a.data.Stats.Attack.Power = 300
	b.data.Stats.Defence.Physical = 100
	s.visible[b.id] = b
	w.visible[b.id] = b
	s.career = &career{}
	now := time.Now()
	s.startFight(a, b, now)
	if err := s.scriptFights(now); err != nil {
		t.Fatal(err)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*play{s, w} {
		attack := peerPackets(t, p, 5)[0]
		if int32(le.Uint32(attack[5:])) != b.id || int32(le.Uint32(attack[1:])) != a.id {
			t.Fatal("wrong pair")
		}
	}
	if err := s.scriptFights(now); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s)
	if b.hp != 200 || a.victim != nil || len(b.hate) != 0 {
		t.Fatal("FolkStatus")
	}
	a.hate = map[*participant]int64{s.actor: 100000}
	s.actor.here.Store(&presence{point: position(s.selected)})
	if m := s.fightSwing(a, b, a.ready, func(int32) int32 { return 0 }); m != nil {
		t.Fatal("ignored higher threat")
	}
	a.hate[s.actor] = 1
	if m := s.fightSwing(a, b, a.ready, func(int32) int32 { return 0 }); len(m) == 0 {
		t.Fatal("did not return to Folk")
	}
	delete(w.visible, b.id)
	if err := s.scriptFights(a.ready); err != nil {
		t.Fatal(err)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w)
	s.instantArea(a, &attackSkill{id: 1273, activation: 100}, a.ready, func(int) int { return 0 })
	if err := s.scriptFights(a.ready); err != nil || a.scriptedHate != 0 {
		t.Fatal("DeleteHate was undone", err)
	}
	if err := s.scriptFights(now.Add(2 * time.Minute)); err != nil || a.scriptedHate != 0 || len(s.career.fights) > 0 {
		t.Fatal("timeout", err)
	}
}
