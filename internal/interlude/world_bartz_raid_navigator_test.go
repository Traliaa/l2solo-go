package interlude

import (
	"slices"
	"testing"
	"time"
)

func testBartzNavigatorStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "1")
	t.Setenv("TEST_TRIO_NAVIGATOR", "1")
	t.Setenv("TEST_TRIO_RAID_TRAVEL", "1")
	for _, name := range []string{"TEST_TRIO_MASS", "TEST_TRIO_COALITION", "TEST_TRIO_ROUTE", "L2SOLO_BARTZ_CLAN", "L2SOLO_BARTZ_MASS"} {
		t.Setenv(name, "")
	}
	testBartzRaidStorage(t, g)
}

type navigatorCheck struct {
	v               *bartzTransit
	medic           *play
	until           time.Time
	stopped, goal   point
	waited, resumed bool
}

func (c *navigatorCheck) watch(t *testing.T, p *huntingParty, r *raidParty) {
	t.Helper()
	v := p.raid.travel
	if v == nil || v.boss != r.boss || p.raid.boss != nil || p.raid.target != nil || r.guards[0].hp != r.guards[0].maxHP {
		t.Fatal("lost march or early pull")
	}
	if c.v == nil {
		c.v, c.until, c.goal = v, v.until, v.goal
		c.medic = v.teams[0].raid.medic
		c.stopped = position(c.medic.selected)
		if len(c.medic.move.path) == 0 || v.leg[c.medic] == c.stopped {
			t.Fatal("expected ordinary first step")
		}
		if err := c.medic.send(c.medic.stopMoving()); err != nil {
			t.Fatal(err)
		}
		return
	}
	if v != c.v || v.until != c.until || v.goal != c.goal {
		t.Fatal("replaced journey or changed time limit")
	}
	if !v.rerouted {
		if len(c.medic.move.path) > 0 || position(c.medic.selected) != c.stopped {
			t.Fatal("moved before others were ready")
		}
		c.waited = true
		return
	}
	// partyTick also calls advance. With a simulated clock ahead of the
	// command clock it can consume the whole issued segment in this tick.
	trace := v.trace[c.medic]
	if !c.waited || len(trace) < 2 || !v.ownsRaidMove(c.medic) || trace[0] != c.stopped || v.leg[c.medic] == c.stopped ||
		trace[len(trace)-1] != v.leg[c.medic] || !slices.Contains(trace, position(c.medic.selected)) ||
		len(c.medic.move.path) == 0 && position(c.medic.selected) != v.leg[c.medic] {
		t.Fatal("did not resume interrupted leg from actual position")
	}
	c.resumed = true
	t.Log("stopped the healer, waited for peers and recovered the original raid walk")
}

func TestBartzNavigatorPulse(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "1")
	for _, groups := range []int{1, 2} {
		w, r := raidTravelWorld(t, groups, 1300)
		p := w.parties[0]
		now := time.Now()
		var c navigatorCheck
		for i := 0; i < 350; i++ {
			now = now.Add(100 * time.Millisecond)
			if err := w.partyTick(now); err != nil {
				t.Fatal(err)
			}
			if !c.resumed {
				c.watch(t, p, r)
			}
			if p.raid.travel == nil {
				break
			}
			for _, s := range w.members {
				if s.actor.looters.Load() != nil || s.auto != nil || s.closingOn != nil {
					t.Fatal("early attack or channel")
				}
			}
		}
		for _, team := range w.parties {
			if !c.resumed || team.raid.travel != nil || team.raid.boss != r.boss || team.raid.target != r.guards[0] || (team.raid.mass != nil) != (groups > 1) {
				t.Fatal("failed handoff", groups, team.raid.travel != nil)
			}
		}
	}
}

func TestBartzNavigatorRefusal(t *testing.T) {
	for _, mode := range []string{"disabled", "second", "timeout", "foreign", "lost boss", "attack", "lost role", "off path", "guest", "local", "other move", "hazard", "unloaded"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "1")
			w, r := raidTravelWorld(t, 2, 1300)
			now := time.Now()
			if err := w.partyTick(now); err != nil {
				t.Fatal(err)
			}
			v := w.parties[0].raid.travel
			if v == nil {
				t.Fatal("missing departure")
			}
			s := v.teams[0].raid.medic
			s.stopMoving()
			other := v.teams[1].raid.medic
			previous := slices.Clone(v.paths[other])
			switch mode {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_NAVIGATOR", "")
			case "second":
				now = now.Add(10 * time.Second)
				for _, walker := range w.members {
					walker.advance(now)
				}
				if err := w.bartzRaidTravel(now); err != nil {
					t.Fatal(err)
				}
				if !v.rerouted || len(s.move.path) == 0 {
					t.Fatal("no initial recovery")
				}
				s.stopMoving()
			case "timeout":
				now = v.until
			case "foreign":
				r.guards[0].damage = map[*participant]int64{{id: 234}: 1}
			case "lost boss":
				w.g.mobiles = r.guards
			case "attack":
				n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 20}, point: position(s.selected), hp: 100, maxHP: 100}
				n.provoke(s.actor)
				s.visible[n.id] = n
			case "lost role":
				s.learned = nil
			case "off path":
				s.selected.PosY += 80
			case "guest":
				s.actor.party.Store(nil)
			case "local":
				s.localMapBot = true
			case "other move":
				other.move.path = slices.Clone(other.move.path)
			case "hazard":
				x, y := int32(spawnX+120), int32(spawnY)
				w.g.damageArea = &damageArea{territory: territory{Min: spawnZ - 50, Max: spawnZ + 50, Nodes: []xy{{x - 10, y - 20}, {x + 10, y - 20}, {x + 10, y + 20}, {x - 10, y + 20}}}}
			case "unloaded":
				w.g.geo = &region{tiles: map[[2]int32]*region{}}
			}
			// Let the rest finish their original segment without running any
			// unrelated AI after cancellation.
			for _, walker := range w.members {
				if mode != "other move" {
					walker.advance(now.Add(10 * time.Second))
				}
			}
			if err := w.bartzRaidTravel(now); err != nil {
				t.Fatal(err)
			}
			for _, p := range w.parties {
				if p.raid.travel != nil || !p.raid.retry.After(now) {
					t.Fatal("missing release")
				}
			}
			if mode == "other move" && len(other.move.path) == 0 {
				t.Fatal("cancelled a foreign movement")
			}
			if mode != "second" && (v.rerouted || !slices.Equal(v.paths[other], previous)) {
				t.Fatal("partial replacement")
			}
		})
	}
}
