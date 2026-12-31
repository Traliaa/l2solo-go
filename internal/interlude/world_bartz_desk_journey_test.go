package interlude

import (
	"os"
	"testing"
	"time"
)

const journeyFlag = "L2SOLO_BARTZ_JOURNEY"

func journeyFixture(t *testing.T, distance int32) (*worldTrio, *huntingParty, *play, time.Time) {
	t.Helper()
	t.Setenv(journeyFlag, "1")
	w, all, now := deskFixture(t)
	c := all[5]
	c.selected.PosX += distance
	c.actor.here.Store(&presence{position(c.selected), 40})
	for _, s := range all {
		s.ctx = t.Context()
		cls := w.g.classes[s.selected.ClassID]
		cls.run, cls.walk = 120, 65
		w.g.classes[s.selected.ClassID] = cls
	}
	w.recruitHunters(now, nil)
	p := w.parties[0]
	if len(w.parties) != 1 || p.formation.journey == nil {
		t.Fatal("missing journey after reinforcement")
	}
	return w, p, c, now
}

func TestBartzJourneyWalk(t *testing.T) {
	_, p, c, now := journeyFixture(t, 760)
	from := position(c.selected)
	anchor := p.formation.journey.anchor
	c.ready = now.Add(time.Second)
	if busy, err := p.deskGather(now); err != nil || !busy || len(c.move.path) != 0 {
		t.Fatal("ignored recovery", err)
	}
	now = now.Add(time.Second)
	if busy, err := p.deskGather(now); err != nil || !busy || position(c.selected) != from || len(c.move.path) == 0 {
		t.Fatal("first step", err)
	}
	for i := 0; i < 200; i++ {
		now = now.Add(100 * time.Millisecond)
		prev := position(c.selected)
		c.advance(now)
		if distance3(prev, position(c.selected)) > float64(c.speed())*.1+2 {
			t.Fatal("jump")
		}
		busy, err := p.deskGather(now)
		if err != nil || p.formation.journey == nil {
			t.Fatal("journey lost", err)
		}
		if !busy {
			if distance3(position(c.selected), anchor) >= 120 || p.formation.journey.guard != p.members[0] {
				t.Fatal("not assembled")
			}
			return
		}
	}
	t.Fatal("failed to gather")
}

func TestBartzJourneyInterrupt(t *testing.T) {
	_, p, c, now := journeyFixture(t, 700)
	for i := 0; i < 2; i++ {
		if busy, err := p.deskGather(now); err != nil || !busy || len(c.move.path) == 0 {
			t.Fatal("failed leg", i, err)
		}
		now = now.Add(200 * time.Millisecond)
		c.advance(now)
		c.stopMoving()
	}
	if busy, err := p.deskGather(now); busy || err != nil || p.formation.journey != nil || c.actor.roster() == nil {
		t.Fatal("unbounded retry", err)
	}
}

func TestBartzJourneyGuards(t *testing.T) {
	for _, reason := range []string{"off", "expired", "human", "control", "roster", "march", "range", "exit"} {
		t.Run(reason, func(t *testing.T) {
			w, p, c, now := journeyFixture(t, 640)
			a := p.members[0].actor
			switch reason {
			case "off":
				t.Setenv(journeyFlag, "")
			case "expired":
				now = now.Add(30 * time.Second)
			case "human":
				a.pendingInvite.Store(true)
			case "control":
				c.worldBot = false
			case "roster":
				a.roster().channelPool = true
			case "march":
				c.move.path = []point{position(c.selected), p.formation.journey.anchor}
			case "range":
				c.selected.PosX = spawnX + 1601
			case "exit":
				if !w.g.partyRequest(c.actor, packet{0x2b}, now) {
					t.Fatal("failed departure")
				}
			}
			if busy, err := p.deskGather(now); busy || err != nil || p.formation.journey != nil {
				t.Fatal("stale journey", err)
			}
			if reason == "human" && !a.pendingInvite.Load() || reason == "march" && len(c.move.path) != 2 {
				t.Fatal("foreign action altered")
			}
		})
	}
}

func TestBartzJourneyOpening(t *testing.T) {
	_, p, c, now := journeyFixture(t, 0)
	tank := p.members[0]
	c.actor.shields.healing = 25
	if busy, err := p.deskGather(now); !busy || err != nil || c.actor.shields.healing != 25 || len(c.pending) != 0 {
		t.Fatal("incoming heal ignored or duplicated", err)
	}
	c.actor.shields.healing = 0
	tank.health = tank.base().hp * .75
	if busy, err := p.deskGather(now); !busy || err != nil {
		t.Fatal("low health", err)
	}
	tank.health = tank.base().hp
	if busy, err := p.deskGather(now); busy || err != nil {
		t.Fatal("not ready", err)
	}
	j := p.formation.journey
	n := &npc{id: 502, point: j.anchor, data: &npcData{Level: 40, Type: "Monster"}, hp: 120, maxHP: 120}
	tank.visible = map[int32]*npc{n.id: n}
	if !j.accepts(n, tank, now) || !p.deskYield(c, n, now) || p.deskYield(tank, n, now) {
		t.Fatal("tank does not open")
	}
	tank.health = 0
	if p.deskYield(c, n, now) {
		t.Fatal("dead guard")
	}
	n.data.Level = 36
	if j.accepts(n, tank, now) {
		t.Fatal("level gap")
	}
	n.data.Level = 40
	n.x += 551
	if j.accepts(n, tank, now) {
		t.Fatal("distant pull")
	}
}

func TestBartzJourneyRejoin(t *testing.T) {
	w, p, c, now := journeyFixture(t, 650)
	a, b := p.members[0], p.members[1]
	old := a.actor.roster()
	c.leave()
	reserve := w.members[4]
	w.parties = nil
	w.formTeams(p.origin, []*play{a, b, reserve}, []*huntingParty{p, {members: []*play{reserve}}})
	if p.formation.journey != nil || len(w.parties) != 2 {
		t.Fatal("old journey survived departure")
	}
	w.recruitHunters(now.Add(4*time.Second), nil)
	if len(w.parties) != 1 || p.formation.journey == nil || reserve.actor.roster() == nil || reserve.actor.roster() == old || reserve.actor.roster().members[0] != a.actor || reserve.actor.roster().cursor != old.cursor {
		t.Fatal("no replacement after departure")
	}
}

func testBartzJourneyStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(journeyFlag, "1")
	cls := g.classes[0]
	cls.pAtk, cls.pDef, cls.pSpeed, cls.reach = 100, 100, 450, 100
	g.classes[0] = cls
	runDeskStorage(t, g, true)
}

func checkJourneyHunt(t *testing.T, w *worldTrio, now time.Time, before *partyRoster) {
	t.Helper()
	g := w.g
	a, b, c := w.members[0], w.members[1], w.members[2]
	home := position(a.selected)
	from := position(c.selected)
	away := home
	away.x += 760
	if err := c.processAt(c.ctx, packet{1}.ints(away.x, away.y, away.z, from.x, from.y, from.z, 1), now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Second)
	c.advance(now)
	c.publishPeer()
	if position(c.selected) != away {
		t.Fatal("reserve did not walk out", position(c.selected))
	}
	w.initNotebook()
	n := &npc{id: 810057, point: home, hp: 180, maxHP: 180, respawn: time.Hour, data: &npcData{ID: 20001, Type: "Monster", Level: 1}}
	n.x -= 45
	n.data.Stats.Defence.Physical, n.data.Stats.Defence.Magic = 50, 50
	n.data.Stats.Attack.Power, n.data.Stats.Attack.Speed, n.data.Stats.Attack.Reach = 2, 500, 90
	n.data.Reward.XP, n.data.Reward.SP = 150, 15
	g.mobiles = append(g.mobiles, n)
	g.npcs[cellID(n.point)] = []*npc{n}
	var next *npc
	if os.Getenv(deskFollowFlag) == "1" {
		next = &npc{id: 810058, point: home, hp: 180, maxHP: 180, respawn: time.Hour, data: n.data}
		next.y += 200
		g.mobiles = append(g.mobiles, next)
		g.npcs[cellID(next.point)] = append(g.npcs[cellID(next.point)], next)
	}
	key := bartzPair{a.actor.id, c.actor.id}
	arrived, attacked := false, false
	var earned int64
	for tick := 0; tick < 340; tick++ {
		now = now.Add(100 * time.Millisecond)
		prev := position(c.selected)
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		if len(w.parties) != 1 {
			t.Fatal("no reinforcement")
		}
		p := w.parties[0]
		r := c.actor.roster()
		if r == nil || r != a.actor.roster() || r != b.actor.roster() || len(r.members) != 3 || r.members[0] != a.actor || r.members[2] != c.actor || r.mode != before.mode || r.cursor != before.cursor || c.actor.pendingInvite.Load() {
			t.Fatal("changed roster or loot")
		}
		if !arrived {
			if tick == 0 && (p.formation.journey == nil || len(c.move.path) == 0 || position(c.selected) != away) {
				t.Fatal("no first walk")
			}
			if distance3(position(c.selected), prev) > float64(c.speed())*.1+2 {
				t.Fatal("jump in approach")
			}
			arrived = distance3(position(c.selected), home) < 120
			if !arrived && (p.focus != nil || n.hp != n.maxHP || len(w.memory) != 0) {
				t.Fatal("early attack")
			}
		}
		attacked = attacked || p.focus == n
		if n.hp > 0 || w.memory[key].n == 0 {
			continue
		}
		if w.memory[key].n != 1 || !attacked || !arrived {
			t.Fatal("bad pull accounting")
		}
		var total int64
		var count int
		if err := g.db.QueryRowContext(t.Context(), "SELECT count(*),coalesce(sum(xp),0) FROM interlude_characters WHERE object_id IN ($1,$2,$3) AND xp>0", a.actor.id, b.actor.id, c.actor.id).Scan(&count, &total); err != nil || count != 3 {
			t.Fatal("expected 3 committed XP shares", count, err)
		}
		if earned != 0 {
			if total != earned {
				t.Fatal("duplicate reward")
			}
			if next != nil {
				checkFollowHunt(t, w, now, n, next, total)
			}
			return
		}
		earned = total
	}
	t.Fatal("hunt did not finish", arrived, attacked, n.hp, w.memory[key])
}
