package interlude

import (
	"testing"
	"time"
)

func checkRevivalBlessing(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	s.ready = time.Time{}
	mp := s.mp
	defer func() { s.mp = mp; s.ready = time.Time{}; delete(s.boosts, d.ID) }()
	s.mp = 500
	s.target = s.actor.id
	qty := s.count(d.Attack.consumeID)
	if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 1 || qty-s.count(d.Attack.consumeID) != d.Attack.consumeCount {
		t.Fatal("revive cast", d.ID)
	}
	h := s.pending[0]
	s.pending = nil
	if err := s.modifierImpact(h.at, h, 0); err != nil {
		t.Fatal(err)
	}
	if s.boosts[d.ID].reviver != s.selected.Name {
		t.Fatal("missing blessing", d.ID)
	}
}
func TestBlessingDeath(t *testing.T) {
	for _, answer := range []int32{0, 1} {
		a, _ := shieldPair(t, skillDefinition{}, 4)
		now := time.Now()
		cls := a.game.classes[0]
		cls.hp = 1000
		a.game.classes[0] = cls
		a.health = 100
		for _, id := range []int32{1323, 1040, 1410} {
			a.applyModifier(now, herbEffect{id: id, until: now.Add(time.Hour)})
		}
		out := a.takeDamageAt(100, now)
		if !a.reviveOffer || a.boosts[1410].id != 0 || a.boosts[1323].id != 0 || a.boosts[1040].id == 0 || out[len(out)-1][0] != 0xed {
			t.Fatal("death", a.boosts)
		}
		prompt := out[len(out)-1]
		request := int32(le.Uint32(prompt[len(prompt)-4:]))
		if request <= 0 || uint32(request) != a.blessingRequest {
			t.Fatal("missing requester")
		}
		for _, wrong := range []int32{0, int32(nextRevivalRequest())} {
			for _, stale := range []int32{0, 1} {
				if err := a.process(t.Context(), packet{0xc5}.ints(revivePrompt, stale, wrong)); err != nil || !a.reviveOffer || a.health != 0 {
					t.Fatal("unrelated resurrection consumed Salvation", err)
				}
			}
		}
		if err := a.answerBlessing(packet{0xc5}.ints(revivePrompt, answer, request)); err != nil {
			t.Fatal(err)
		}
		if err := a.answerBlessing(packet{0xc5}.ints(revivePrompt, 1, request)); err != nil {
			t.Fatal(err)
		}
		if a.health != 650*float64(answer) || a.reviveOffer {
			t.Fatal("revive", answer, a.health)
		}
	}
}
