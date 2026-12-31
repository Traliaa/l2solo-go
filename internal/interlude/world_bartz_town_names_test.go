package interlude

import (
	"bytes"
	"testing"
	"time"
)

func townRouteFixture(t *testing.T, g *Game, at point) *npc {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_TOWN_NAMES", "1")
	t.Setenv("L2SOLO_BARTZ_PLACE", "")
	geo, err := parseRegion(flatMap(int16(at.z)))
	if err != nil {
		t.Fatal(err)
	}
	g.geo = geo
	g.npcs = cells{}
	n := addRaidGateFixture(g, at)
	end := point{at.x - 1000, at.y, at.z}
	g.restart.grid = map[xy]string{{(end.x >> 15) + 20, (end.y >> 15) + 18}: "talking_island_town"}
	g.restart.towns = map[string][]point{"talking_island_town": {end}}
	d := destination{Name: "Talking Island Town", X: end.x, Y: end.y, Z: end.z, Fee: 1000, Item: 57}
	alias := d
	alias.Name = "Talking Island Village"
	g.gates[n.data.ID] = []destination{{Name: "Kamaloka"}, d, alias}
	return n
}

const routeHint = "В меню ближайшего ГК — Говорящий остров."

func TestBartzTownNames(t *testing.T) {
	names := []string{"Giran Castle Town", "Aden Castle Town", "Gludio Castle Town", "Gludin Castle Town", "Dion Castle Town", "Oren Castle Town", "Heine Town", "Hunters Village", "Goddard Town", "Rune Town", "Town of Schuttgart", "Talking Island Town", "Elven Town", "Darkelven Town", "Orc Town", "Dwarven Town"}
	for i, name := range names {
		if got := bartzTownRegion(name); got != gmTowns[i].region {
			t.Fatal(name, got)
		}
	}
	for _, name := range []string{"", "Fantasy Island", "Soul Island", "Kamaloka", "Aerial Cleft", "Giran Habor", "Town of Aden\x00", "Giran Castle Town 2", "<b>Giran</b>"} {
		if got := bartzTownRegion(name); got != "" {
			t.Fatal(name, got)
		}
	}
	if bartzTownRegion(" TOWN  of GLUDIO ") != "gludio_castle_town" {
		t.Fatal("normalization")
	}
}

func TestBartzTownRoutes(t *testing.T) {
	for _, mode := range []string{"valid", "edge", "distance", "type", "menu", "template", "geo", "level", "currency", "fee", "height", "region", "anchor", "danger", "nearest", "tie", "destroyed", "hidden", "dead", "reviving", "owned"} {
		t.Run(mode, func(t *testing.T) {
			g := &Game{}
			from := presence{point{spawnX, spawnY, spawnZ}, 20}
			n := townRouteFixture(t, g, from.point)
			d := g.gates[n.data.ID][1]
			want := noBartzRoutes
			switch mode {
			case "valid":
				want = routeHint
			case "edge":
				n.x = from.x - 250
				d.Min, d.Max = 20, 20
				g.restart.towns["talking_island_town"][0].x += 1600
				want = routeHint
			case "distance":
				n.x = from.x - 251
			case "type":
				n.data.Type = "Merchant"
			case "destroyed":
				n.destroyed.Store(true)
			case "hidden":
				n.forestPeriod = "night"
			case "dead":
				n.maxHP = 200
			case "reviving":
				n.revive = time.Now()
			case "owned":
				n.fieldOwner = 555
			case "menu":
				n.data.pages = nil
			case "template":
				g.gateHTML = ""
			case "geo":
				g.geo = &region{tiles: map[[2]int32]*region{}}
			case "level":
				d.Min = 21
			case "currency":
				d.Item = 1
			case "fee":
				d.Fee = -1
			case "height":
				d.Z += 101
			case "region":
				d.Name = "Town of Gludio"
			case "anchor":
				g.restart.towns["talking_island_town"][0].x += 1601
			case "danger":
				g.damageArea = &damageArea{territory: territory{Min: d.Z - 10, Max: d.Z + 10, Nodes: []xy{{d.X - 20, d.Y - 20}, {d.X + 20, d.Y - 20}, {d.X + 20, d.Y + 20}, {d.X - 20, d.Y + 20}}}}
			case "nearest", "tie":
				other := &npc{id: n.id - 1, point: n.point, data: &npcData{ID: 31000, Type: "Teleporter", pages: n.data.pages}}
				if mode == "nearest" {
					other.x++
				}
				g.gates[other.data.ID] = []destination{{Name: "Unknown"}}
				k := cellID(other.point)
				g.npcs[k] = append(g.npcs[k], other)
			}
			if mode != "valid" {
				g.gates[n.data.ID] = []destination{d}
			}
			if got := g.bartzTownRoutes(from); got != want {
				t.Fatal(got)
			}
		})
	}
}

func TestBartzTownRouteReply(t *testing.T) {
	for _, mode := range []string{"valid", "off", "world", "chat", "qa", "local", "public", "stale", "group", "other", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			b, h, other := bartzChatFixture()
			b.inside = true
			from := presence{point{spawnX, spawnY, spawnZ}, 20}
			h.actor.here.Store(&from)
			townRouteFixture(t, b.game, from.point)
			q := botQuestion{bot: b.actor, player: h.actor, at: time.Now(), text: " Куда   ВЕДЁТ ГК? "}
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_TOWN_NAMES", "")
			case "chat":
				t.Setenv("L2SOLO_BARTZ_CHAT", "")
			case "world":
				b.game.server.ID = 2
			case "qa":
				b.qaPilot = true
			case "local":
				b.localMapBot = true
			case "stale":
				h.actor.here.Store(nil)
			case "group":
				q.group = &partyRoster{}
			case "other":
				q.player = other.actor
			case "unknown":
				q.text = "Куда ведёт ГК, куплю?"
			}
			ask := func() { b.bartzReply(q, h.actor.id, h.actor.name, mode != "public") }
			ask()
			if mode == "valid" {
				expectBartzChat(t, h, 2, routeHint)
				ask()
				if !b.bartzReplyAfter.Equal(q.at.Add(1500 * time.Millisecond)) {
					t.Fatal("cooldown")
				}
			} else if !b.bartzReplyAfter.IsZero() {
				t.Fatal("unwanted cooldown")
			}
			if len(h.inbox) != 0 || len(other.inbox) != 0 {
				t.Fatal("duplicate or leaked reply")
			}
		})
	}
}

func testBartzTownNamesStorage(t *testing.T, g *Game) {
	t.Helper()
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	b := player("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	h := player("observer", "Visitor", false, "")
	defer h.leave()
	at := position(h.selected)
	townRouteFixture(t, g, at)
	if err := h.process(t.Context(), packet{0x38}.text("Маршруты ГК?").ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text("[Бот] " + routeHint)
	count := 0
	for len(h.inbox) > 0 {
		if bytes.Equal(<-h.inbox, want) {
			count++
		}
	}
	if count != 1 {
		t.Fatal("route reply count", count)
	}
	for _, s := range []*play{b, h} {
		var saved point
		var qty int64
		if err := g.db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z,(SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=c.object_id) FROM interlude_characters c WHERE object_id=$1", s.actor.id).Scan(&saved.x, &saved.y, &saved.z, &qty); err != nil {
			t.Fatal(err)
		}
		if saved != at || position(s.selected) != at || qty != 1 || s.count(1419) != 1 || s.target != 0 || len(s.move.path) != 0 || s.actor.invite != nil {
			t.Fatal("unexpected action", s.user)
		}
	}
}
