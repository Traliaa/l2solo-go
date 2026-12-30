package interlude

import (
	"fmt"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestProfessionAndVillageScriptChoices(t *testing.T) {
	check := func(id, quest int32, name string) {
		t.Helper()
		g := &Game{}
		g.pathPages = map[string]string{}
		g.report.OrcPaths, g.report.Artisan = true, true
		g.orcPages = map[int32]map[string]string{414: {"30570-01.htm": "entry"}, 418: {"30527-01.htm": "entry"}}
		g.report.ElvenPaths, g.report.DarkFighters, g.report.ShamanScavenger = true, true, true
		entry := fmt.Sprintf("%d-01.htm", id)
		g.pathPages[entry] = "entry"
		if quest == 415 || quest == 417 {
			g.orcPages[quest] = map[string]string{entry: "entry"}
		}
		n := &npc{id: 71, data: &npcData{ID: id, Type: "Folk"}}
		s := &play{inside: true, user: "qa", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &character{OwnerName: "qa", ObjectID: 1}, life: life{actor: &participant{id: 1, owner: "qa"}}}
		s.health = 100
		if quest == 402 {
			s.knight = &route402{source: n, pages: map[string]string{"30417-01.htm": "entry"}}
			s.knight.j.Owner, s.knight.j.Character = "qa", 1
		}
		if quest < 400 {
			g.darkPages = darkPages{quest: {}}
			g.stories = stories{"alreadycompleted": "entry"}
			s.journal[quest] = -1
		}
		before := s.journal
		click := func(cmd, want string) {
			t.Helper()
			if err := s.bypass(packet{}.text(cmd)); err != nil || s.page != want || s.journal != before {
				t.Fatalf("%d %q: %q, %v", id, cmd, s.page, err)
			}
		}
		choice := "npc_71_Script " + name
		menu := `<a action="bypass -h ` + choice + `">`
		s.page = menu
		click(choice, menu)
		s.pageSource = n
		s.selected.PosX = 251
		click(choice, menu)
		s.selected.PosX = 0
		click("Script "+name, menu)
		s.selected.OwnerName = "other"
		click(choice, menu)
		s.selected.OwnerName = s.user
		wrong := "npc_72_Script " + name
		s.page = `<a action="bypass ` + wrong + `">`
		click(wrong, s.page)
		for _, cmd := range []string{"Script", "Script " + name, choice} {
			s.page = `<a action="bypass -h ` + cmd + `">`
			click(cmd, "entry")
			s.page = "next"
			click(cmd, "next")
		}
	}
	check(30010, 401, warriorName)
	check(30379, 403, rogueName)
	check(30328, 407, elfScoutName)
	check(30416, 411, assassinName)
	check(30587, 415, monkName)
	check(30524, 417, scavengerName)
	check(30417, 402, knightName)
	check(30570, 414, raiderName)
	check(30527, 418, artisanName)
	for id, d := range darkVillage {
		check(d.start, id, d.name)
	}
}

func TestDarkRepeatScriptChoice(t *testing.T) {
	for _, q := range darkRepeatRoutes() {
		for _, cmd := range []string{"Script", "Script " + q.name, "Script " + q.name + " talk", "npc_71_Script " + q.name} {
			if action, ok := darkQuestAction(cmd, q.name, 71); !ok || action != "talk" {
				t.Fatal(cmd, action)
			}
		}
		for _, cmd := range []string{"npc_72_Script " + q.name, "npc_71_Script " + q.name + " accept", "Script " + knightName} {
			if _, ok := darkQuestAction(cmd, q.name, 71); ok {
				t.Fatal(cmd)
			}
		}
	}
}

func TestSharedFighterCollections(t *testing.T) {
	for _, tc := range []struct {
		id, parent, quest, stage, story int32
		name, collection, resume        string
		items                           []int32
	}{
		{30587, 44, 415, 1, 4, monkName, paagrio, "30587-07.htm", []int32{1546}},
		{30517, 53, 417, 3, 5, scavengerName, minersFavor, "30517-03.htm", []int32{bolterList, boomPowder, 1651}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &Game{}
			g.report.OrcPaths, g.report.ShamanScavenger = true, true
			g.pathPages = map[string]string{}
			g.orcPages = map[int32]map[string]string{tc.quest: {tc.resume: "resume", "30556-02.htm": "Toma"}}
			g.stories = stories{"30578-00": "root", "30585-02": "done", "30554-01": "root", "30517-02": "done"}
			n := &npc{id: 71, data: &npcData{ID: tc.id, Type: "Folk"}}
			s := &play{inside: true, user: "qa", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &character{OwnerName: "qa", ObjectID: 1, ClassID: tc.parent}, life: life{actor: &participant{id: 1, owner: "qa"}}}
			s.pageSource = n
			s.health = 100
			s.journal[tc.story], s.journal[tc.quest] = 1, tc.stage
			s.bags = map[int32]bag{}
			for _, id := range tc.items {
				s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: 1, EquippedSlot: -1}})
			}
			click := func(cmd string) {
				t.Helper()
				before := s.journal
				if err := s.bypass(packet{}.text(cmd)); err != nil || s.journal != before {
					t.Fatal(cmd, err)
				}
			}
			path, story := "npc_71_Script "+tc.name, "npc_71_Script "+tc.collection
			s.page = `<a action="bypass Script">`
			click("Script")
			menu := s.page
			if !hasBypass(menu, path) || !hasBypass(menu, story) {
				t.Fatal(menu)
			}
			click(path)
			if s.page != "resume" {
				t.Fatal(s.page)
			}
			s.page = menu
			click(story)
			if s.page != "done" {
				t.Fatal(s.page)
			}
			if tc.quest == 417 {
				n.data.ID = 30556
				s.journal[417] = 5
				s.page = `<a action="bypass ` + path + `">`
				g.spirits.toma, g.spirits.tomaUntil = &npc{}, time.Now().Add(time.Hour)
				click(path)
				if !hasBypass(s.page, path) {
					t.Fatal("expired Toma accepted")
				}
				g.spirits.toma = n
				click(path)
				if s.page != "Toma" {
					t.Fatal(s.page)
				}
			}
		})
	}
}
