package interlude

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
)

func TestBartzPlaceDirections(t *testing.T) {
	at := point{12000, -10000, 0}
	for _, tc := range []struct {
		x, y int32
		want string
	}{
		{10, 0, "восточнее"}, {10, 10, "юго-восточнее"}, {0, 10, "южнее"}, {-10, 10, "юго-западнее"},
		{-10, 0, "западнее"}, {-10, -10, "северо-западнее"}, {0, -10, "севернее"}, {10, -10, "северо-восточнее"},
		{100, -41, "восточнее"}, {100, -42, "северо-восточнее"},
	} {
		if got := placeDirection(point{at.x + tc.x, at.y + tc.y, 0}, at); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestBartzPlaceLandmarks(t *testing.T) {
	g := &Game{}
	g.restart.towns = map[string][]point{"giran_castle_town": {{}}, "hf_only": {{x: 2000}}}
	for _, tc := range []struct {
		d      int32
		prefix string
	}{
		{1249, "Ближайший ориентир — Гиран"}, {1250, "Ты чуть восточнее"}, {2499, "Ты чуть восточнее"},
		{2500, "Ты восточнее"}, {5800, "Ты восточнее"}, {5801, "Ты далеко восточнее"}, {19500, "Ты далеко восточнее"},
		{19501, "Не вижу"},
	} {
		if got := g.bartzPlaceLine(presence{point: point{x: tc.d}}); !strings.HasPrefix(got, tc.prefix) {
			t.Fatal(tc, got)
		}
	}
	g.restart.grid = map[xy]string{{20, 18}: "gludio_castle_town"}
	g.restart.towns["aden_town"] = []point{{x: 1000, z: 400}}
	from := presence{point: point{x: 2000}}
	if got := g.bartzPlaceLine(from); !strings.Contains(got, "Гиран") {
		t.Fatal("tie", got)
	}
	g.restart.towns["aden_town"][0].z = 399
	if got := g.bartzPlaceLine(from); !strings.Contains(got, "Аден") {
		t.Fatal("height", got)
	}
	g.restart.towns["aden_town"][0].z = math.MinInt32
	g.restart.towns["giran_castle_town"][0].z = math.MinInt32
	from.z = math.MaxInt32
	if got := g.bartzPlaceLine(from); got != "Ты в районе «Глудио»." {
		t.Fatal("height overflow", got)
	}
	g.restart.towns = nil
	if got := g.bartzPlaceLine(from); got != "Ты в районе «Глудио»." {
		t.Fatal("no points", got)
	}
	g.restart.towns = map[string][]point{"giran_castle_town": {{x: math.MinInt32}}}
	if got := g.bartzPlaceLine(presence{point: point{x: math.MaxInt32}}); !strings.HasPrefix(got, "Не вижу") {
		t.Fatal("plane overflow", got)
	}
}

func placeSettings(t *testing.T, g *Game, from point) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_PLACE", "1")
	t.Setenv("L2SOLO_BARTZ_NEARBY", "")
	g.restart.towns = map[string][]point{
		"talking_island_town": {{from.x - 2000, from.y, from.z}},
		"aden_town":           {{from.x - 900, from.y, from.z + 1000}},
	}
}

const placeExpected = "Ты чуть восточнее ориентира «Говорящий остров»."

func TestBartzPlaceReply(t *testing.T) {
	b, h, other := bartzChatFixture()
	b.inside = true
	from := presence{point{-71354, 258267, -3104}, 21}
	h.actor.here.Store(&from)
	placeSettings(t, b.game, from.point)
	q := botQuestion{bot: b.actor, player: h.actor, at: time.Now()}
	for _, msg := range []string{"где я", "где он находится", "где я нахожусь сейчас", "кого мне бить рядом", "у ГК", "где качаетесь", "сколько стоит", "пати"} {
		q.text = msg
		if b.bartzPlaceReply(q, h.actor.id, h.actor.name) {
			t.Fatal(msg)
		}
	}
	q.text = "ГДЕ Я  нахожусь?"
	ask := func() { b.bartzReply(q, h.actor.id, h.actor.name, true) }
	ask()
	expectBartzChat(t, h, 2, placeExpected)
	ask()
	if len(h.inbox) != 0 || len(other.inbox) != 0 || b.bartzReplyAfter != q.at.Add(1500*time.Millisecond) {
		t.Fatal("leak or repeat")
	}
	q.at = b.bartzReplyAfter
	q.text = "Какой город рядом со мной?"
	ask()
	expectBartzChat(t, h, 2, placeExpected)
}

func TestBartzPlaceRefuses(t *testing.T) {
	for _, kind := range []string{"disabled", "world", "chat", "qa", "dead", "bot", "public", "group", "other", "offline", "moved", "relog", "length"} {
		t.Run(kind, func(t *testing.T) {
			b, h, other := bartzChatFixture()
			b.inside = true
			h.actor.here.Store(&presence{level: 10})
			placeSettings(t, b.game, point{})
			q := botQuestion{bot: b.actor, player: h.actor, at: time.Now(), text: "Где я нахожусь?"}
			switch kind {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_PLACE", "")
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "world":
				b.game.server.ID = 2
			case "qa":
				b.qaPilot = true
			case "dead":
				b.health = 0
			case "bot":
				h.actor.mapBot = true
			case "other":
				q.player = other.actor
			case "group":
				q.group = &partyRoster{}
			case "offline":
				h.actor.here.Store(nil)
			}
			if kind == "moved" || kind == "relog" || kind == "length" {
				b.bartzMapReply(q, h.actor.id, h.actor.name, func(presence) string {
					switch kind {
					case "moved":
						h.actor.here.Store(&presence{point: point{x: 1000}, level: 10})
					case "relog":
						delete(b.game.chat, h.actor)
					case "length":
						return strings.Repeat("x", 100)
					}
					return "stale"
				})
			} else {
				b.bartzReply(q, h.actor.id, h.actor.name, kind != "public")
			}
			if len(h.inbox) != 0 || !b.bartzReplyAfter.IsZero() {
				t.Fatal("leaked reply or cooldown")
			}
		})
	}
}

func testBartzPlaceStorage(t *testing.T, g *Game) {
	t.Helper()
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	b := player("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	h := player("observer", "Visitor", false, "")
	defer h.leave()
	from := position(h.selected)
	placeSettings(t, g, from)
	ctx := t.Context()
	if err := h.process(ctx, packet{0x38}.text("Где я нахожусь?").ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text("[Бот] " + placeExpected)
	replies := 0
	for len(h.inbox) > 0 {
		msg := <-h.inbox
		if len(msg) > 0 && msg[0] == 0x39 {
			t.Fatal("invitation")
		}
		if len(msg) >= 9 && msg[0] == 0x4a && le.Uint32(msg[1:]) == uint32(b.actor.id) {
			if !bytes.Equal(msg, want) {
				t.Fatal("wrong location message")
			}
			replies++
		}
	}
	if replies != 1 {
		t.Fatal("private place reply count", replies)
	}
	for _, s := range []*play{b, h} {
		var at point
		var items int64
		if err := g.db.QueryRowContext(ctx, `SELECT c.pos_x,c.pos_y,c.pos_z,
 (SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=c.object_id AND item_id=1419)
 FROM interlude_characters c WHERE c.object_id=$1`, s.actor.id).Scan(&at.x, &at.y, &at.z, &items); err != nil {
			t.Fatal(err)
		}
		if at != from || position(s.selected) != at || items != 1 || s.count(1419) != 1 || s.target != 0 || len(s.move.path) != 0 || s.actor.invite != nil || s.actor.roster() != nil {
			t.Fatal("map question changed game state")
		}
	}
	t.Log("CT0 private compass answer, no movement, invitation or spending")
}
