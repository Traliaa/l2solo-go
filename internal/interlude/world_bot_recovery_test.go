package interlude

import (
	"testing"
	"time"
)

// Local sessions with the existing party model and rank I of CT0 Resurrection.
// The cleric starts with its skill, without training or progression during the test.
func worldRecoveryTeam(t *testing.T) (*huntingParty, *play, *play, *play, time.Time) {
	t.Helper()
	p, leader, guard := spacingPair(t)
	g := leader.game
	g.server.ID = 1
	g.restart = restartMap{towns: map[string][]point{"talking_island_town": {p.home}}}
	c := g.classes[0]
	c.reach, c.pAtk, c.pDef = 80, 50, 100
	g.classes[0] = c
	c.class = 15
	c.skills = []skillDefinition{{ID: 1016, DisplayLevel: 1, Initial: 12, Cost: 47, Hit: 6000, Delay: 120000, RawRange: "400"}}
	g.classes[15] = c
	healer := &play{inside: true, worldBot: true, ctx: t.Context(), game: g, selected: &character{ObjectID: 3, Name: "Three", ClassID: 15, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}, stream: &stream{Conn: &packetSink{}}}
	healer.enter()
	t.Cleanup(healer.leave)
	p.members = append(p.members, healer)
	party := &partyRoster{members: []*participant{leader.actor, guard.actor, healer.actor}}
	for _, s := range p.members {
		s.actor.party.Store(party)
		s.visible = map[int32]*npc{}
		s.publishPeer()
		if !s.worldBot || s.qaPilot || !s.ownsCharacter() {
			t.Fatal("not ordinary world bots")
		}
	}
	t.Cleanup(func() { healer.actor.party.Store(nil) })
	syncPlayers(t, p.members...)
	return p, leader, guard, healer, time.Now()
}

func TestWorldBotRecovery(t *testing.T) {
	for _, mode := range []string{"same", "new", "neutral", "retarget", "drained", "healerDead", "insufficient", "bothDead"} {
		t.Run(mode, func(t *testing.T) {
			p, leader, guard, h, now := worldRecoveryTeam(t)
			roster := leader.actor.roster()
			tick := func(at time.Time) {
				t.Helper()
				if err := p.pulse(at); err != nil {
					t.Fatal(err)
				}
			}
			fall := func(s *play) {
				t.Helper()
				s.takeDamageAt(s.health, now)
				s.publishPeer()
				if s.health != 0 || s.actor.here.Load() != nil {
					t.Fatal("expected death")
				}
			}
			if mode != "healerDead" {
				fall(leader)
			}
			if mode == "healerDead" || mode == "bothDead" {
				fall(h)
			}
			if mode == "insufficient" {
				h.mp = 58
			}
			monster := func(id int32) *npc {
				n := lessonMob(leader, id, 0, 32)
				n.ready = now.Add(time.Minute)
				n.hp, n.maxHP = 5000, 5000
				guard.visible[id], h.visible[id] = n, n
				return n
			}
			var target *npc
			switch mode {
			case "same", "new", "neutral", "retarget":
				target = monster(71)
				if mode != "new" {
					p.focus = target
				}
				if mode == "new" || mode == "same" {
					target.provoke(h.actor)
				}
			}
			tick(now)
			switch mode {
			case "healerDead", "insufficient", "bothDead":
				if mode == "bothDead" {
					tick(now.Add(time.Second))
				}
				if leader.health <= 0 || h.health <= 0 || h.raising() || !h.skillReuse[1016].IsZero() {
					t.Fatal("town fallback did not recover", leader.health, h.health)
				}
				if mode == "insufficient" && h.mp != 58 {
					t.Fatal("unfunded resurrection")
				}
			case "same", "new", "neutral":
				if !h.raising() || h.mp != 68 || leader.health != 0 {
					t.Fatal("missing or unpaid cast", h.raising(), h.mp, leader.health)
				}
				if mode == "neutral" {
					if guard.auto != nil || len(guard.pending) != 0 {
						t.Fatal("pulled neutral during recovery")
					}
				} else if guard.auto != target || len(guard.pending) != 1 {
					t.Fatalf("guard idle during resurrection: threat=%d focus=%t selected=%d", p.priority(target, now), p.focus == target, guard.target)
				}
				tick(now.Add(100 * time.Millisecond))
				if h.mp != 68 || !h.raising() || len(guard.pending) > 1 {
					t.Fatal("duplicate response")
				}
			case "drained":
				if !h.raising() {
					t.Fatal("no raise")
				}
				h.mp = 0
				tick(h.ready)
				if h.mp >= 47 || !h.skillReuse[1016].IsZero() || leader.health != 65 {
					t.Fatal("MP loss did not cancel and fall back", h.mp, leader.health)
				}
			case "retarget":
				if !h.raising() {
					t.Fatal("no raise")
				}
				target.hp, target.revive = 0, now.Add(time.Minute)
				next := monster(72)
				tick(h.ready)
				if leader.health != 70 || leader.actor.here.Load() == nil || h.mp != 21 || !h.skillReuse[1016].After(now) || p.focus != next || leader.auto != next {
					t.Fatal("no recovery and retarget", leader.health, h.mp, p.focus == next, leader.target)
				}
			}
			for _, s := range p.members {
				if s.actor.roster() != roster {
					t.Fatal("lost party")
				}
			}
			if roster.members[0] != leader.actor || fieldRole(leader) != 0 || fieldRole(h) != 2 {
				t.Fatal("lost leader or healer role")
			}
		})
	}
}
