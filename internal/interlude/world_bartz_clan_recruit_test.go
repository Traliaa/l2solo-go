package interlude

import (
	"testing"
	"time"
)

func clanRecruitFixture(t *testing.T) (*worldTrio, *huntingParty, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "1")
	w, p, l, _ := clanCreateFixture(t)
	l.actor.clan = clanRecord{id: l.actor.id, name: "Wolf", leader: true, rank: 1}
	for _, s := range p.members {
		s.stream = &stream{Conn: &packetSink{}}
		s.visible = map[int32]*npc{}
	}
	return w, p, l, p.members[1]
}

func TestBartzClanRecruitEligibility(t *testing.T) {
	for rank, capacity := range []int32{10, 15, 20, 30, 40, 40} {
		if clanCapacity(int32(rank)) != capacity {
			t.Fatal("CT0 capacity", rank)
		}
	}
	for _, reason := range []string{"off", "world", "qa", "human", "player account", "foreign leader", "not leader", "boss", "trade", "combat", "mixed", "full party", "invite", "level", "clan", "cooldown"} {
		t.Run(reason, func(t *testing.T) {
			w, p, l, m := clanRecruitFixture(t)
			now := time.Now()
			if w.bartzClanParty(p, now, false) != l {
				t.Fatal("missing eligible leader")
			}
			// Keep the third member out of the free recruit pool.
			p.members[2].actor.clan = clanRecord{id: l.actor.id, name: "Wolf", rank: 1}
			switch reason {
			case "off":
				t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				m.qaPilot = true
			case "human":
				m.worldBot = false
			case "player account":
				m.user = "ordinary"
				m.actor.owner = m.user
				m.selected.OwnerName = m.user
			case "foreign leader":
				l.actor.clan.id++
			case "not leader":
				l.actor.clan.leader = false
			case "boss":
				p.raid.travel = &bartzTransit{}
			case "trade":
				w.peerTrade.pending = &peerTransfer{buyer: m}
			case "combat":
				m.actor.markOffense(now)
			case "mixed":
				p.members[2].actor.worldHunter = false
			case "full party":
				r := l.actor.roster()
				r.members = append(r.members, &participant{id: 200})
			case "invite":
				m.actor.clanInvite = clanInvitation{from: &participant{id: 202}, clan: true, until: now.Add(time.Minute)}
			case "level":
				m.selected.Xp = 2700
			case "clan":
				m.actor.clan = clanRecord{id: 99, name: "Other"}
			case "cooldown":
				w.clanWork.recruit = now.Add(time.Minute)
			}
			before := m.actor.clanInvite
			if got, err := w.tryBartzClanRecruit(now); got != nil || err != nil || before != m.actor.clanInvite {
				t.Fatal("unexpected recruitment", err)
			}
		})
	}
}

func TestBartzClanRecruitConflict(t *testing.T) {
	_, _, l, m := clanRecruitFixture(t)
	now := time.Now()
	player := &participant{id: 77, name: "Player", clan: clanRecord{id: 77, name: "Another", leader: true}}
	l.game.chat[player] = make(chan packet, 2)
	conflict := clanInvitation{from: player, clan: true, until: now.Add(time.Minute)}
	m.actor.clanInvite = conflict
	if ok, err := l.bartzClanInvite(m, now); ok || err != nil || m.actor.clanInvite != conflict {
		t.Fatal("accepted another player's invite", err)
	}
	m.clanGrowth.inviter = l.actor
	if err := m.clanRequest(packet{0x25}.ints(1)); err != nil || m.actor.clan.id != 0 || m.actor.clanInvite != conflict {
		t.Fatal("swapped inviter accepted")
	}
	m.actor.clanInvite = clanInvitation{from: l.actor, clan: true, until: now.Add(-time.Second)}
	if err := m.clanRequest(packet{0x25}.ints(1)); err != nil || m.actor.clan.id != 0 {
		t.Fatal("expired invitation accepted")
	}
	m.clanGrowth.inviter = nil
	m.actor.clanInvite = clanInvitation{}
	for len(m.inbox) < cap(m.inbox) {
		m.inbox <- packet{37}
	}
	if ok, err := l.bartzClanInvite(m, now); ok || err != nil || m.actor.clanInvite.from != nil {
		t.Fatal("accepted undelivered invite", err)
	}
}
