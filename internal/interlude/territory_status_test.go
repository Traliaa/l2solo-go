package interlude

import (
	"context"
	"strings"
	"testing"
)

const sentryCommand = "npc_73_TerritoryStatus"

func sentryFixture(t *testing.T, id int32) (*play, *npc) {
	t.Helper()
	s, _ := peerPair(t)
	s.ctx = t.Context()
	n := &npc{id: 73, data: &npcData{ID: id, Type: "Guard"}, point: position(s.selected), hp: 100, maxHP: 100}
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	if err := s.showPage(n, `<a action="bypass npc_%objectId%_TerritoryStatus">...</a>`); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s, 15, 37)
	return s, n
}

func TestTerritoryStatus(t *testing.T) {
	for _, tc := range []struct {
		id, castle int32
		name       string
	}{
		{30348, 8, "Руна, королевство Эльмор"},
		{30224, 4, "Орен, королевство Аден"},
		{30355, 4, "Орен, королевство Аден"},
	} {
		s, n := sentryFixture(t, tc.id)
		m := &npc{id: 99, data: &npcData{ID: 30138, Type: "Merchant"}, point: point{12009, 15704, -4554}}
		s.game.npcs = cells{cellID(m.point): {m}}
		s.game.tax = map[int32]int32{m.id: 17}
		want := "Замок не принадлежит ни одному клану."
		lord := territoryLord{}
		if tc.id != 30348 {
			lord = territoryLord{leader: "Hero", clan: "Dark<Clan>"}
			want = "Dark&lt;Clan&gt;"
		}
		calls := 0
		lookup := func(_ context.Context, castle int32) (territoryLord, error) {
			calls++
			if castle != tc.castle {
				t.Fatal(tc, castle)
			}
			return lord, nil
		}
		if err := s.territoryStatus(sentryCommand, lookup); err != nil {
			t.Fatal(err)
		}
		peerPackets(t, s, 15, 37)
		if s.pageSource != n || !hasBypass(s.page, "npc_73_Chat 0") || !strings.Contains(s.page, tc.name) ||
			!strings.Contains(s.page, want) || !strings.Contains(s.page, "17%") || strings.Contains(s.page, "Hero") != (lord.leader != "") {
			t.Fatal(tc, s.page)
		}
		if err := s.territoryStatus(sentryCommand, lookup); err != nil || calls != 1 {
			t.Fatal("replayed bypass", err, calls)
		}
		peerPackets(t, s, 37)
	}
}

func TestTerritoryStatusReject(t *testing.T) {
	for _, mode := range []string{"target", "page", "source", "range", "dead", "type", "id", "forged", "storage"} {
		t.Run(mode, func(t *testing.T) {
			s, n := sentryFixture(t, 30355)
			cmd := sentryCommand
			switch mode {
			case "target":
				s.target++
			case "page":
				s.page = ""
			case "source":
				s.pageSource = &npc{id: n.id}
			case "range":
				n.x += 251
			case "dead":
				n.hp = 0
			case "type":
				n.data.Type = "Merchant"
			case "id":
				n.data.ID = 30140
			case "forged":
				cmd = "npc_74_TerritoryStatus"
				s.page = strings.ReplaceAll(s.page, sentryCommand, cmd)
			}
			called := false
			if err := s.territoryStatus(cmd, func(context.Context, int32) (territoryLord, error) {
				called = true
				return territoryLord{}, context.DeadlineExceeded
			}); err != nil || called != (mode == "storage") {
				t.Fatal(err, called)
			}
			if mode == "storage" {
				peerPackets(t, s, 15, 37)
				if !strings.Contains(s.page, "временно недоступны") || !hasBypass(s.page, "npc_73_Chat 0") {
					t.Fatal(s.page)
				}
			} else {
				peerPackets(t, s, 37)
			}
		})
	}
}

func TestDarkVillageTaxSources(t *testing.T) {
	g := &Game{}
	if _, ok := g.marketTax(&darkMarket); ok {
		t.Fatal("missing rate presented as zero")
	}
	at := point{12009, 15704, -4554}
	g.npcs = cells{cellID(at): {
		{id: 1, data: &npcData{ID: 30137, Type: "Merchant"}},
		{id: 2, data: &npcData{ID: 30138, Type: "Merchant"}},
	}}
	g.tax = map[int32]int32{1: 0, 2: 15}
	if _, ok := g.marketTax(&darkMarket); ok {
		t.Fatal("conflicting rates")
	}
	g.tax[2] = 0
	if rate, ok := g.marketTax(&darkMarket); !ok || rate != 0 {
		t.Fatal("explicit zero", rate, ok)
	}
}

func TestStartingSentryTerritories(t *testing.T) {
	for _, tc := range []struct {
		ids          []int32
		castle, shop int32
		at           point
	}{
		{[]int32{30224, 30355, 30356, 30357}, 4, 30136, point{10823, 18013, -4554}},
		{[]int32{30346, 30347, 30348, 30349}, 8, 30138, point{12009, 15704, -4554}},
		{[]int32{30216, 30217, 30218, 30219, 30220, 30221, 30284, 30285}, 4, 31414, point{45443, 52041, -2792}},
		{[]int32{30430, 30431}, 1, 30147, point{44667, 46896, -2982}},
		{[]int32{30541, 30542, 30543, 30544, 30545, 30546, 30547, 30548}, 9, 30519, point{116268, -177524, -880}},
		{[]int32{30577, 30578, 30579, 30580, 30581, 30582}, 8, 30558, point{-44416, -111486, -216}},
		{[]int32{30583, 30584}, 9, 31424, point{-46397, -112935, -229}},
		{[]int32{30039, 30040, 30041, 30042, 30043, 30044, 30045, 30046}, 2, 30001, point{-86385, 243267, -3717}},
	} {
		for _, id := range tc.ids {
			castle, market := sentryTerritory(id)
			if castle != tc.castle || market == nil || starterCastles[castle] == "" {
				t.Fatal(id, castle)
			}
			g := &Game{}
			g.npcs = cells{cellID(tc.at): {{id: 1, data: &npcData{Type: "Merchant", ID: tc.shop}, point: tc.at}}}
			g.tax = map[int32]int32{1: 19}
			if rate, ok := g.marketTax(market); !ok || rate != 19 {
				t.Fatal(id, rate, ok)
			}
		}
	}
}
func TestOrcTerritorySplitRates(t *testing.T) {
	s, _ := sentryFixture(t, 30578)
	s.game.npcs = cells{
		cellID(orcMarket.centers[0]):    {{id: 1, data: &npcData{ID: 31424, Type: "Merchant"}}},
		cellID(orcOutskirts.centers[0]): {{id: 2, data: &npcData{ID: 30560, Type: "Merchant"}}},
	}
	s.game.tax = map[int32]int32{1: 15, 2: 10}
	if err := s.territoryStatus(sentryCommand, func(context.Context, int32) (territoryLord, error) { return territoryLord{}, nil }); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s, 15, 37)
	if !strings.Contains(s.page, "15%") || !strings.Contains(s.page, "10%") {
		t.Fatal(s.page)
	}
}

func TestEmptyStarterScript(t *testing.T) {
	s, n := sentryFixture(t, 30041)
	s.game.stories = stories{}
	const link = `<a action="bypass -h Script">`
	for _, kind := range []string{"Guard", "Warehouse"} {
		n.data.Type = kind
		s.page = link
		if err := s.bypass(packet{}.text("Script")); err != nil || s.page != darkGuardNoQuest {
			t.Fatal(kind, s.page, err)
		}
		peerPackets(t, s, 15, 37)
		s.pageSource = nil
		s.page = link
		if err := s.bypass(packet{}.text("Script")); err != nil || s.page != link {
			t.Fatal(kind, s.page, err)
		}
		peerPackets(t, s, 37)
		s.pageSource = n
	}
	n.data.Type, n.data.ID = "Guard", nakusin
	s.game.stories["30578-00"] = "wrong race"
	s.page = `<a action="bypass Script">`
	if err := s.bypass(packet{}.text("Script")); err != nil || s.page != "wrong race" {
		t.Fatal(s.page, err)
	}
	peerPackets(t, s, 15, 37)
}
