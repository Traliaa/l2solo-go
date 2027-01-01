package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Exercise the ordinary dialogue packets without issuing a proof, XP or a class.
// The server must show the original refusal for a novice without a token.
func TestOrdinaryFighterMasterCT0(t *testing.T) {
	root := os.Getenv("QA_TUTORIAL_DATA")
	if root == "" {
		t.Skip("requires original CT0 village master pages")
	}
	dir := filepath.Join(root, "data")
	m, err := fighterSteps[0].menu(dir, 30288)
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []int{11, 12, 15, 34, 38} {
		name := fmt.Sprintf("30288-%02d.htm", page)
		b, err := os.ReadFile(filepath.Join(dir, "scripts/village_master", m.script, name))
		if err != nil {
			t.Fatal(err)
		}
		m.pages[name] = string(b)
	}
	for _, tc := range []struct {
		base, target    int32
		option, refusal string
	}{
		{0, 4, "30288-05.htm", "30288-26.htm"},
		{18, 19, "30288-12.htm", "30288-34.htm"},
		{18, 22, "30288-15.htm", "30288-38.htm"},
	} {
		s := &play{ctx: t.Context(), inside: true, user: "w1_starter_4", worldBot: true, game: &Game{}, stream: &stream{Conn: &packetSink{}}}
		s.selected = &character{OwnerName: s.user, ObjectID: 1, ClassID: tc.base}
		g := s.game
		g.server.ID = 1
		g.classes = roster{tc.base: {class: tc.base, hp: 100}}
		g.report.ElvenPaths = true
		g.fighters = map[int32]fighterMenu{30288: m}
		n := &npc{id: 71, data: &npcData{ID: 30288, Type: "VillageMasterFighter"}}
		s.visible = map[int32]*npc{n.id: n}
		s.target = n.id
		s.enter()
		campus := courseMap{byID: map[int32][]*npc{30288: {n}}}
		step := campus.firstFighterChange(g, tc.target)
		if step.npc != 30288 || len(step.commands) != 3 || step.commands[1] != "Script "+m.script+" "+tc.option {
			t.Fatal(tc, step)
		}
		if err := s.talk(n, 0); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range step.commands {
			if !hasBypass(s.page, cmd) || s.pageSource != n {
				t.Fatal("missing link", tc, cmd)
			}
			if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
				t.Fatal(err)
			}
		}
		if s.page != m.pages[tc.refusal] || s.selected.ClassID != tc.base || s.count(8869) != 0 {
			t.Fatal("novice refusal", tc)
		}
		saved := m.pages[tc.option]
		delete(m.pages, tc.option)
		if campus.firstFighterChange(g, tc.target).npc != 0 {
			t.Fatal("missing final command", tc)
		}
		m.pages[tc.option] = saved
		n.data.ID = 30066
		if campus.firstFighterChange(g, tc.target).npc != 0 {
			t.Fatal("wrong master")
		}
		s.leave()
	}
}
