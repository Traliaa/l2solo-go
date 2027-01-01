package interlude

import "testing"

func TestProfessionSharedMenu(t *testing.T) {
	for _, qa := range []bool{false, true} {
		s := &play{game: &Game{}, ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, user: "w1_starter_24", worldBot: true, qaPilot: qa, inside: true}
		s.game.server.ID = 1
		s.game.classes = roster{53: {class: 53, race: 4, hp: 100}}
		s.selected = &character{ClassID: 53, ObjectID: 1, OwnerName: s.user}
		s.enter()
		s.game.report.OrcPaths, s.game.report.Artisan = true, true
		s.game.dwarves = &dwarfPack{talks: map[int32]map[int32]bool{118: {30298: true}}}
		n := &npc{id: 71, data: &npcData{ID: 30298, Type: "Folk"}}
		s.visible = map[int32]*npc{n.id: n}
		s.target = n.id
		for _, stage := range []int32{4, 6} {
			s.journal[418] = stage
			step := racialObjective(418, stage, s.count)
			if err := s.showPage(n, `<a action="bypass Script">Quest</a>`); err != nil {
				t.Fatal(err)
			}
			if s.courseChoice(n, step) {
				t.Fatal("no menu yet")
			}
			ok, err := s.dwarfDialog("Script")
			if err != nil || !ok || step.npc != 30298 || step.choice != artisanScript+"talk" || !s.courseChoice(n, step) || s.journal[418] != stage {
				t.Fatal(qa, stage, step, s.page, err)
			}
			if s.courseChoice(&npc{id: n.id, data: n.data}, step) {
				t.Fatal("stale NPC")
			}
		}
		for _, stage := range []int32{8, 11} {
			step := racialObjective(418, stage, s.count)
			if step.npc != 32052 || step.choice != artisanScript+"talk" {
				t.Fatal(stage, step)
			}
		}
		if step := racialObjective(418, 5, s.count); step.choice != "" || len(step.mobs) != 1 || step.mobs[0] != 20017 {
			t.Fatal(step)
		}
		s.leave()
	}
}
