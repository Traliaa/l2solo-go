package interlude

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func nearbySpawn(g *Game, at point, id, level int32, name string, aggro bool) *npc {
	n := &npc{id: id, data: &npcData{ID: 20001, Type: "Monster", Level: level, Name: name}, point: at}
	n.data.Reward.XP = 10
	n.data.AI.Aggressive = aggro
	k := cellID(at)
	g.npcs[k] = append(g.npcs[k], n)
	return n
}

func nearbySettings(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_NEARBY", "1")
}

func nearbyFixture(g *Game, p presence) {
	g.npcs = cells{}
	g.restart.grid = map[xy]string{{(p.x >> 15) + 20, (p.y >> 15) + 18}: "talking_island_town"}
	nearbySpawn(g, point{p.x + 100, p.y, p.z}, 811001, p.level+4, "Giant", false)
	nearbySpawn(g, point{p.x + 300, p.y, p.z}, 811002, p.level, "Wolf", true)
	nearbySpawn(g, point{p.x + 900, p.y, p.z}, 811003, p.level, "Gremlin", false)
}

func TestBartzNearbyScore(t *testing.T) {
	g := &Game{}
	from := presence{point{2047, 1, -1}, 25}
	for _, tc := range []struct {
		dx, dz, dl int32
		ok         bool
	}{
		{40000, 3800, 3, true}, {-40000, -3800, -3, true}, {40001, 0, 0, false}, {0, -3801, 0, false}, {0, 0, 4, false}, {0, 0, -4, false},
	} {
		g.npcs = cells{}
		nearbySpawn(g, point{from.x + tc.dx, from.y, from.z + tc.dz}, 1, from.level+tc.dl, "Wolf", false)
		if (g.nearbyHunt(from) != nil) != tc.ok {
			t.Fatal(tc)
		}
	}
	g.npcs = cells{}
	n := nearbySpawn(g, point{from.x + 300, from.y, from.z}, 2, 24, "Wolf", true)
	if score, ok := nearbyHuntScore(from, n); !ok || score != 2400 {
		t.Fatal(score)
	}
	other := nearbySpawn(g, point{from.x + 2400, from.y, from.z}, 1, 25, "Gremlin", false)
	if g.nearbyHunt(from) != other {
		t.Fatal("unstable tie across rings")
	}
	other.data.Name = ""
	if !strings.Contains(g.nearbyHuntLine(from), "агры") {
		t.Fatal("no warning")
	}
	n.z = math.MaxInt32
	from.z = math.MinInt32
	if _, ok := nearbyHuntScore(from, n); ok {
		t.Fatal("wrapped height")
	}
}

func TestBartzNearbyExclusions(t *testing.T) {
	g := &Game{}
	p := presence{level: 1}
	for _, edit := range []func(*npc){
		func(n *npc) { n.raid = &raidParty{} }, func(n *npc) { n.castleGuard = true }, func(n *npc) { n.data.Type = "Merchant" },
		func(n *npc) { n.data.Name = " " }, func(n *npc) { n.data.Name = "Wolf\nSecret" }, func(n *npc) { n.data.Name = strings.Repeat("x", 49) },
		func(n *npc) { n.data.Reward.XP = 0 }, func(n *npc) { n.data.Level = 0 }, func(n *npc) { n.fieldOwner = 3 },
	} {
		g.npcs = cells{}
		edit(nearbySpawn(g, point{}, 1, 1, "Wolf", false))
		if got := g.nearbyHuntLine(p); got != "Попробуй мобов 1–2 лвл." {
			t.Fatal(got)
		}
	}
}

func TestBartzNearbyPrivate(t *testing.T) {
	nearbySettings(t)
	b, h, other := bartzChatFixture()
	b.inside = true
	now := time.Now()
	from := presence{point{-71354, 258267, -3104}, 21}
	h.actor.here.Store(&from)
	nearbyFixture(b.game, from)
	q := botQuestion{bot: b.actor, player: h.actor, at: now}
	for _, msg := range []string{"что продаешь", "где качаетесь", "где кач", "где мне качаться потом", "у гк", "пати"} {
		q.text = msg
		if b.bartzNearbyReply(q, h.actor.id, h.actor.name) {
			t.Fatal(msg)
		}
	}
	q.text = "ГДЕ   мне качаться?"
	ask := func() { b.bartzReply(q, h.actor.id, h.actor.name, true) }
	ask()
	expectBartzChat(t, h, 2, "Gremlin, 21 лвл. Район «Говорящий остров»")
	ask()
	if len(h.inbox) != 0 || len(other.inbox) != 0 || b.bartzReplyAfter != now.Add(1500*time.Millisecond) {
		t.Fatal("leak or repeat")
	}
	q.at = b.bartzReplyAfter
	q.text = "Кого мне бить рядом?"
	ask()
	expectBartzChat(t, h, 2, "Gremlin")
}

func TestBartzNearbyRefuses(t *testing.T) {
	for _, kind := range []string{"world", "qa", "local", "public", "group", "off", "chat", "stale", "name", "offline", "bot", "full", "no level", "relog"} {
		t.Run(kind, func(t *testing.T) {
			nearbySettings(t)
			b, h, _ := bartzChatFixture()
			b.inside = true
			h.actor.here.Store(&presence{level: 20})
			q := botQuestion{bot: b.actor, player: h.actor, text: "Где мне качаться?", at: time.Now()}
			sender := h.actor.name
			switch kind {
			case "world":
				b.game.server.ID = 2
			case "qa":
				b.qaPilot = true
			case "local":
				b.localMapBot = true
			case "off":
				t.Setenv("L2SOLO_BARTZ_NEARBY", "")
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "group":
				q.group = &partyRoster{}
			case "stale":
				q.player = &participant{id: h.actor.id}
			case "name":
				sender = "Other"
			case "offline":
				h.actor.here.Store(nil)
			case "bot":
				h.actor.mapBot = true
			case "no level":
				h.actor.here.Store(&presence{})
			case "relog":
				delete(b.game.chat, b.actor)
			case "full":
				for len(h.inbox) < cap(h.inbox) {
					h.inbox <- packet{0}
				}
			}
			count := len(h.inbox)
			b.bartzReply(q, h.actor.id, sender, kind != "public")
			if len(h.inbox) != count || !b.bartzReplyAfter.IsZero() {
				t.Fatal("unexpected reply or cooldown")
			}
		})
	}
}

func testBartzNearbyStorage(t *testing.T, g *Game) {
	t.Helper()
	nearbySettings(t)
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	b := player("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	h := player("observer", "Visitor", false, "")
	defer h.leave()
	from := h.actor.here.Load()
	if from == nil || from.level <= 0 {
		t.Fatal("missing visitor presence")
	}
	nearbyFixture(g, *from)
	ctx := t.Context()
	if err := h.process(ctx, packet{0x38}.text("Где мне качаться?").ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text(fmt.Sprintf("[Бот] Попробуй Gremlin, %d лвл. Район «Говорящий остров».", from.level))
	replies := 0
	for len(h.inbox) > 0 {
		msg := <-h.inbox
		if len(msg) > 0 && msg[0] == 0x39 {
			t.Fatal("invitation")
		}
		if len(msg) >= 9 && msg[0] == 0x4a && le.Uint32(msg[1:]) == uint32(b.actor.id) {
			if !bytes.Equal(msg, want) {
				t.Fatal("unexpected bot message")
			}
			replies++
		}
	}
	if replies != 1 {
		t.Fatal("private advice count", replies)
	}
	for _, s := range []*play{b, h} {
		var at point
		var xp int64
		if err := g.db.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z,xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&at.x, &at.y, &at.z, &xp); err != nil {
			t.Fatal(err)
		}
		if at != from.point || position(s.selected) != at || xp != 0 || s.selected.Xp != 0 || s.target != 0 || len(s.move.path) != 0 || s.actor.invite != nil || s.actor.roster() != nil {
			t.Fatal("advice changed game state")
		}
	}
	t.Log("CT0 private nearby advice, no change to position, XP or party")
}
