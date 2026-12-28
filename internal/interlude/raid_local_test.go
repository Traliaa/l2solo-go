//go:build localdev

package interlude

import (
	"os"
	"testing"
)

func TestRaidLocalLoad(t *testing.T) {
	root, file := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_CT0_RAID_SQL")
	if root == "" || file == "" {
		t.Skip("requires private CT0 pack and SQL")
	}
	t.Setenv("CT0_LOCAL_RAID_SQL", file)
	for _, id := range []string{"25038", "25001", "25013"} {
		t.Run(id, func(t *testing.T) {
			t.Setenv("CT0_LOCAL_RAID_ID", id)
			p, err := loadGamePack(root, "")
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, n := range p.mobiles {
				if n.raid != nil {
					count++
					if n.raid.boss == n {
						t.Log(n.data.Name, n.hp, len(n.raid.guards))
					}
				}
			}
			if count < 2 {
				t.Fatal("raid missing")
			}
		})
	}
}
