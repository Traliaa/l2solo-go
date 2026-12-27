package interlude

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"l2solo/internal/gamedata"
)

func TestJSONItemParity(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	raw, err := gamedata.Convert(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "items.json")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := gamedata.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := buildGamePack(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	current, err := buildGamePack(root, "", c)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(legacy.defs, current.defs) || !reflect.DeepEqual(legacy.kits, current.kits) || !reflect.DeepEqual(legacy.shops, current.shops) {
		t.Fatal("item definitions, initial equipment or shops changed")
	}
	for id := int32(1); id <= gamedata.Count; id++ {
		if id == 1 || id%100 == 0 {
			old, e := legacy.itemBatch(root, id)
			if e != nil {
				t.Fatal(e)
			}
			next, e := current.itemBatch("", id)
			if e != nil || !reflect.DeepEqual(old, next) {
				t.Fatalf("batch %d: %v", id, e)
			}
		}
	}
	t.Logf("verified %d standard items, %d active definitions, %d kits, %d shops", gamedata.Count, len(current.defs), len(current.kits), len(current.shops))
}
