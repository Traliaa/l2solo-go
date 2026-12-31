package interlude

import (
	"testing"
	"time"
)

func streetWorld(t *testing.T) (*worldTrio, *play, *play, *play, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_STREET", "")
	w, s, b, h, now := replyWorld(t, false)
	t.Setenv("L2SOLO_BARTZ_STREET", "1")
	t.Setenv("L2SOLO_BARTZ_SQUARE", "")
	w.campus.gates[0].point.y -= 500
	s.selected.PosY += 300
	s.publishPeer()
	// peerGearWorld moves the actors from the combat fixture. Say2
	// uses presence (updated by the live tick) for its original broadcast.
	s.actor.here.Store(&presence{position(s.selected), s.base().level})
	h.actor.here.Store(&presence{position(h.selected), h.base().level})
	syncPlayers(t, h, s)
	return w, s, b, h, now.Add(time.Second)
}

func TestBartzStreet(t *testing.T) {
	w, s, b, _, now := streetWorld(t)
	if err := w.market(now); err != nil {
		t.Fatal(err)
	}
	v := s.bazaar.street
	if v == nil || v.lot.shop != b {
		t.Fatal("missing visitor")
	}
	p := w.parties[0]
	check := func(expected bool) {
		t.Helper()
		active, err := p.marketPulse(now)
		if err != nil || active != expected {
			t.Fatal("market pulse", err, active, expected)
		}
	}
	check(true)
	if len(s.move.path) == 0 || position(s.selected) != v.origin {
		t.Fatal("no walk")
	}
	now = now.Add(8 * time.Second)
	s.advance(now)
	s.publishPeer()
	check(true)
	if v.pause != now.Add(4*time.Second) || position(s.selected) != v.goal {
		t.Fatal("no stop", position(s.selected), v.goal)
	}
	now = v.pause.Add(-1)
	check(true)
	now = v.pause
	check(true)
	if !v.returning || len(s.move.path) == 0 {
		t.Fatal("no return")
	}
	now = now.Add(8 * time.Second)
	s.advance(now)
	s.publishPeer()
	check(false)
	if s.bazaar.street != nil || position(s.selected) != v.origin || b.store != v.lot.store || s.count(1060) != 3 || w.peerTrade.pending != nil {
		t.Fatal("not released")
	}
	w.streetPulse(now.Add(6 * time.Minute))
	if s.bazaar.street != nil {
		t.Fatal("repeated window")
	}
}

func TestBartzStreetReject(t *testing.T) {
	for _, reason := range []string{"off", "qa", "world", "player", "town", "gate", "floor", "sold", "crowd", "blocked", "party", "priority", "hurt", "expired", "closed", "combat", "cooldown"} {
		t.Run(reason, func(t *testing.T) {
			w, s, b, _, now := streetWorld(t)
			p := w.parties[0]
			switch reason {
			case "off":
				t.Setenv("L2SOLO_BARTZ_STREET", "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "player":
				s.actor.mapBot = false
			case "town":
				s.selected.PosX += 3000
				s.publishPeer()
			case "gate":
				w.campus.gates = nil
			case "floor":
				b.selected.PosZ += 60
				b.publishPeer()
			case "sold":
				b.findItem(1060).Quantity = 1
			case "crowd":
				for _, off := range []point{{120, 0, 0}, {-120, 0, 0}, {0, 120, 0}, {0, -120, 0}} {
					at := position(b.selected)
					at.x += off.x
					at.y += off.y
					w.campus.gates = append(w.campus.gates, &npc{point: at})
				}
			case "blocked":
				w.g.geo.tiles = nil
			case "party":
				p.members = append(p.members, b)
			case "priority":
				w.giranStalls.square.draft = &squareDraft{author: s}
			case "cooldown":
				s.bazaar.streetAfter = now.Add(time.Second)
			default:
				w.streetPulse(now)
				if busy, err := p.marketPulse(now); err != nil || !busy || len(s.move.path) == 0 {
					t.Fatal("not walking", err)
				}
				switch reason {
				case "hurt":
					s.woundedUntil = now.Add(time.Second)
				case "expired":
					now = s.bazaar.street.expires
				case "closed":
					delete(w.giranStalls.active, b)
				case "combat":
					s.actor.offenseUntil.Store(now.Add(time.Minute).UnixNano())
				}
				if busy, err := p.marketPulse(now); busy || err != nil || len(s.move.path) != 0 {
					t.Fatal("did not release", err)
				}
			}
			w.streetPulse(now)
			if s.bazaar.street != nil {
				t.Fatal("unexpected walk")
			}
		})
	}
}
