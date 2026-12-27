package interlude

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"l2solo/internal/gamedata"
)

// Exercise the existing parser without wiring the new catalog into the game.
func TestNPCCoreCompatibility(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	raw, err := gamedata.ConvertNPCs(root)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		NPCs []gamedata.NPC `json:"npcs"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	index := map[int32]gamedata.NPC{}
	for _, v := range doc.NPCs {
		index[v.ID] = v
	}
	files, err := filepath.Glob(filepath.Join(root, "data", "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	checked, exceptions := 0, 0
	for _, path := range files {
		var batch struct {
			Rows []struct {
				ID  int32  `xml:"id,attr"`
				Raw string `xml:",innerxml"`
			} `xml:"npc"`
		}
		if err := readDataXML(path, &batch); err != nil {
			t.Fatal(err)
		}
		for _, r := range batch.Rows {
			v, ok := index[r.ID]
			if !ok {
				t.Fatal(r.ID)
			}
			delete(index, r.ID)
			var old npcData
			err := xml.Unmarshal([]byte("<npc>"+r.Raw+"</npc>"), &old)
			if r.ID == 35060 && err != nil && strings.Contains(err.Error(), "36.48") && v.Stats.Walk.Speed == 36.48 {
				exceptions++
				continue
			}
			if err != nil {
				t.Fatalf("%d: %v", r.ID, err)
			}
			a, b := old.Stats, v.Stats
			if a.Str != b.Str || a.Dex != b.Dex || a.Con != b.Con || a.Men != b.Men ||
				a.HP.Value != b.HP.Value || a.HP.Regen != b.HP.Regen ||
				a.Attack.Speed != b.Attack.Speed || a.Attack.Power != b.Attack.Power || a.Attack.Spread != b.Attack.Spread ||
				a.Attack.Critical != b.Attack.Critical || a.Attack.Hit != b.Attack.Hit || a.Attack.Reach != b.Attack.Reach ||
				a.Defence.Physical != b.Defence.Physical || a.Defence.Magic != b.Defence.Magic ||
				float64(a.Run.Speed) != b.Run.Speed || float64(a.Walk.Speed) != b.Walk.Speed ||
				old.AI.Aggressive != v.AI.Aggressive || old.Radius.Value != v.Radius.Value || old.Height.Value != v.Height.Value {
				t.Fatalf("combat fields changed for %d", r.ID)
			}
			checked++
		}
	}
	if len(index) > 0 || checked+exceptions != gamedata.NPCCount {
		t.Fatal("unmatched NPCs")
	}
	t.Logf("%d compatible, %d fractional speed exceptions", checked, exceptions)
}
