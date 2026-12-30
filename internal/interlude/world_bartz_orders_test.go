package interlude

import (
	"testing"
	"time"
)

func orderTeam(t *testing.T) (*huntingParty, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_ORDERS", "1")
	p, a, b := spacingPair(t)
	a.game.server.ID = 1
	a.joinChat()
	b.joinChat()
	b.selected.PosX -= 600
	b.publishPeer()
	return p, a, b
}

func TestBartzOrdersBotLeaderPulse(t *testing.T) {
	p, a, b := orderTeam(t)
	now := time.Now()
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	r := a.actor.roster()
	o := r.campOrder.Load()
	if o == nil || !o.until.Equal(now.Add(30*time.Second)) || !p.waitingParty ||
		len(a.move.path) != 0 || len(b.move.path) == 0 || distance3(b.move.path[len(b.move.path)-1], position(a.selected)) > 16 {
		t.Fatal("bot leader did not call the follower through normal movement")
	}
	if err := p.pulse(now.Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if !r.campOrder.Load().until.IsZero() {
		t.Fatal("still following after arriving")
	}
}

func TestBartzOrdersLeaderOnly(t *testing.T) {
	p, a, b := orderTeam(t)
	g := a.game
	guest := &play{game: g, selected: &character{ObjectID: 3, Name: "Guest"}, stream: &stream{Conn: &packetSink{}}}
	guest.actor = &participant{id: 3, name: "Guest"}
	guest.actor.here.Store(&presence{point: position(a.selected)})
	guest.actor.view.Store(&peerView{point: position(a.selected)})
	guest.joinChat()
	r := &partyRoster{members: []*participant{a.actor, b.actor, guest.actor}}
	for _, m := range r.members {
		m.party.Store(r)
	}
	say := func(text string) {
		t.Helper()
		if err := guest.say(packet{}.text(text).ints(3)); err != nil {
			t.Fatal(err)
		}
	}
	say("за мной")
	if r.campOrder.Load() != nil {
		t.Fatal("guest issued an order to a bot-led party")
	}
	// Promote through the existing CT0 request, then exercise actual party chat.
	if !g.partyRequest(a.actor, packet{0xd0}.short(4).text("Guest"), time.Now()) {
		t.Fatal("leader transfer failed")
	}
	r = guest.actor.roster()
	say("КО МНЕ!")
	if ok, err := p.bartzRegroup(time.Now()); !ok || err != nil || len(b.move.path) == 0 {
		t.Fatal("leader's call was not followed", err)
	}
	say("отмена сбора")
	if ok, err := p.bartzRegroup(time.Now()); ok || err != nil {
		t.Fatal("cancelled order still active", err)
	}
	say("сбор на мне")
	if r.campOrder.Load().until.IsZero() || !g.partyRequest(guest.actor, packet{0xd0}.short(4).text(a.actor.name), time.Now()) {
		t.Fatal("expected current order and handoff")
	}
	if a.actor.roster().campOrder.Load() != nil {
		t.Fatal("order survived leader transfer")
	}
}

func TestBartzOrdersLimits(t *testing.T) {
	p, a, b := orderTeam(t)
	now := time.Now()
	check := func() {
		t.Helper()
		if busy, err := p.bartzRegroup(now); busy || err != nil || len(b.move.path) != 0 {
			t.Fatal("unexpected movement", err)
		}
	}
	t.Setenv("L2SOLO_BARTZ_ORDERS", "0")
	check()
	t.Setenv("L2SOLO_BARTZ_ORDERS", "1")
	a.game.server.ID = 2
	check()
	a.game.server.ID = 1
	p.focus = &npc{}
	check()
	p.focus = nil
	p.trip = &courseTrip{}
	check()
	p.trip = nil
	b.selected.PosX -= 1300
	check()
	b.selected.PosX += 1300
	a.actor.roster().campOrder.Store(&bartzCampOrder{until: now, nextCall: now.Add(time.Minute)})
	check()
}
