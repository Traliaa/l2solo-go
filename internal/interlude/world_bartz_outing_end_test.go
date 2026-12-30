package interlude

import (
	"testing"
	"time"
)

func startBartzOuting(t *testing.T, p *huntingParty, now time.Time) *bartzCampOrder {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_ORDERS", "1")
	t.Setenv("L2SOLO_BARTZ_OUTING_END", "1")
	busy, err := p.bartzRegroup(now)
	o := p.members[0].actor.roster().campOrder.Load()
	if err != nil || !busy || o == nil || o.outing == nil || len(p.members[1].move.path) == 0 {
		t.Fatal("no bot follow leg", err, busy, o)
	}
	return o
}

func testBartzOutingStorage(t *testing.T, p *huntingParty, now time.Time) {
	t.Helper()
	b := p.members[1]
	o := startBartzOuting(t, p, now)
	if stopped, err := p.bartzRegroup(o.until); err != nil || !stopped || len(b.move.path) != 0 || len(b.move.remaining) != 0 {
		t.Fatal("expired follow not stopped", err)
	}
	o = startBartzOuting(t, p, o.nextCall.Add(time.Second))
	checkOutingReplacement(t, p, o)
	t.Log("CT0 bot roster stopped its expired follow and preserved a replacement click")
}

func checkOutingReplacement(t *testing.T, p *huntingParty, o *bartzCampOrder) {
	t.Helper()
	b := p.members[1]
	if err := b.walkCourseLeg(position(p.members[0].selected), o.until.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	path := b.move.path
	if len(path) == 0 || o.outing.legs[b] == &path[len(path)-1] {
		t.Fatal("missing replacement path")
	}
	if stopped, err := p.bartzRegroup(o.until); err != nil || stopped || len(b.move.path) != len(path) || &b.move.path[0] != &path[0] {
		t.Fatal("cancelled a new click to the same point", err)
	}
}

func TestBartzOutingExpiry(t *testing.T) {
	p, _, _ := orderTeam(t)
	testBartzOutingStorage(t, p, time.Now())
}

func TestBartzOutingArrival(t *testing.T) {
	p, a, b := orderTeam(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_OUTING_END", "1")
	if err := p.pulse(now); err != nil || len(b.move.path) == 0 {
		t.Fatal("follow", err)
	}
	buf := &b.Conn.(*packetSink).buf
	buf.Reset()
	now = b.move.start.Add(time.Duration(320 * float64(time.Second) / float64(b.speed())))
	b.advance(now)
	at := position(b.selected)
	if len(b.move.path) == 0 || distance3(at, position(a.selected)) > 350 {
		t.Fatal("failed to approach")
	}
	if stopped, err := p.bartzRegroup(now); err != nil || !stopped || len(b.move.path) != 0 || len(b.move.clickTail) != 0 || position(b.selected) != at {
		t.Fatal("did not stop after crossing the regroup threshold", err)
	}
	peerPackets(t, b, 0x47)
	if stopped, err := p.bartzRegroup(now); err != nil || stopped || buf.Len() != 0 {
		t.Fatal("duplicate stop", err)
	}
}

func TestBartzOutingProtected(t *testing.T) {
	for _, name := range []string{"disabled", "world", "player", "qa", "dead", "hurt", "cast", "attack", "wounded", "rescue", "focus", "threat", "trade", "raid", "trip", "foreign", "leader", "order", "active"} {
		t.Run(name, func(t *testing.T) {
			p, a, b := orderTeam(t)
			now := time.Now()
			o := startBartzOuting(t, p, now)
			r := a.actor.roster()
			end := o.until
			switch name {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_OUTING_END", "")
			case "world":
				a.game.server.ID = 2
			case "player":
				b.actor.mapBot = false
			case "qa":
				b.qaPilot = true
			case "dead":
				a.health = 0
			case "hurt":
				a.health = 20
			case "cast":
				a.pending = []impact{{spell: &attackSkill{}}}
			case "attack":
				a.auto = &npc{}
			case "wounded":
				a.woundedUntil = end.Add(time.Second)
			case "rescue":
				p.rescueID = 3
			case "focus":
				p.focus = &npc{}
			case "threat":
				a.actor.offenseUntil.Store(end.Add(time.Second).UnixNano())
			case "trade":
				b.managing = true
			case "raid":
				p.raid.travel = &bartzTransit{}
			case "trip":
				p.trip = &courseTrip{}
			case "foreign":
				a.move.path = []point{{x: 22}}
			case "leader":
				a.actor.party.Store(&partyRoster{members: []*participant{b.actor, a.actor}})
			case "order":
				r.campOrder.Store(&bartzCampOrder{stay: true})
			case "active":
				end = now.Add(time.Millisecond)
			}
			path := b.move.path
			if _, err := p.bartzRegroup(end); err != nil || len(b.move.path) != len(path) || &b.move.path[0] != &path[0] {
				t.Fatal("protected movement changed", err)
			}
			if name == "focus" && p.focus == nil || name == "attack" && a.auto == nil || name == "cast" && len(a.pending) != 1 {
				t.Fatal("lost active action")
			}
		})
	}
}
