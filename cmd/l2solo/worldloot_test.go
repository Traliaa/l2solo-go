package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"reflect"
	"testing"
)

func TestWorldLoot(t *testing.T) {
	var file lootFile
	err := xml.Unmarshal([]byte(`<list><npc id="1"><dropLists><drop>
 <group chance="70"><item id="57" min="30" max="42" chance="100"/></group>
 <group chance="25.7011"><item id="57" min="1" max="2" chance="30.9858"/></group>
 <group chance="100"><item id="9" min="1" max="1" chance="200"/></group>
 </drop><spoil><item id="3" min="1" max="2" chance="0.0001"/></spoil></dropLists></npc></list>`), &file)
	if err != nil {
		t.Fatal(err)
	}
	index := lootIndex{}
	if err = index.add("a.xml", file); err != nil {
		t.Fatal(err)
	}
	table := index[lootKey{"a.xml", "1"}]
	rows := table["drop"]
	if len(rows) != 3 || rows[0].Group != 1 || rows[0].Base != "70" || rows[1].Group != 2 || rows[1].Base != "7.9636914438" || rows[2].Base != "" {
		t.Fatal(rows)
	}
	if s := table["spoil"][0]; s.Group != 0 || s.GroupChance != "" || s.Base != "0.0001" {
		t.Fatal(s)
	}
	if err = index.add("a.xml", file); err == nil {
		t.Fatal("duplicate NPC accepted")
	}
	// A stale XML tree must not supply odds to a different catalog row.
	raw := json.RawMessage(`{"total":1,"items":[{"source":"a.xml","code":"1","props":{"drop":[{"id":"7"}],"spoil":[{"id":"3","min":"1","max":"3","chance":"0.0001"}]}}]}`)
	got, err := index.page(raw)
	if err != nil || !json.Valid(got) || bytes.Contains(got, []byte(`"loot"`)) {
		t.Fatal(string(got), err)
	}
}

func TestBaseChance(t *testing.T) {
	for _, tc := range []struct{ group, item, want string }{
		{"0", "100", "0"}, {"100", "100", "100"}, {"", "08", "8"}, {"", "0.001", "0.001"},
		{"0.00001", "0.00001", "0.000000000001"}, {"", "NaN", ""}, {"-1", "1", ""},
		{"100", "148.76", ""}, {"101", "25", ""}, {"50", "", ""},
	} {
		if got := baseChance(tc.group, tc.item); got != tc.want {
			t.Errorf("%q × %q got %q want %q", tc.group, tc.item, got, tc.want)
		}
	}
}

func TestWorldLootPack(t *testing.T) {
	xmlRoot, jsonRoot := os.Getenv("TEST_LOOT_XML"), os.Getenv("TEST_LOOT_JSON")
	if xmlRoot == "" || jsonRoot == "" {
		t.Skip("requires private CT0 XML and JSON packs")
	}
	original, err := loadLoot(xmlRoot)
	if err != nil {
		t.Fatal(err)
	}
	converted, err := loadLoot(jsonRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, converted) {
		t.Fatal("loot tables differ")
	}
	var groups, drops, spoil, unknown int
	for _, table := range original {
		for _, row := range table["drop"] {
			drops++
			if row.Base == "" {
				unknown++
			}
		}
		if rows := table["drop"]; len(rows) > 0 {
			groups += rows[len(rows)-1].Group
		}
		spoil += len(table["spoil"])
	}
	if len(original) != 6519 || groups != 10708 || drops != 34994 || spoil != 4639 || unknown != 4 {
		t.Fatal(len(original), groups, drops, spoil, unknown)
	}
}
