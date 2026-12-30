package interlude

import (
	"fmt"
	"testing"
)

func TestKnightPathScriptLink(t *testing.T) {
	for _, tc := range []struct {
		npcID, class int32
		name         string
	}{{30327, 18, elfKnightName}, {30329, 31, palusName}} {
		g := &Game{}
		g.report.ElvenPaths, g.report.DarkFighters = true, true
		g.pathPages = map[string]string{fmt.Sprintf("%d-01.htm", tc.npcID): "entry"}
		n := &npc{id: 71, data: &npcData{ID: tc.npcID}}
		s := &play{inside: true, user: "fighter", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &character{OwnerName: "fighter", ObjectID: 1, ClassID: tc.class}}
		s.actor = &participant{id: 1, owner: s.user}
		s.health = 100
		click := func(cmd string) {
			t.Helper()
			if err := s.bypass(packet{}.text(cmd)); err != nil {
				t.Fatal(err)
			}
		}
		choice := "npc_71_Script " + tc.name
		for _, cmd := range []string{"Script", "Script " + tc.name, choice} {
			s.pageSource = n
			s.page = `<a action="bypass -h ` + cmd + `">`
			click(cmd)
			if s.page != "entry" {
				t.Fatal(tc, cmd, s.page)
			}
		}
		menu := `<a action="bypass ` + choice + `">`
		s.page = menu
		s.pageSource = nil
		click(choice)
		if s.page != menu {
			t.Fatal("stale source")
		}
		s.pageSource = n
		s.selected.PosX = 251
		click(choice)
		if s.page != menu {
			t.Fatal("out of range")
		}
		s.selected.PosX = 0
		click("npc_72_Script " + tc.name)
		if s.page != menu {
			t.Fatal("wrong object")
		}
		click(choice)
		if s.page != "entry" {
			t.Fatal("reacquired target", s.page)
		}
		if tc.npcID == 30327 {
			s.journal[226] = 9
			s.page = `<a action="bypass Script">`
			click("Script")
			if !hasBypass(s.page, choice) || !hasBypass(s.page, healerChoice) {
				t.Fatal("Sorius", s.page)
			}
			click(choice)
			if s.page != "entry" || s.journal[226] != 9 {
				t.Fatal("wrong trial")
			}
		}
	}
}
