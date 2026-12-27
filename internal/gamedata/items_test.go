package gamedata

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
)

func TestItemSnapshot(t *testing.T) {
	var batch Batch
	if err := xml.Unmarshal([]byte(`<list><item id="1" type="Weapon" name="test"><set name="price" val="50"/><stats><stat type="power">2.75</stat></stats><conditions msgId="9"><and><player level="5"/></and></conditions><skills><skill id="2" level="3" type="hit" type_chance="60"/></skills></item></list>`), &batch); err != nil {
		t.Fatal(err)
	}
	c := &Catalog{items: batch.Items}
	i, ok := c.Lookup(1)
	if !ok || i.Props()["price"] != "50" || i.StatsMap()["power"] != "2.75" || i.Skills[0].Chance != "60" || i.Conditions[0].Children[0].Children[0].Attrs[0].Value != "5" {
		t.Fatal(i)
	}
	for _, id := range []int32{-1, 0, 2, Count + 1} {
		if _, ok := c.Lookup(id); ok || len(c.Batch(id).Items) > 0 {
			t.Fatal(id)
		}
	}
	t.Setenv("CT0_ITEMS_JSON", "")
	path := filepath.Join(t.TempDir(), "items.json")
	if got, err := Optional(path); err != nil || got != nil {
		t.Fatal("missing default", err)
	}
	t.Setenv("CT0_ITEMS_JSON", path)
	if _, err := Optional(path); err == nil {
		t.Fatal("ignored missing configured snapshot")
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Optional(path); err == nil {
		t.Fatal("accepted corrupt snapshot")
	}
}

func TestRejectDuplicate(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data", "stats", "items")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "00000-00099.xml"), []byte(`<list><item id="1"/><item id="1"/></list>`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Convert(root); err == nil || err.Error() != "misplaced or duplicate item 1" {
		t.Fatal(err)
	}
}
