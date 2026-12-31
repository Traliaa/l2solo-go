package interlude

import (
	"testing"
	"time"
)

func TestBartzClanCrew(t *testing.T) {
	for _, why := range []string{"intent", "swing", "spell", "area", "threat", "movement", "auto", "closing", "pk", "hurt", "close call", "seat", "channel", "invite", "player", "QA", "local", "new party", "new clan", "new leader", "sale", "busy npc", "dead", "unrelated"} {
		t.Run(why, func(t *testing.T) {
			w, p, l, m := clanRecruitFixture(t)
			t.Setenv(clanGuardFlag, "")
			t.Setenv(clanCrewFlag, "1")
			now := time.Now()
			c := bartzRecruitCrew{party: p, leader: l, candidate: m, roster: l.actor.roster()}
			third := p.members[2]
			other := &participant{id: 980}
			other.here.Store(&presence{point: position(third.selected)})
			n := fundGuardMob(third, other)
			n.point = position(third.selected)
			n.victim = other
			if !c.ready(w, now) {
				t.Fatal("unrelated swing before roster lookup")
			}
			switch why {
			case "intent":
				n.attackTarget = third.actor.id
			case "swing":
				n.victim = third.actor
			case "spell":
				n.magic = &monsterMagic{target: m.actor}
			case "area":
				n.casting = &guardCast{targets: map[*participant]flameVictim{third.actor: {}}}
			case "threat":
				n.hate[third.actor] = 10
			case "movement":
				third.move.clickTail = []point{{}}
			case "auto":
				third.auto = n
			case "closing":
				third.closingSpell = &attackSkill{}
			case "pk":
				third.selected.PkKills = 2
			case "hurt":
				third.health = third.base().hp * .31
			case "close call":
				third.health = third.base().hp * .32
			case "seat":
				third.seat = &matchSeat{}
			case "channel":
				third.actor.cc = &commandChannel{}
			case "invite":
				third.actor.invite = &invitation{until: now.Add(time.Minute)}
			case "player":
				third.worldBot = false
			case "QA":
				third.qaPilot = true
			case "local":
				third.localMapBot = true
			case "new party":
				third.actor.party.Store(&partyRoster{members: c.roster.members})
			case "new clan":
				m.actor.clan = clanRecord{id: 99, name: "Other"}
			case "new leader":
				l.actor.clan.leader = false
			case "sale":
				third.quote = &workshop{}
			case "busy npc":
				n.mu.Lock()
				defer n.mu.Unlock()
			case "dead":
				n.victim = third.actor
				n.hp = 0
			}
			if why == "dead" || why == "unrelated" || why == "close call" {
				if !c.ready(w, now) {
					t.Fatal("unnecessary delay")
				}
				return
			}
			before := m.actor.clanInvite
			if ok, err := c.invite(w, now); err != nil || ok || before != m.actor.clanInvite {
				t.Fatal("post-lookup check", err)
			}
		})
	}
}

func TestBartzClanCrewScope(t *testing.T) {
	w, p, _, m := clanRecruitFixture(t)
	t.Setenv(clanCrewFlag, "")
	if w.bartzClanWorkEnabled(clanCrewFlag) {
		t.Fatal("default")
	}
	t.Setenv(clanCrewFlag, "1")
	w.g.server.ID = 2
	if w.bartzClanWorkEnabled(clanCrewFlag) {
		t.Fatal("other world")
	}
	w.g.server.ID = 1
	now := time.Now()
	third := p.members[2]
	other := &participant{id: 999}
	other.here.Store(&presence{})
	n := fundGuardMob(third, other)
	if got, err := w.tryBartzClanRecruit(now); err != nil || got != nil || !w.clanWork.recruit.Equal(now.Add(15*time.Second)) || m.actor.clanInvite.from != nil || n.victim != third.actor || n.hate[other] != 2 || n.attackTarget != other.id {
		t.Fatal("preflight failed", err)
	}
}

func testClanCrewStorage(t *testing.T, w *worldTrio, guest *play, now time.Time) time.Time {
	t.Helper()
	t.Setenv(clanCrewFlag, "1")
	t.Setenv(clanGuardFlag, "")
	p := w.parties[0]
	l, m, third := p.members[0], p.members[1], p.members[2]
	if third.visible == nil {
		third.visible = make(map[int32]*npc)
	}
	n := fundGuardMob(third, guest.actor)
	defer delete(third.visible, n.id)
	n.attackTarget = third.actor.id
	n.hit = now.Add(500 * time.Millisecond)
	n.amount = 20
	if w.bartzClanParty(p, now, false) != l {
		t.Fatal("expected retargeted mob to pass the hate check")
	}
	before := m.actor.clanInvite
	if got, err := w.tryBartzClanRecruit(now); err != nil || got != nil || m.actor.clanInvite != before || m.actor.clan.id != 0 || !w.clanWork.recruit.Equal(now.Add(15*time.Second)) {
		t.Fatal("invited before pending hit", err)
	}
	var count int
	if err := w.g.db.QueryRowContext(t.Context(), "SELECT count(*) FROM interlude_members WHERE clan=$1", l.actor.id).Scan(&count); err != nil || count != 1 || n.victim != third.actor || n.attackTarget != third.actor.id || n.hate[guest.actor] != 2 || n.amount != 20 {
		t.Fatal("membership or attack changed", err, count)
	}
	n.victim = nil
	n.attackTarget = guest.actor.id
	n.amount = 0
	if got, err := w.tryBartzClanRecruit(now.Add(14 * time.Second)); err != nil || got != nil || m.actor.clanInvite != before {
		t.Fatal("retry too early", err)
	}
	t.Log("third member under attack, clan invite deferred until retry")
	return now.Add(16 * time.Second)
}
