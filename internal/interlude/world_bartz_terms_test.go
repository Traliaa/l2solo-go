package interlude

import (
	"bytes"
	"testing"
	"time"
)

func termsGateFixture(t *testing.T, g *Game, at point, region, name string, id int32) *npc {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_TERMS", "1")
	g.restart.grid = map[xy]string{{(at.x >> 15) + 20, (at.y >> 15) + 18}: region}
	g.restart.towns = map[string][]point{region: {at}}
	g.npcs = cells{}
	n := addRaidGateFixture(g, at)
	n.data.Name = name
	n.data.ID = id
	g.gates[id] = g.gates[30001]
	return n
}

func TestBartzTermsParse(t *testing.T) {
	for msg, want := range map[string]string{
		"Сбор у ГК?": "", "У гейткипера": "", "встреча у тп тут": "",
		"встретимся у ГК в Гиране?": "giran", "го на кач у гк Гирана": "giran",
		"  У  ТП   gludio!": "gludio", "буду у ГК в Глудине": "gludin",
		"жду тебя у гейткипера Адена": "aden", "сбор у ГК Oren": "oren",
		"подходи у тп Хейна": "heine", "го у ГК годдарда": "goddard",
		"встретимся у гк гирана или адена": "?", "у гк на Острове Душ": "?",
	} {
		if got, ok := parseBartzTerms(msg); !ok || got != want {
			t.Fatal(msg, got, ok)
		}
	}
	for _, msg := range []string{"где находится гк", "как найти у гк", "подскажи у тп", "у ГК где стоит", "торг у гк", "у гк продам", "не буду у гк", "сбор у гкк", "жду у тп2", "жду у гейткиперами", "гк", "пати", "отбой у гк", "пошли на кач"} {
		if _, ok := parseBartzTerms(msg); ok {
			t.Fatal(msg)
		}
	}
}

func TestBartzTermsReply(t *testing.T) {
	b, h, other := bartzChatFixture()
	b.inside = true
	at := point{82000, 148600, -3464}
	h.actor.here.Store(&presence{point: at})
	n := termsGateFixture(t, b.game, at, "giran_castle_town", "Clarissa", 30080)
	now := time.Now()
	ask := func(msg, want string) {
		t.Helper()
		q := botQuestion{bot: b.actor, player: h.actor, text: msg, at: now}
		if !b.bartzReply(q, h.actor.id, h.actor.name, true) {
			t.Fatal(msg)
		}
		expectBartzChat(t, h, 2, want)
		b.bartzReply(q, h.actor.id, h.actor.name, true)
		if len(h.inbox) != 0 || len(other.inbox) != 0 || h.actor.invite != nil || b.actor.invite != nil || h.actor.roster() != nil || b.actor.roster() != nil || b.bartzReplyAfter != now.Add(1500*time.Millisecond) {
			t.Fatal("unexpected effect")
		}
		now = b.bartzReplyAfter
	}
	ask("Встретимся у ГК?", "Гиран, ГК Clarissa")
	h.actor.here.Store(&presence{})
	ask("у тп", "Уточни")
	ask("у тп Гирана", "Clarissa")
	ask("у ГК Гирана или Адена", "Уточни")
	ask("у ГК в Адене", "Уточни")
	n.data.Type = "Merchant"
	ask("у гк Гирана", "Уточни")
	n.data.Type = "Teleporter"
	n.data.pages = nil
	ask("у гк Гирана", "Уточни")
	b.game.npcs = nil
	ask("у гк Гирана", "Уточни")
}

func TestBartzTermsPrivate(t *testing.T) {
	for _, kind := range []string{"disabled", "chat", "other world", "qa", "public", "party", "stale", "offline", "bot", "full"} {
		t.Run(kind, func(t *testing.T) {
			b, h, _ := bartzChatFixture()
			b.inside = true
			termsGateFixture(t, b.game, point{x: 100}, "giran_castle_town", "Clarissa", 30080)
			q := botQuestion{bot: b.actor, player: h.actor, text: "у ГК?", at: time.Now()}
			switch kind {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_TERMS", "")
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "other world":
				b.game.server.ID = 2
			case "qa":
				b.qaPilot = true
			case "party":
				q.group = &partyRoster{}
			case "stale":
				q.player = &participant{id: h.actor.id}
			case "offline":
				h.actor.here.Store(nil)
			case "bot":
				h.actor.mapBot = true
			case "full":
				for len(h.inbox) < cap(h.inbox) {
					h.inbox <- packet{0}
				}
			}
			count := len(h.inbox)
			b.bartzReply(q, h.actor.id, h.actor.name, kind != "public")
			if len(h.inbox) != count || !b.bartzReplyAfter.IsZero() {
				t.Fatal("leaked reply or consumed cooldown")
			}
		})
	}
}

func testBartzTermsStorage(t *testing.T, g *Game) {
	t.Helper()
	makePlayer := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	b := makePlayer("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	h := makePlayer("observer", "Visitor", false, "")
	defer h.leave()
	start := position(h.selected)
	termsGateFixture(t, g, start, "talking_island_town", "Roxxy", 30006)
	ctx := t.Context()
	if err := h.process(ctx, packet{0x38}.text("Встретимся у ГК?").ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text("[Бот] Место для встречи — Говорящий остров, ГК Roxxy.")
	replies := 0
	for len(h.inbox) > 0 {
		msg := <-h.inbox
		if bytes.Equal(msg, want) {
			replies++
		}
		if len(msg) > 0 && msg[0] == 0x39 {
			t.Fatal("unexpected invitation")
		}
	}
	if replies != 1 {
		t.Fatal("private gate replies", replies)
	}
	for _, s := range []*play{b, h} {
		var pos point
		if err := g.db.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&pos.x, &pos.y, &pos.z); err != nil {
			t.Fatal(err)
		}
		if pos != start || position(s.selected) != start || s.actor.invite != nil || s.actor.roster() != nil || len(s.move.path) != 0 {
			t.Fatal("meeting question changed party or moved character", s.user)
		}
	}
	t.Log("CT0 private gate hint, no invitation or movement")
}
