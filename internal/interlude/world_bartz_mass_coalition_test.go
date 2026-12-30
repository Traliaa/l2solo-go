package interlude

import (
	"fmt"
	"testing"
	"time"
)

func coalitionWorld(t *testing.T) (*worldTrio, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_COALITION", "1")
	t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "1")
	t.Setenv("L2SOLO_BARTZ_RAID_KIT", "")
	w, b := massHunters(t, 2, true)
	for i, p := range w.parties {
		leader := p.members[0].actor.roster().members[0]
		for _, s := range p.members {
			a := s.actor
			// spacingPair switches two sessions to bots after joinChat.
			a.worldHunter = true
			s.user = fmt.Sprintf("w1_starter_%d", a.id+10)
			s.selected.OwnerName, a.owner = s.user, s.user
			a.clan = clanRecord{id: leader.id, leader: a == leader, name: []string{"Wolf", "Fox"}[i], rank: 1}
		}
	}
	return w, b
}

func TestBartzMassCoalitionSchedule(t *testing.T) {
	w, b := coalitionWorld(t)
	t.Setenv("L2SOLO_BARTZ_RAID", "1")
	now := time.Now().Truncate(5 * time.Second).Add(4200 * time.Millisecond)
	p, q := w.parties[0], w.parties[1]
	p.members[0], p.members[1] = p.members[1], p.members[0]
	step := func(at time.Time) {
		t.Helper()
		if err := w.partyTick(at); err != nil {
			t.Fatal(err)
		}
	}
	step(now)
	c := p.raid.coalition
	if c == nil || q.raid.coalition != c || c.confirmed || c.watch.boss != b.boss || c.seats[0].leader != p.members[1] ||
		!c.start.Equal(now.Add(5800*time.Millisecond)) {
		t.Fatal("proposal", c)
	}
	step(now)
	if c.confirmed {
		t.Fatal("two votes in same tick")
	}
	step(now.Add(100 * time.Millisecond))
	if !c.confirmed {
		t.Fatal("missing second vote")
	}
	step(c.start.Add(-time.Nanosecond))
	for _, party := range w.parties {
		if party.raid.mass != nil || party.raid.coalition != c || party.raid.plan != &c.watch || party.raid.boss != nil {
			t.Fatal("early launch")
		}
		for _, s := range party.members {
			if s.actor.looters.Load() != nil || s.auto != nil || s.closingOn != nil || len(s.pending) > 0 {
				t.Fatal("premature attack")
			}
		}
	}
	step(c.start)
	m := p.raid.mass
	if m == nil || m.coalition != c || q.raid.mass != m || len(m.view.ids) != 6 || m.tank.auto != b.guards[0] || p.raid.plan != nil || q.raid.coalition != nil {
		t.Fatal("scheduled guard pull")
	}
	if err := m.tank.land(b.boss, c.start, 100); err != nil || b.boss.rights.owner(c.start) != 0 {
		t.Fatal("unearned 45-member privilege", err)
	}
	q.members[1].actor.clan = clanRecord{}
	w.beginHunts()
	if err := w.bartzMass(c.start.Add(time.Second)); err != nil || p.raid.mass != nil || q.raid.mass != nil || m.tank.actor.looters.Load() != nil {
		t.Fatal("stale coalition", err)
	}
}

func TestBartzMassCoalitionAdmission(t *testing.T) {
	for _, mode := range []string{"off", "no clans", "missing leader", "single clan", "mixed", "clan name", "account", "human", "missing guide", "qa", "world", "mass off", "kit", "local", "foreign rights"} {
		t.Run(mode, func(t *testing.T) {
			w, b := coalitionWorld(t)
			p, q := w.parties[0], w.parties[1]
			s := q.members[0]
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_COALITION", "")
			case "no clans":
				for _, m := range w.members {
					m.actor.clan = clanRecord{}
				}
			case "missing leader":
				s.actor.clan.leader = false
			case "single clan":
				for _, m := range q.members {
					m.actor.clan = clanRecord{name: "Wolf", id: p.members[0].actor.id, rank: 1}
				}
			case "mixed":
				q.members[2].actor.clan = clanRecord{}
			case "clan name":
				for _, m := range q.members {
					m.actor.clan.name = "WOLF"
				}
			case "account":
				s.user = "Player"
				s.actor.owner = s.user
				s.selected.OwnerName = s.user
			case "human":
				s.actor.mapBot = false
			case "missing guide":
				p.members[0].bags = nil
			case "qa":
				s.qaPilot = true
			case "world":
				w.g.server.ID = 2
			case "mass off":
				t.Setenv("L2SOLO_BARTZ_MASS", "")
			case "kit":
				t.Setenv("L2SOLO_BARTZ_RAID_KIT", "1")
			case "local":
				s.localMapBot = true
			case "foreign rights":
				b.boss.rights.channel = &commandChannel{}
			}
			w.beginHunts()
			if err := w.bartzMass(time.Now()); err != nil || p.raid.coalition != nil || (p.raid.mass != nil) != (mode == "off" || mode == "no clans") {
				t.Fatal("wrong routing", err)
			}
		})
	}
}

func TestBartzMassCoalitionCancel(t *testing.T) {
	for _, mode := range []string{"timeout", "leader", "new roster", "offline", "left", "danger", "range", "floor", "foreign", "guard", "boss", "trade", "guide", "disabled", "kit", "claimed"} {
		t.Run(mode, func(t *testing.T) {
			w, b := coalitionWorld(t)
			now := time.Now()
			p, q := w.parties[0], w.parties[1]
			s := q.members[0]
			w.beginHunts()
			if err := w.bartzMass(now); err != nil || p.raid.coalition == nil {
				t.Fatal("proposal", err)
			}
			now = now.Add(100 * time.Millisecond)
			w.beginHunts()
			if err := w.bartzMass(now); err != nil || p.raid.coalition == nil || !p.raid.coalition.confirmed {
				t.Fatal("confirmation", err)
			}
			now = p.raid.coalition.start
			w.beginHunts()
			switch mode {
			case "timeout":
				now = p.raid.coalition.watch.until
			case "leader":
				s.actor.clan.leader = false
			case "new roster":
				old := s.actor.roster()
				r := &partyRoster{members: old.members, cursor: old.cursor}
				for _, a := range r.members {
					a.party.Store(r)
				}
			case "offline":
				s.actor.here.Store(nil)
			case "left":
				w.parties = w.parties[:1]
			case "danger":
				n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 20}, point: position(s.selected), hp: 100, maxHP: 100}
				n.provoke(s.actor)
				s.visible[n.id] = n
			case "range":
				for _, m := range q.members {
					m.selected.PosX += 720
				}
			case "floor":
				s.selected.PosZ += 250
			case "foreign":
				b.boss.damage = map[*participant]int64{{id: 99}: 1}
			case "guard":
				b.guards[0].damage = map[*participant]int64{{id: 99}: 1}
			case "boss":
				b.boss.health(now, b.boss.hp)
			case "trade":
				w.peerTrade.pending = &peerTransfer{seller: s}
			case "guide":
				p.members[0].bags = nil
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_COALITION", "")
			case "kit":
				t.Setenv("L2SOLO_BARTZ_RAID_KIT", "1")
			case "claimed":
				w.claims[b.boss] = &huntingParty{}
			}
			if err := w.bartzMass(now); err != nil {
				t.Fatal(err)
			}
			for _, team := range []*huntingParty{p, q} {
				if team.raid.coalition != nil || team.raid.plan != nil || team.raid.mass != nil || !team.raid.retry.Equal(now.Add(time.Minute)) {
					t.Fatal("not cancelled")
				}
			}
			if mode == "timeout" {
				w.beginHunts()
				if err := w.bartzMass(now.Add(59 * time.Second)); err != nil || p.raid.coalition != nil {
					t.Fatal("early retry", err)
				}
				if err := w.bartzMass(now.Add(time.Minute)); err != nil || p.raid.coalition == nil {
					t.Fatal("no retry", err)
				}
			}
		})
	}
}
