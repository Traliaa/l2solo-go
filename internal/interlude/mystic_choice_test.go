package interlude

import (
	"fmt"
	"testing"

	"l2solo/internal/storage"
)

func TestMysticScriptLinks(t *testing.T) {
	for _, tc := range []struct {
		quest, parent, start, proof, master int32
		name, script, choice, low, missing  string
	}{
		{405, 10, 30022, 1201, 30037, clericQuest, levianScript, "15", "22", "25"},
		{408, 25, 30414, 1230, 30070, mageName, levianScript, "26", "26", "29"},
		{409, 25, 30293, 1235, 30289, oracleName, levianScript, "29", "30", "33"},
		{412, 38, 30421, 1261, 30290, darkWizardName, darkScript, "2", "24", "25"},
		{413, 38, 30330, 1270, 30297, shillienName, darkScript, "3", "28", "29"},
		{416, 49, 30585, 1631, 30500, shamanName, orcScript, "50", "19", "21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			curve := &experienceData{Max: 21, ToLevel: make([]int64, 21)}
			base := template{class: tc.parent, curve: curve, mods: &statMods{}, gains: map[int]levelGain{}}
			for i := 2; i <= 20; i++ {
				curve.ToLevel[i] = int64(i)
				base.gains[i] = levelGain{}
			}
			g := &Game{}
			g.classes = roster{tc.parent: base}
			g.report.ElvenMystics, g.report.DarkFighters, g.report.DarkMystics = true, true, true
			g.report.OrcPaths, g.report.ShamanScavenger, g.report.ClericQuest = true, true, true
			entry := fmt.Sprintf("%d-01.htm", tc.start)
			g.pathPages = map[string]string{entry: "start"}
			g.darkMysticPages = map[string]string{entry: "start"}
			g.orcPages = map[int32]map[string]string{416: {entry: "start", "30585-07.htm": "resume"}}
			g.clericPages = map[string]string{"30022-01": "start"}
			n := &npc{id: 71, data: &npcData{ID: tc.start}}
			s := &play{inside: true, user: "m", game: g, stream: &stream{Conn: &packetSink{}}, target: n.id, visible: map[int32]*npc{n.id: n}, selected: &character{OwnerName: "m", ObjectID: 1, ClassID: tc.parent, Xp: 19}, life: life{actor: &participant{id: 1, owner: "m"}}}
			s.health = 100
			click := func(cmd, want string) {
				t.Helper()
				before := s.journal
				if err := s.bypass(packet{}.text(cmd)); err != nil || s.page != want || s.journal != before || s.selected.ClassID != tc.parent || s.count(8869) != 0 {
					t.Fatal(cmd, err, s.page, s.journal[tc.quest])
				}
			}
			link := func(cmd string) string { return `<a action="bypass -h ` + cmd + `">` }
			choice := "npc_71_Script " + tc.name
			s.page = link(choice)
			click(choice, s.page)
			s.pageSource = n
			s.selected.PosX = 251
			click(choice, s.page)
			s.selected.PosX = 0
			wrong := "npc_72_Script " + tc.name
			s.page = link(wrong)
			click(wrong, s.page)
			s.page = link(choice)
			n.data.ID = 31361
			click(choice, s.page)
			n.data.ID = tc.start
			for _, cmd := range []string{"Script", "Script " + tc.name, choice} {
				s.page = link(cmd)
				click(cmd, "start")
				s.page = "closed"
				click(cmd, "closed")
			}
			if tc.quest == 408 {
				s.journal[2], s.journal[408] = 4, 1
				n.data.ID = 30157
				g.pathPages["30157-01.htm"] = "ruby"
				s.bags = map[int32]bag{1: {
					{InterludeItem: storage.InterludeItem{ItemID: 1218, Quantity: 1, EquippedSlot: -1}},
					{InterludeItem: storage.InterludeItem{ItemID: 1229, Quantity: 1, EquippedSlot: -1}},
				}}
				s.page = link("Script")
				click("Script", greenisMenu)
				click(mageScript+"ruby", "ruby")
				s.page = link(choice)
				click(choice, "ruby")
				s.journal[2], s.journal[408] = 0, 0
			}
			if tc.quest == 416 {
				s.journal[4], s.journal[416] = 1, 1
				s.page = link("Script")
				gift := "npc_71_Script " + paagrio
				if err := s.bypass(packet{}.text("Script")); err != nil || !hasBypass(s.page, choice) || !hasBypass(s.page, gift) {
					t.Fatal("Tataru", err, s.page)
				}
				menu := s.page
				click("Script", menu)
				click(choice, "resume")
				g.stories = stories{"30578-00": "root", "30585-02": "already given"}
				s.bags = map[int32]bag{1: {{InterludeItem: storage.InterludeItem{ItemID: 1542, Quantity: 1, EquippedSlot: -1}}}}
				s.page = link("Script")
				click("Script", menu)
				click(gift, "already given")
				s.journal[4], s.journal[416] = 0, 0
			}
			n.data.ID, n.data.Type = tc.master, "VillageMasterPriest"
			ext := ".htm"
			if tc.script == darkScript {
				ext = ".html"
			}
			pages := map[string]string{fmt.Sprintf("%d-%s%s", tc.master, tc.low, ext): "low", fmt.Sprintf("%d-%s%s", tc.master, tc.missing, ext): "missing"}
			switch tc.parent {
			case 10:
				g.levian = map[int]string{22: "low", 25: "missing"}
			case 25:
				g.mageMasters = map[int32]map[string]string{tc.master: pages}
			case 38:
				g.darkMasters = map[int32]map[string]string{tc.master: pages}
			case 49:
				g.orcMasters = map[int32]map[string]string{tc.master: pages}
			}
			cmd := tc.script + " " + tc.choice
			s.bags = map[int32]bag{1: {{InterludeItem: storage.InterludeItem{ItemID: tc.proof, Quantity: 1, EquippedSlot: -1}}}}
			s.page = link(cmd)
			click(cmd, "low")
			if s.count(tc.proof) != 1 {
				t.Fatal("early debit")
			}
			s.selected.Xp = 20
			s.bags[1] = nil
			s.page = link(cmd)
			click(cmd, "missing")
		})
	}
}

func TestMysticProofReplay(t *testing.T) {
	for _, tc := range []struct {
		q, parent, proof int32
		ready            fighterState
		finish           pathEvent
	}{
		{408, 25, 1230, fighterState{stage: 1, items: pathItems{2: 1, 3: 1, 8: 1, 9: 1}}, pathEvent{npc: 30414, cmd: "Script"}},
		{409, 25, 1235, fighterState{stage: 7, items: pathItems{0: 1, 1: 1, 2: 1, 3: 1}}, pathEvent{npc: 30293, cmd: "Script"}},
		{412, 38, 1261, fighterState{stage: 1, items: pathItems{0: 1, 1: 1, 2: 1, 3: 1}}, pathEvent{npc: 30421, cmd: "Script"}},
		{413, 38, 1270, fighterState{stage: 7, items: pathItems{3: 1, 7: 1}}, pathEvent{npc: 30330, cmd: "Script"}},
		{416, 49, 1631, fighterState{stage: 11, items: pathItems{14: 1}}, pathEvent{npc: 30502, cmd: shamanScript + "30502-07.htm"}},
		{416, 49, 1631, fighterState{stage: 21}, pathEvent{npc: 31979, cmd: "Script"}},
	} {
		done, _ := tc.ready.advance(tc.q, tc.finish, tc.parent, 19)
		ids := elvenItems[tc.q]
		var want fighterState
		want.items[len(ids)-1] = 1
		if done != want || ids[len(ids)-1] != tc.proof {
			t.Fatal(tc.q, done)
		}
		if replay, _ := done.advance(tc.q, tc.finish, tc.parent, 19); replay != done {
			t.Fatal(tc.q, "repeated reward")
		}
	}
	ready := clericState{stage: 6}
	ready.items[orderTwo], ready.items[lionelCovenant] = 1, 1
	done, _ := ready.advance(30022, "Script", 10, 19)
	if done.stage != 0 || done.items[fate] != 1 {
		t.Fatal(done)
	}
	if replay, _ := done.advance(30022, "Script", 10, 19); replay != done {
		t.Fatal("repeated Cleric reward")
	}
}
