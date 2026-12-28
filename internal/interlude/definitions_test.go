package interlude

import (
	"os"
	"reflect"
	"testing"
)

func TestDefinitionPackParity(t *testing.T) {
	a, b := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_JSON_PACK")
	if a == "" || b == "" {
		t.Skip("requires private XML and JSON packs")
	}
	before, err := loadGamePack(a, "")
	if err != nil {
		t.Fatal(err)
	}
	after, err := loadGamePack(b, "")
	if err != nil {
		t.Fatal(err)
	}
	if before.report.JSONFiles != 0 || after.report.JSONFiles != 1754 {
		t.Fatal(before.report, after.report)
	}
	for name, pair := range map[string][2]any{
		"classes": {before.classes, after.classes}, "progression": {before.experience, after.experience},
		"services": {before.services, after.services}, "items": {before.defs, after.defs},
		"kits": {before.kits, after.kits}, "restart": {before.restart, after.restart},
		"modifiers": {before.mods, after.mods}, "bonuses": {before.bonus, after.bonus},
		"tutorial": {before.tutorial, after.tutorial}, "stories": {before.stories, after.stories},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("changed %s", name)
		}
	}
	// Random positions and headings are generated independently on each load.
	defs := func(p *gamePack) map[int32]*npcData {
		out := map[int32]*npcData{}
		for _, group := range p.npcs {
			for _, n := range group {
				out[n.data.ID] = n.data
			}
		}
		return out
	}
	if !reflect.DeepEqual(defs(&before), defs(&after)) {
		t.Error("active NPC definitions changed")
	}
	t.Logf("JSON report %+v", after.report)
}
