package interlude

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestBartzClanStatusCounts(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		grouped, trading, free int
	}{
		{"idle", 0, 0, 1}, {"party", 1, 0, 0}, {"store", 0, 1, 0}, {"workshop", 0, 1, 0}, {"trade", 0, 1, 0}, {"party store", 1, 1, 0},
		{"dead", 0, 0, 0}, {"walking", 0, 0, 0}, {"combat", 0, 0, 0}, {"attack", 0, 0, 0}, {"invite", 0, 0, 0}, {"match", 0, 0, 0}, {"room", 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, p, _ := bartzClanFixture(t)
			a := b.actor
			v := &peerView{}
			now := time.Now()
			switch tc.name {
			case "party":
				a.party.Store(&partyRoster{members: []*participant{a}})
			case "store":
				v.store = &privateStore{}
			case "workshop":
				v.shop = &workshop{}
			case "trade":
				a.deal = &tradeEnd{}
			case "party store":
				a.party.Store(&partyRoster{members: []*participant{a}})
				v.store = &privateStore{}
			case "dead":
				v.dead = true
			case "walking":
				v.moving = true
			case "combat":
				v.monsterTarget = &npc{}
			case "attack":
				a.offenseUntil.Store(now.Add(time.Second).UnixNano())
			case "invite":
				a.pendingInvite.Store(true)
			case "match":
				a.match.Store(&matchSeat{})
			case "room":
				a.inRoom.Store(true)
			}
			var c bartzClanStatus
			if !c.observe(a, v, now) || !c.observe(p.actor, p.actor.view.Load(), now) {
				t.Fatal("missing participant")
			}
			if c.observe(&participant{id: a.id, mapBot: true, worldHunter: true}, v, now) || c.observe(&participant{id: 101}, nil, now) {
				t.Fatal("duplicate or missing view")
			}
			if c.bots != 1 || c.grouped != tc.grouped || c.trading != tc.trading || c.free != tc.free {
				t.Fatal(c)
			}
		})
	}
}

func TestBartzClanStatusChannel(t *testing.T) {
	b, p, x := bartzClanFixture(t)
	t.Setenv(clanStatusFlag, "")
	now := time.Now()
	ask := func() { clanAsk(t, p, "статус клана?", now) }
	ask()
	if len(p.inbox) != 0 {
		t.Fatal("disabled")
	}
	t.Setenv(clanStatusFlag, "1")
	p.game.server.ID = 2
	ask()
	p.game.server.ID = 1
	clanAsk(t, x, "статус клана", now)
	if len(p.inbox)+len(x.inbox) != 0 {
		t.Fatal("other world or clan")
	}
	x.actor.clan = p.actor.clan
	x.actor.worldHunter, x.actor.mapBot = true, true
	x.actor.view.Store(&peerView{peerLook: peerLook{store: &privateStore{}}})
	p.actor.here.Store(&presence{level: 1, point: point{x: 35000}})
	clanAsk(t, p, "Alden, СТАТУС КЛАНА!", now)
	expectBartzChat(t, p, 4, "В сети 3. Ботов 2, из них в группах 0, торгуют 1, свободны 1.")
	now = now.Add(3 * time.Second)
	ask()
	if p.actor.invite != nil || len(p.inbox)+len(b.inbox)+len(x.inbox) != 0 {
		t.Fatal("invitation, spam or leak")
	}
	now = now.Add(8 * time.Second)
	x.actor.here.Store(nil)
	ask()
	expectBartzChat(t, p, 4, "В сети 2. Ботов 1, из них в группах 0, торгуют 0, свободны 1.")
	x.actor.here.Store(&presence{level: 40})
	x.actor.clan = clanRecord{id: 4, name: "Elsewhere"}
	now = now.Add(11 * time.Second)
	ask()
	expectBartzChat(t, p, 4, "В сети 2. Ботов 1")
	p.actor.clan = clanRecord{}
	now = now.Add(11 * time.Second)
	ask()
	if len(p.inbox) != 0 {
		t.Fatal("former member")
	}
}

func TestBartzClanStatusMessage(t *testing.T) {
	c := bartzClanStatus{bots: 3000, grouped: 2000, trading: 1000, free: 1000}
	line := "[Бот] " + c.line(5000)
	if utf8.RuneCountInString(line) > 105 || strings.Contains(line, "осаде") || strings.Contains(line, "приказу") {
		t.Fatal(line)
	}
	if bartzClanTopic("статус клана?") != "status" || bartzClanTopic("кто онлайн") != "online" || bartzClanTopic("кто на сбор") != "availability" {
		t.Fatal("topic collision")
	}
}

// The CLAN_GROWTH fixture has one bot leader in a hunting trio and
// one human clan member. Its other two hunters do not belong to the clan.
func testClanStatusStorage(t *testing.T, lead, guest *play, now time.Time) {
	t.Helper()
	t.Setenv(clanStatusFlag, "1")
	rows, err := lead.game.q.ClanRoster(t.Context(), lead.actor.id)
	if err != nil || len(rows) != 2 || rows[0].ObjectID != lead.actor.id || rows[1].ObjectID != guest.actor.id {
		t.Fatal("status roster", rows, err)
	}
	before := guest.actor.invite
	prior := guest.writes
	guest.writes = &pulseWrites{at: now.Add(2 * time.Minute)}
	err = guest.process(t.Context(), packet{0x38}.text("статус клана?").ints(4))
	guest.writes = prior
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*play{guest, lead} {
		if err := s.socialTick(); err != nil {
			t.Fatal(err)
		}
	}
	msg := packet{0x4a}.ints(lead.actor.id, 4).text(lead.actor.name).text("[Бот] В сети 2. Ботов 1, из них в группах 1, торгуют 0, свободны 0.")
	if bytes.Count(guest.Conn.(*packetSink).buf.Bytes(), msg) != 1 || bytes.Contains(lead.Conn.(*packetSink).buf.Bytes(), msg) || guest.actor.invite != before {
		t.Fatal("expected one private clan activity reply without invitation")
	}
	t.Log("verified clan status against PostgreSQL membership and live hunting party")
}
