package interlude

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"l2solo/internal/gamedata"
)

// Test-only bridge. The game still owns its XML loader. Exercise its real
// batch boundary, including failure when a speed cannot fit its integer field.
func decodeCoreBatch(t *testing.T, rows []gamedata.NPC) ([]npcData, error) {
	t.Helper()
	type list struct {
		Rows []gamedata.NPC `xml:"npc"`
	}
	raw, err := xml.Marshal(list{Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "batch.xml")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var batch struct {
		Rows []npcData `xml:"npc"`
	}
	err = readDataXML(path, &batch)
	return batch.Rows, err
}

func TestNPCFractionalWalk(t *testing.T) {
	const fixture = `<npc id="35060" level="75" type="Folk"><stats><speed><walk ground="36.48"/></speed></stats></npc>`
	var n gamedata.NPC
	if err := xml.Unmarshal([]byte(fixture), &n); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	var restored gamedata.NPC
	if err = json.Unmarshal(raw, &restored); err != nil || restored.Stats.Walk.Speed != 36.48 {
		t.Fatal(err, restored)
	}
	var old npcData
	_, bridgeErr := decodeCoreBatch(t, []gamedata.NPC{restored})
	for _, e := range []error{xml.Unmarshal([]byte(fixture), &old), bridgeErr} {
		var num *strconv.NumError
		if !errors.As(e, &num) || num.Num != "36.48" || !errors.Is(num.Err, strconv.ErrSyntax) {
			t.Fatalf("expected integer parser to reject fractional walk speed: %v", e)
		}
	}
}

func TestNPCGameBatchParity(t *testing.T) {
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
	byID := map[int32]gamedata.NPC{}
	for _, n := range doc.NPCs {
		byID[n.ID] = n
	}
	files, err := filepath.Glob(filepath.Join(root, "data", "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	good, rejected := 0, 0
	for _, file := range files {
		var refs struct {
			Rows []struct {
				ID int32 `xml:"id,attr"`
			} `xml:"npc"`
		}
		if err = readDataXML(file, &refs); err != nil {
			t.Fatal(err)
		}
		input := make([]gamedata.NPC, len(refs.Rows))
		for j, r := range refs.Rows {
			n, ok := byID[r.ID]
			if !ok {
				t.Fatal(r.ID)
			}
			input[j] = n
			delete(byID, r.ID)
		}
		var legacy struct {
			Rows []npcData `xml:"npc"`
		}
		before := readDataXML(file, &legacy)
		got, after := decodeCoreBatch(t, input)
		if before != nil || after != nil {
			var a, b *strconv.NumError
			if filepath.Base(file) != "35000-35099.xml" || !errors.As(before, &a) || !errors.As(after, &b) || a.Num != "36.48" || b.Num != a.Num || a.Func != b.Func {
				t.Fatal(file, before, after)
			}
			rejected++
			continue
		}
		if len(got) != len(legacy.Rows) {
			t.Fatal(file)
		}
		for j, v := range legacy.Rows {
			// Keep non-core fields from the legacy record for this comparison.
			next := got[j]
			next.Reward, next.Groups, next.Equipment = v.Reward, v.Groups, v.Equipment
			if !reflect.DeepEqual(next, v) {
				t.Fatalf("NPC %d changed", v.ID)
			}
		}
		good++
	}
	if len(byID) != 0 || rejected != 1 || good == 0 {
		t.Fatal(len(byID), good, rejected)
	}
	t.Logf("%d equal batches, %d matching rejection", good, rejected)
}
