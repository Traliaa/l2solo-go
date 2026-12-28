package interlude

import (
	"os"
	"testing"
	"time"

	"l2solo/internal/gamedata"
)

func TestBowCostAndReuse(t *testing.T) {
	b := bowStats{mp: 7, chance: 47, reduced: 1, reuse: 1500}
	for _, tc := range []struct{ draw, want int32 }{{0, 1}, {46, 1}, {47, 7}, {99, 7}} {
		got := b.cost(func(bound int32) int32 {
			if bound != 100 {
				t.Fatal(bound)
			}
			return tc.draw
		})
		if got != tc.want {
			t.Fatalf("draw %d got %d", tc.draw, got)
		}
	}
	b.reduced = 0
	if b.cost(func(int32) int32 { t.Fatal("unexpected draw"); return 0 }) != 7 {
		t.Fatal("normal cost")
	}
	if got := b.cycle(500); got != 1999*time.Millisecond {
		t.Fatal(got)
	}
	if got := b.cycle(333); got != 3001*time.Millisecond {
		t.Fatal(got)
	}
}

func TestBowStatsFromPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	var p gamePack
	for id, want := range map[int32]bowStats{
		14:   {mp: 1, reuse: 1500},
		4818: {mp: 7, chance: 47, reduced: 1, reuse: 1500},
	} {
		item, err := p.readItem(root, id)
		if err != nil || !item.bow || item.archery != want {
			t.Fatalf("item %d %+v %v", id, item.archery, err)
		}
	}
}

func TestBowInvalidCost(t *testing.T) {
	for _, v := range []gamedata.Set{
		{Key: "mp_consume", Value: "-1"}, {Key: "reduced_mp_consume", Value: "101,1"},
		{Key: "reduced_mp_consume", Value: "30,-1"}, {Key: "reduced_mp_consume", Value: "bad"},
		{Key: "reuse_delay", Value: "-1500"},
	} {
		items := itemBatch{Items: []gamedata.Item{{ID: 1, Type: "Weapon", Sets: []gamedata.Set{{Key: "weapon_type", Value: "BOW"}, v}}}}
		if _, err := items.lookup("", 1); err == nil {
			t.Fatal(v)
		}
	}
}

func TestBowCatalogCosts(t *testing.T) {
	path := os.Getenv("CT0_ITEMS_JSON")
	if path == "" {
		t.Skip("requires private CT0 items")
	}
	catalog, err := gamedata.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p := gamePack{catalog: catalog}
	count, reduced := 0, 0
	for id := int32(1); id <= gamedata.Count; id++ {
		item, ok := catalog.Lookup(id)
		if !ok || item.Type != "Weapon" || item.Props()["weapon_type"] != "BOW" {
			continue
		}
		def, err := p.readItem("", id)
		if err != nil || !def.bow || def.archery.mp <= 0 || def.archery.reuse <= 0 {
			t.Fatalf("bow %d stats %+v err %v", id, def.archery, err)
		}
		count++
		if def.archery.reduced > 0 && def.archery.chance > 0 {
			reduced++
		}
	}
	if count != 93 || reduced != 6 {
		t.Fatalf("bows %d with reduced cost %d", count, reduced)
	}
}
