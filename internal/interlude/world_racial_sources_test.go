package interlude

import (
	"os"
	"path/filepath"
	"testing"

	pr "l2solo/internal/interlude/profession"
)

// Read only. Check the actual server import, without constructing quest
// dialogue, granting marks, or touching a live character.
func TestWorldPartyProfessionSources(t *testing.T) {
	root := os.Getenv("TEST_TRIO_PACK")
	if root == "" {
		t.Skip("requires an authorized CT0 pack and profession scripts")
	}
	pack, err := loadGamePack(root, filepath.Join(root, "data/geodata"))
	if err != nil {
		t.Fatal(err)
	}
	g := &Game{gamePack: pack}
	var m courseMap
	m.index(g)
	if !pack.report.WizardQuest || !pack.report.ElvenPaths || !pack.report.DarkFighters || !pack.report.OrcPaths || !pack.report.Artisan {
		t.Error("missing first profession paths 404/406/410/414/418")
	}
	for _, class := range []int32{11, 19, 32, 45, 56} {
		target := secondChoices[class]
		if g.classes[class].class != class || g.classes[target].class != target || len(m.teachers[class]) == 0 {
			t.Errorf("%d -> %d missing class or trainer", class, target)
		}
		if class == 56 {
			if !pack.report.Warsmith || pack.dwarves == nil {
				t.Error("missing dwarf quests 216, 221, 231")
			}
			for _, npc := range []int32{30103, 30104, 30531} {
				if len(m.byID[npc]) == 0 {
					t.Errorf("dwarf quest starter %d missing", npc)
				}
			}
			for recipe, item := range map[int32]int32{315: 3139, 314: 3030} {
				r := pack.recipes[recipe]
				if r.Output.ID != item || r.Output.Count <= 0 || len(r.Materials) == 0 {
					t.Errorf("invalid recipe %d for item %d", recipe, item)
					continue
				}
				t.Log("dwarf recipe", recipe, "output", r.Output, "scroll", r.Scroll, "materials", r.Materials)
			}
			for _, id := range []int32{57, 1867} {
				if len(m.drops[id]) == 0 {
					t.Errorf("no ordinary drop for dwarf material %d", id)
				}
			}
			continue
		}
		for _, r := range pr.Routes(int(class)) {
			if r.Class != int(target) {
				continue
			}
			for i, q := range r.Quests {
				mark := r.Proofs()[i]
				if pack.careers == nil || pack.careers.rules[q] == nil {
					t.Errorf("class %d quest %d missing rules for mark %d", class, q, mark)
					continue
				}
				rule := pack.careers.rules[q]
				if _, ok := pack.defs[int32(mark)]; !ok || len(pack.careers.pages[rule.Script]) == 0 || len(rule.AddStartNpc) != 1 || len(m.byID[int32(rule.AddStartNpc[0])]) == 0 {
					t.Errorf("class %d quest %d missing mark %d, dialogue or starter %v", class, q, mark, rule.AddStartNpc)
				}
				t.Log("class", class, "quest", q, "proof", mark, "start", rule.AddStartNpc, "kill", rule.AddKillId, "registered items", rule.RegisterQuestItems)
			}
		}
	}
}
