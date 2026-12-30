package interlude

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func bartzClanFixture(t *testing.T) (*play, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CLAN", "1")
	b, p, x := bartzChatFixture()
	for _, s := range []*play{b, p, x} {
		s.actor.here.Store(&presence{level: 40})
		s.actor.view.Store(&peerView{level: 40, peerLook: peerLook{class: 5}})
	}
	b.actor.clan = clanRecord{id: 1, leader: true, name: "Wolf", rank: 1}
	p.actor.clan = clanRecord{id: 1, name: "Wolf", rank: 1}
	return b, p, x
}

func clanAsk(t *testing.T, p *play, q string, now time.Time) {
	t.Helper()
	p.game.mu.Lock()
	defer p.game.mu.Unlock()
	p.bartzClanChatLocked(q, now)
}

func TestBartzClanChannel(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	say := func(text string) {
		t.Helper()
		if err := p.say(packet{}.text(text).ints(4)); err != nil {
			t.Fatal(err)
		}
		if len(p.inbox) == 0 {
			t.Fatal("missing clan echo")
		}
		msg := <-p.inbox
		if int32(le.Uint32(msg[1:])) != p.actor.id {
			t.Fatal("wrong echo")
		}
		if err := b.socialTick(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("L2SOLO_BARTZ_CLAN", "")
	say("кто онлайн?")
	if len(p.inbox) != 0 {
		t.Fatal("disabled clan answers")
	}
	t.Setenv("L2SOLO_BARTZ_CLAN", "1")
	say("кто онлайн?")
	expectBartzChat(t, p, 4, "В клане онлайн 2.")
	say("ку")
	if len(p.inbox)+len(b.inbox)+len(x.inbox) != 0 {
		t.Fatal("leak or spam")
	}
	b.game.server.ID = 2
	p.clanQuestions = bartzClanQuestions{}
	say("привет")
	if len(p.inbox) != 0 {
		t.Fatal("second server")
	}
}

func TestBartzClanAnswers(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	b.game.restart.grid = map[xy]string{{20, 18}: "giran_castle_town"}
	now := time.Now()
	ask := func(q, want string) {
		t.Helper()
		now = now.Add(11 * time.Second)
		clanAsk(t, p, q, now)
		expectBartzChat(t, p, 4, want)
	}
	ask("Alden, ку", "Привет")
	ask("кто КЛ?", "Я лидер клана.")
	ask("где сбор", "Гиран")
	ask("сколько на ап", "2500000")
	ask("помогите", "Я рядом")
	if p.actor.invite != nil {
		t.Fatal("unsolicited invite")
	}
	x.actor.clan = clanRecord{id: 1, name: "Wolf"}
	x.actor.view.Store(&peerView{peerLook: peerLook{class: 97}})
	ask("роли", "поддержка — 1")
	ask("кто онлайн", "онлайн 3")
	x.actor.here.Store(nil)
	ask("кто онлайн", "онлайн 2")
	if len(x.inbox) != 0 {
		t.Fatal("private advice went to bystander")
	}
	b.actor.clan = clanRecord{id: 2, name: "Fox"}
	p.actor.clan = clanRecord{id: 2, leader: true, name: "Fox"}
	clanAsk(t, p, "кто онлайн", now)
	expectBartzChat(t, p, 4, "онлайн 2")
	ask("кто кл", "Hero")
	b.actor.clan = clanRecord{id: 10, name: "Den"}
	p.actor.clan = b.actor.clan
	ask("кто лидер", "нет в игре")
	p.actor.clan = clanRecord{}
	clanAsk(t, p, "ку", now.Add(time.Minute))
	if len(p.inbox) != 0 {
		t.Fatal("reply after leaving clan")
	}
}

func TestBartzClanOneSpeaker(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	x.actor.mapBot, x.actor.worldHunter = true, true
	x.actor.clan = p.actor.clan
	now := time.Now()
	for _, q := range []string{"NoSuchBot, ку", "[Бот] ку", "вступить в клан", "//admin"} {
		clanAsk(t, p, q, now)
	}
	clanAsk(t, b, "ку", now)
	if len(p.inbox)+len(b.inbox)+len(x.inbox) != 0 {
		t.Fatal("unrecognized or bot message answered")
	}
	clanAsk(t, p, "привет", now)
	expectBartzChat(t, p, 4, "Привет")
	clanAsk(t, p, "ку", now.Add(3*time.Second))
	if len(p.inbox) != 0 {
		t.Fatal("duplicate topic bypass")
	}
	clanAsk(t, p, "Other, ку", now.Add(10*time.Second))
	if len(p.inbox) != 1 {
		t.Fatal("multiple replies")
	}
	other, body := readText((<-p.inbox)[9:], 32)
	text, _ := readText(body, 105)
	if other != "Other" || !strings.Contains(text, "Привет") {
		t.Fatal("wrong recipient", other, text)
	}
	x.actor.clan.name = "Another"
	clanAsk(t, p, "Other, кто онлайн", now.Add(20*time.Second))
	if len(p.inbox) != 0 {
		t.Fatal("clan mismatch")
	}
}

func TestBartzClanInvitation(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	now := time.Now()
	ask := func() { now = now.Add(11 * time.Second); clanAsk(t, p, "го кач", now) }
	refuse := func() {
		t.Helper()
		ask()
		expectBartzChat(t, p, 4, "нет свободного")
		if p.actor.invite != nil || b.actor.invite != nil {
			t.Fatal("invited when not eligible")
		}
	}
	b.actor.here.Store(&presence{level: 46})
	refuse()
	b.actor.here.Store(&presence{level: 40, point: point{x: 1251}})
	refuse()
	b.actor.here.Store(&presence{level: 40})
	b.actor.party.Store(&partyRoster{members: []*participant{x.actor, b.actor}})
	refuse()
	b.actor.party.Store(nil)
	ask()
	if len(p.inbox) != 2 || (<-p.inbox)[0] != 0x39 || p.actor.roster() != nil || p.actor.invite == nil || p.actor.invite.leader != b.actor {
		t.Fatal("expected ordinary invitation awaiting consent")
	}
	expectBartzChat(t, p, 4, "Отправил приглашение")
	refusePending := p.actor.invite
	ask()
	expectBartzChat(t, p, 4, "нет свободного")
	if p.actor.invite != refusePending || p.actor.roster() != nil {
		t.Fatal("replaced a pending invitation")
	}
}

func TestBartzClanTeams(t *testing.T) {
	for _, party := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_PARTY", party)
		w := bartzPartyWorld()
		w.g.server.ID = 1
		members := []*play{memoryMember(1, 5, 40), memoryMember(2, 11, 40), memoryMember(3, 11, 40), memoryMember(4, 16, 40)}
		for _, s := range members {
			s.game, s.worldBot = w.g, true
			s.actor = &participant{id: s.selected.ObjectID, mapBot: true}
			s.actor.here.Store(&presence{level: 40})
			s.joinChat()
		}
		lead, first, mate := members[0], members[1], members[2]
		lead.actor.clan = clanRecord{id: 1, leader: true, name: "Wolf"}
		mate.actor.clan = clanRecord{id: 1, name: "Wolf"}
		form := func(previous []*huntingParty, want *play) {
			t.Helper()
			w.parties = nil
			w.formTeams(point{}, members, previous)
			if len(w.parties) != 2 || !slices.Equal(w.parties[0].members, []*play{lead, want, members[3]}) {
				t.Fatal("wrong role or clan selected", party)
			}
		}
		t.Setenv("L2SOLO_BARTZ_CLAN", "0")
		form(nil, first)
		t.Setenv("L2SOLO_BARTZ_CLAN", "1")
		form(w.parties, first)
		form(nil, mate)
		mate.actor.here.Store(&presence{level: 50})
		form(nil, first)
		mate.actor.here.Store(&presence{level: 40})
		mate.actor.pendingInvite.Store(true)
		form(nil, first)
		mate.actor.pendingInvite.Store(false)
		lead.user = "world1_trio_1"
		first.user = "world1_trio_2"
		members[3].user = "world1_trio_3"
		form(nil, first)
		lead.user, first.user, members[3].user = "", "", ""
		mate.actor.clan = clanRecord{}
		form(nil, first)
	}
}
