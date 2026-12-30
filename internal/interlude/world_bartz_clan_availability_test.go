package interlude

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

const availabilityEnv = "L2SOLO_BARTZ_CLAN_AVAILABILITY"

func TestBartzClanAvailabilityReasons(t *testing.T) {
	for _, tc := range []struct {
		name string
		why  clanBlock
	}{
		{"free", clanFree}, {"away", clanAbsent}, {"no view", clanAbsent}, {"dead", clanDead}, {"guest dead", clanDead}, {"store", clanShop}, {"craft", clanShop}, {"invite", clanInvite}, {"expired", clanFree}, {"room", clanRoom}, {"guest room", clanRoom}, {"guest grouped", clanGuestParty}, {"full", clanFull}, {"member", clanNotLeader}, {"mixed", clanMixed}, {"stale", clanMixed}, {"level", clanLevel}, {"span", clanLevel}, {"distance", clanFar}, {"boundary", clanFree},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, p, x := bartzClanFixture(t)
			a, g := b.actor, p.actor
			now := time.Now()
			r := &partyRoster{members: []*participant{a, x.actor}}
			switch tc.name {
			case "away":
				a.here.Store(nil)
			case "no view":
				g.view.Store(nil)
			case "dead":
				a.view.Store(&peerView{dead: true})
			case "guest dead":
				g.view.Store(&peerView{dead: true})
			case "store":
				a.view.Store(&peerView{peerLook: peerLook{store: &privateStore{}}})
			case "craft":
				g.view.Store(&peerView{peerLook: peerLook{shop: &workshop{}}})
			case "invite":
				a.invite = &invitation{until: now.Add(time.Second)}
			case "expired":
				g.invite = &invitation{until: now}
			case "room":
				a.inRoom.Store(true)
			case "guest room":
				g.inRoom.Store(true)
			case "guest grouped":
				g.party.Store(r)
			case "full":
				r.members = append(r.members, g, g)
				a.party.Store(r)
			case "member":
				r.members[0], r.members[1] = x.actor, a
				a.party.Store(r)
			case "mixed":
				a.party.Store(r)
				x.actor.party.Store(r)
			case "stale":
				x.actor.worldHunter, x.actor.mapBot = true, true
				a.party.Store(r)
			case "level":
				g.here.Store(&presence{level: 46})
			case "span":
				x.actor.worldHunter, x.actor.mapBot = true, true
				x.actor.here.Store(&presence{level: 47})
				x.actor.party.Store(r)
				a.party.Store(r)
			case "distance":
				a.here.Store(&presence{level: 40, point: point{x: 1251}})
			case "boundary":
				a.here.Store(&presence{level: 45, point: point{x: 1250}})
			}
			why, _ := clanAvailability(a, g, now, true)
			if why != tc.why || bartzClanAvailable(a, g, now) != (why == clanFree) {
				t.Fatal("mismatch", why, tc.why)
			}
			helper, line := clanGathering([]*participant{a}, g, now, true)
			if (helper == a) != (why == clanFree) || why != clanFree && !strings.Contains(line, clanBlockLabel[why]) {
				t.Fatal("report", line)
			}
		})
	}
}

func TestBartzClanAvailabilityChat(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	now := time.Now()
	t.Setenv(availabilityEnv, "")
	b.actor.inRoom.Store(true)
	clanAsk(t, p, "кто на сбор?", now)
	if len(p.inbox) != 0 {
		t.Fatal("disabled")
	}
	clanAsk(t, p, "помогите", now)
	expectBartzChat(t, p, 4, "Я рядом")
	t.Setenv(availabilityEnv, "1")
	x.actor.mapBot, x.actor.worldHunter = true, true
	x.actor.clan = p.actor.clan
	x.actor.here.Store(nil)
	now = now.Add(11 * time.Second)
	clanAsk(t, p, "Кто на сбор?", now)
	expectBartzChat(t, p, 4, "не в мире, заняты поиском группы")
	clanAsk(t, p, "почему не берёте", now.Add(3*time.Second))
	if len(p.inbox)+len(b.inbox)+len(x.inbox) != 0 || p.actor.invite != nil {
		t.Fatal("spam or leak")
	}
	b.actor.inRoom.Store(false)
	clanAsk(t, p, "кто свободен", now.Add(11*time.Second))
	expectBartzChat(t, p, 4, "Я рядом")
	if p.actor.invite != nil {
		t.Fatal("invited on status request")
	}
	p.selected.Name = "stale"
	clanAsk(t, p, "кто на сбор", now.Add(22*time.Second))
	if len(p.inbox) != 0 {
		t.Fatal("stale session")
	}
}

func TestBartzClanAvailabilityInvite(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	t.Setenv(availabilityEnv, "1")
	now := time.Now()
	b.game.server.ID = 2
	clanAsk(t, p, "кто на сбор", now)
	b.game.server.ID = 1
	clanAsk(t, x, "кто на сбор", now)
	if len(p.inbox)+len(x.inbox) != 0 {
		t.Fatal("other world or clan")
	}
	clanAsk(t, p, "го кач", now)
	if len(p.inbox) != 2 || (<-p.inbox)[0] != 0x39 {
		t.Fatal("no normal invite")
	}
	expectBartzChat(t, p, 4, "Отправил приглашение")
	before := p.actor.invite
	clanAsk(t, p, "кто на сбор", now.Add(3*time.Second))
	expectBartzChat(t, p, 4, "есть приглашение")
	if before == nil || before != p.actor.invite || p.actor.roster() != nil {
		t.Fatal("replaced invite")
	}
}

func testClanAvailabilityStorage(t *testing.T, lead, guest *play, now time.Time) {
	t.Helper()
	t.Setenv(availabilityEnv, "1")
	ask := func(delay time.Duration, question, want string) {
		t.Helper()
		now = now.Add(delay)
		prior := guest.writes
		guest.writes = &pulseWrites{at: now}
		err := guest.process(t.Context(), packet{0x38}.text(question).ints(4))
		guest.writes = prior
		if err != nil {
			t.Fatal(err)
		}
		if err = guest.socialTick(); err != nil {
			t.Fatal(err)
		}
		line := packet{0x4a}.ints(lead.actor.id, 4).text(lead.actor.name).text("[Бот] " + want)
		if bytes.Count(guest.Conn.(*packetSink).buf.Bytes(), line) != 1 {
			t.Fatal("missing clan availability", want, guest.clanQuestions)
		}
		if err = lead.socialTick(); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(lead.Conn.(*packetSink).buf.Bytes(), line) {
			t.Fatal("clan report leaked")
		}
	}
	ask(time.Minute, "кто на сбор?", "Я рядом и могу принять в группу. Для приглашения напиши «го кач».")
	if guest.actor.invite != nil {
		t.Fatal("automatic invitation")
	}
	ask(3*time.Second, "го кач", "Отправил приглашение в группу.")
	pending := guest.actor.invite
	if pending == nil || pending.leader != lead.actor {
		t.Fatal("missing normal invitation")
	}
	ask(8*time.Second, "почему не берёте?", "На сбор пока некому выйти — есть приглашение.")
	if guest.actor.invite != pending || guest.actor.roster() != nil {
		t.Fatal("changed pending invitation")
	}
	t.Log("clan gathering explained privately while preserving the original party invitation")
}
