package gamedata

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNPCCore(t *testing.T) {
	var n NPC
	err := xml.Unmarshal([]byte(`<npc id="5" type="Monster" level="3"><race>TEST</race><stats><attack physical="12.25"/><speed><walk ground="36.48"/></speed></stats><ai isAggressive="true"/><collision><radius normal="4.25"/></collision></npc>`), &n)
	if err != nil || n.ID != 5 || n.Name != "" || n.Race != "TEST" || n.Stats.Attack.Power != 12.25 || n.Stats.Walk.Speed != 36.48 || !n.AI.Aggressive || n.Radius.Value != 4.25 {
		t.Fatal(n, err)
	}
}

func TestNPCInvalidBatch(t *testing.T) {
	const row = `<npc id="1" level="2" type="Monster"/>`
	for body, want := range map[string]string{
		row: "incomplete", row + row: "duplicate", `<npc id="1"/>`: "invalid", `<npc id="broken"/>`: "invalid syntax", `<npc>`: "XML syntax",
	} {
		root := t.TempDir()
		dir := filepath.Join(root, "data", "stats", "npcs")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "00000-00099.xml"), []byte("<list>"+body+"</list>"), 0600); err != nil {
			t.Fatal(err)
		}
		if raw, err := ConvertNPCs(root); err == nil || raw != nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q: %v", body, err)
		}
	}
}

func TestNPCCoreSnapshot(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	b, err := ConvertNPCs(root)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "05f7982ac0a10bc80dbba48751922ee3bc0e7e33b242494a3ecb480ad28199e4" {
		t.Fatal("unexpected CT0 NPC core snapshot")
	}
}
