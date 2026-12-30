package interlude

import (
	"testing"
	"time"
)

func sayCamp(t *testing.T, s *play, text string) {
	t.Helper()
	if err := s.say(packet{}.text(text).ints(3)); err != nil {
		t.Fatal(err)
	}
}

func TestBartzOrdersStay(t *testing.T) {
	p, a, b := orderTeam(t)
	sayCamp(t, b, "фармите тут")
	if p.bartzStay() != nil {
		t.Fatal("non-leader changed camp")
	}
	sayCamp(t, a, "Оставайтесь тут!")
	camp := p.bartzStay()
	if camp == nil || camp.anchor != position(a.selected) {
		t.Fatal("missing camp anchor")
	}
	p.home.x += 1600
	original := p.home
	now := time.Now().Add(2 * time.Minute)
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	if p.bartzStay() != camp || p.home != original || len(a.move.path) != 0 || len(b.move.path) == 0 ||
		distance3(b.move.path[len(b.move.path)-1], camp.anchor) > 16 {
		t.Fatal("expected stationary front and one return leg, no automatic FOLLOW")
	}
	if err := p.pulse(now.Add(10 * time.Second)); err != nil || len(a.move.path)+len(b.move.path) != 0 {
		t.Fatal("left camp for the previous field", err)
	}
	sayCamp(t, a, "авто")
	if p.bartzStay() != nil || p.home != original {
		t.Fatal("AUTO did not restore field")
	}
	sayCamp(t, a, "фармите тут")
	if p.bartzStay() == nil {
		t.Fatal("second STAY was not accepted")
	}
	sayCamp(t, a, "ко мне")
	if p.bartzStay() != nil || a.actor.roster().campOrder.Load().until.IsZero() {
		t.Fatal("explicit FOLLOW did not supersede STAY")
	}
}

func TestBartzOrdersStayTargets(t *testing.T) {
	p, a, b := orderTeam(t)
	now := time.Now()
	sayCamp(t, a, "фармите тут")
	camp := p.bartzStay()
	if camp == nil {
		t.Fatal("missing camp")
	}
	a.selected.PosX += 600
	a.publishPeer()
	p.home.x += 1400
	p.response.pullRadius = 1750
	n := &npc{id: 400, data: &npcData{Type: "Monster", Level: 1}, point: camp.anchor, hp: 100, maxHP: 100}
	a.visible = map[int32]*npc{n.id: n}
	n.point.x += 900
	if p.priority(n, now) != 1 {
		t.Fatal("local hunt blocked")
	}
	p.focus = n
	n.point.x++
	if p.allowed(n, now) || p.bartzStay().anchor != camp.anchor {
		t.Fatal("distant neutral target or drifting anchor")
	}
	n.provoke(b.actor)
	if p.priority(n, now) != 2 {
		t.Fatal("ignored attack on companion at edge of camp")
	}
	if !a.game.partyRequest(a.actor, packet{0xd0}.short(4).text(b.actor.name), now) || p.bartzStay() != nil {
		t.Fatal("camp survived leader transfer")
	}
	sayCamp(t, b, "оставайтесь тут")
	if p.bartzStay() == nil {
		t.Fatal("new leader could not establish camp")
	}
	a.game.mu.Lock()
	a.game.dropPartyMember(a.actor, false)
	a.game.mu.Unlock()
	if p.bartzStay() != nil {
		t.Fatal("camp survived roster change")
	}
}
