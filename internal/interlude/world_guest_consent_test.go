package interlude

import (
	"testing"
	"time"
)

func TestWorldPartyGuestConsent(t *testing.T) {
	for _, mode := range []string{"accept", "decline", "left", "interrupted", "expired", "mana", "range", "blessing"} {
		t.Run(mode, func(t *testing.T) {
			d := skillDefinition{ID: 1016, DisplayLevel: 1, Cost: 59, Hit: 1200, Delay: 120000, RawRange: "400"}
			h, s := shieldPair(t, d, 32)
			h.worldBot = true
			h.actor.mapBot = true
			h.mp = 100
			r := &partyRoster{members: []*participant{h.actor, s.actor}}
			h.actor.party.Store(r)
			s.actor.party.Store(r)
			defer func() { h.actor.party.Store(nil); s.actor.party.Store(nil) }()
			s.health = 0
			s.actor.here.Store(nil)
			switch mode {
			case "mana":
				h.mp = 58
			case "range":
				s.selected.PosX += 500
			case "blessing":
				s.reviveOffer = true
			}
			s.publishPeer()
			p := huntingParty{members: []*play{h}}
			now := time.Now()
			if mode == "expired" {
				now = now.Add(-2 * time.Minute)
			}
			if err := p.aid(now); err != nil {
				t.Fatal(err)
			}
			if mode == "mana" || mode == "range" || mode == "blessing" {
				if h.raising() {
					t.Fatal("invalid raise")
				}
				return
			}
			if !h.raising() {
				t.Fatal("missing raise")
			}
			if mode == "interrupted" {
				s.actor.party.Store(nil)
			}
			tickShield(t, h, h.ready)
			if mode == "interrupted" {
				if h.mp != 100 || s.actor.raise.Load() != nil {
					t.Fatal("interrupted cast committed")
				}
				return
			}
			tickShield(t, s, h.ready)
			if s.health != 0 || s.partyOffer == nil || h.mp != 41 || !h.skillReuse[1016].After(h.ready) {
				t.Fatal("invalid offer", s.health, h.mp)
			}
			if mode == "left" {
				s.actor.party.Store(nil)
			}
			reply := func(yes int32) {
				if err := s.process(t.Context(), packet{0xc5}.ints(revivePrompt, yes, 0)); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "decline" {
				reply(0)
				tickShield(t, s, h.ready)
			}
			reply(1)
			if (s.health > 0) != (mode == "accept") {
				t.Fatal("unexpected resurrection", s.health)
			}
		})
	}
}
