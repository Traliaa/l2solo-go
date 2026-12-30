package interlude

import (
	"testing"
	"time"
)

func groupHealFixture(t *testing.T) (*huntingParty, *play, *play, *participant) {
	t.Helper()
	p, h, g := aidPair(t)
	h.learned = []skillDefinition{{ID: 1219, DisplayID: 1219, DisplayLevel: 1, Attack: &attackSkill{id: 1219, rank: 1, heal: 249, hot: 7, area: 1000, hit: 7000, cost: 92, initial: 23, reuse: 25000}}}
	h.mp = 500
	h.health, g.health = 60, 60
	h.publishPeer()
	g.publishPeer()
	ally := &participant{id: 3, mapBot: true}
	v := *g.actor.view.Load()
	ally.publishView(&v)
	h.peers[ally.id] = knownPeer{ally, &v}
	r := &partyRoster{members: []*participant{h.actor, g.actor, ally}}
	for _, a := range r.members {
		a.party.Store(r)
	}
	return p, h, g, ally
}

func TestBartzGroupHealDecision(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GROUP_HEAL", "1")
	for _, mode := range []string{"off", "threshold", "range", "dead", "left", "pending", "no MP", "reuse", "disabled", "unlearned", "rank", "missing ore", "ready", "critical"} {
		t.Run(mode, func(t *testing.T) {
			p, h, g, a := groupHealFixture(t)
			now := time.Now()
			want := int32(0)
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_GROUP_HEAL", "0")
			case "threshold":
				g.health = 77
			case "range":
				g.selected.PosX += 1000
			case "dead":
				g.health = 0
			case "left":
				g.actor.party.Store(nil)
			case "pending":
				a.shields.healing = 20
			case "no MP":
				h.mp = 114
			case "reuse":
				h.startReuse(1219, 1, now, 25000)
			case "disabled":
				h.learned[0].disabled = true
			case "unlearned":
				h.learned = nil
			case "rank":
				h.learned[0].DisplayLevel = 2
			case "missing ore":
				h.learned = append(h.learned, skillDefinition{ID: 1402, DisplayLevel: 1, Attack: &attackSkill{id: 1402, rank: 1, area: 750, heal: 690, cost: 48, initial: 12, hit: 3000, reuse: 10000, consumeID: 3031, consumeCount: 4}})
				want = 1219
			case "ready":
				want = 1219
			case "critical":
				h.learned = append(h.learned, aidRank(1011))
				g.health = 33
				want = 1011
			}
			g.publishPeer()
			if err := p.aid(now); err != nil {
				t.Fatal(err)
			}
			if want == 0 {
				if len(h.pending) != 0 {
					t.Fatal("unexpected cast")
				}
				return
			}
			if len(h.pending) != 1 || h.pending[0].spell.id != want {
				t.Fatal("wrong spell", h.pending)
			}
			if want == 1219 && (len(h.pending[0].allies) != 2 || h.mp != 477 || !h.pending[0].launch) {
				t.Fatal("missing party launch", h.pending, h.mp)
			}
		})
	}
}

func TestBartzAidExcludesRecharge(t *testing.T) {
	for _, flag := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_AID", flag)
		p, h, g := aidPair(t)
		h.learned = []skillDefinition{aidRank(1013)}
		g.health = 25
		g.publishPeer()
		if err := p.aid(time.Now()); err != nil || len(h.pending) != 0 {
			t.Fatal("used recharge to heal HP", flag, err)
		}
	}
}
