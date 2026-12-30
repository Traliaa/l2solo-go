package interlude

import (
	"testing"
	"time"
)

func bartzRechargePair(t *testing.T) (*huntingParty, *play, *play) {
	t.Helper()
	p, h, g := aidPair(t)
	h.game.classes[30] = h.game.classes[0]
	h.selected.ClassID = 30
	h.learned = []skillDefinition{{ID: 1013, DisplayID: 1013, DisplayLevel: 1, Attack: &attackSkill{
		id: 1013, rank: 1, magicLevel: 28, initial: 10, cost: 39, heal: 49, reach: 400, escape: 900, hit: 6000, reuse: 12000,
	}}}
	g.mp = 1
	g.publishPeer()
	return p, h, g
}

func TestBartzRechargeNeed(t *testing.T) {
	for _, tc := range []struct {
		class, mp int32
		need      bool
		reserve   float64
	}{
		{16, 19, true, .15}, {16, 20, true, .30}, {97, 64, true, .30}, {16, 65, false, .30},
		{12, 49, true, .30}, {12, 50, false, .30}, {5, 24, true, .30}, {5, 25, false, .30},
	} {
		v := peerView{peerLook: peerLook{class: tc.class}, mp: tc.mp, maxMP: 100}
		if _, reserve, ok := rechargeNeed(&v); ok != tc.need || reserve != tc.reserve {
			t.Fatal(tc, reserve, ok)
		}
	}
}

func TestBartzRechargeLimits(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RECHARGE", "1")
	for _, mode := range []string{"off", "wrong class", "unlearned", "disabled", "rank", "reuse", "self", "left", "dead", "protected", "stale", "knows", "too high", "far", "queued", "reserve", "bishop reserve", "border", "bishop", "first transfer", "third transfer"} {
		t.Run(mode, func(t *testing.T) {
			p, h, g := bartzRechargePair(t)
			now := time.Now()
			want := false
			v := *g.actor.view.Load()
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RECHARGE", "0")
			case "wrong class":
				h.selected.ClassID = 0
			case "unlearned":
				h.learned = nil
			case "disabled":
				h.learned[0].disabled = true
			case "rank":
				h.learned[0].DisplayLevel = 2
			case "reuse":
				h.startReuse(1013, 1, now, 12000)
			case "self":
				v.mp = v.maxMP
				h.mp = 1
			case "left":
				g.actor.party.Store(nil)
			case "dead":
				v.dead = true
			case "protected":
				v.farmProtected = true
			case "stale":
				v.generation++
			case "knows":
				v.knowsRecharge = true
			case "too high":
				v.level = 43
			case "far":
				v.x = position(h.selected).x + 401
				h.learned[0].Attack.reach = 600
			case "queued":
				g.actor.shields.pending = []shieldDelivery{{recharge: h.learned[0].Attack}}
			case "reserve":
				h.mp = 72
			case "bishop reserve":
				h.mp = 60
				v.class = 16
			case "border":
				h.mp = 73
				want = true
			case "bishop":
				h.mp = 61
				v.class = 16
				want = true
			case "first transfer":
				h.game.classes[42] = h.game.classes[0]
				h.selected.ClassID = 42
				want = true
			case "third transfer":
				h.game.classes[105] = h.game.classes[0]
				h.selected.ClassID = 105
				want = true
			}
			g.actor.publishView(&v)
			used, err := p.bartzRecharge(now)
			if err != nil || used != want || (len(h.pending) != 0) != want {
				t.Fatal(used, err, h.pending)
			}
		})
	}
}

func TestBartzRechargePriority(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RECHARGE", "1")
	p, h, g := bartzRechargePair(t)
	bishop := &participant{id: 3, mapBot: true}
	v := *g.actor.view.Load()
	v.class, v.mp = 16, 32
	bishop.publishView(&v)
	h.peers[3] = knownPeer{bishop, &v}
	r := &partyRoster{members: []*participant{h.actor, g.actor, bishop}}
	for _, a := range r.members {
		a.party.Store(r)
	}
	if used, err := p.bartzRecharge(time.Now()); !used || err != nil || h.target != bishop.id {
		t.Fatal("missed bishop", h.target, used, err)
	}
}

func TestBartzRechargeDelivery(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_RECHARGE", "1")
	p, h, g := bartzRechargePair(t)
	now := time.Now()
	h.regen = now.Add(time.Hour)
	if used, err := p.bartzRecharge(now); !used || err != nil || h.mp != 70 {
		t.Fatal("initial MP", used, err, h.mp)
	}
	tickShield(t, h, h.ready)
	if h.mp != 31 || g.mp != 1 || !g.actor.awaitingRecharge() {
		t.Fatal("foreign mutation or missing cost", h.mp, g.mp)
	}
	if err := g.updateLife(h.ready); err != nil || g.mp != 50 || g.actor.awaitingRecharge() {
		t.Fatal("transfer", err, g.mp)
	}
}
