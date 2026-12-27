package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSpawn404Height(t *testing.T) {
	g, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "zones"), 0700); err != nil {
		t.Fatal(err)
	}
	const doc = `<list enabled="true"><zone type="WaterZone" shape="Cuboid" minZ="50" maxZ="-50"><node X="-98288" Y="229392"/><node X="-98304" Y="229376"/></zone></list>`
	if err := os.WriteFile(filepath.Join(dir, "zones", "water.xml"), []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	water, err := loadSpawnWater(dir)
	if err != nil || len(water) != 1 {
		t.Fatal(water, err)
	}
	for _, tc := range []struct {
		kind       string
		x, z, want int32
	}{
		{"Monster", 0, 50, 50}, {"Monster", 16, 50, 0}, {"Monster", 16, -299, 0}, {"Monster", 16, -300, -300}, {"Folk", 16, 40, 40},
	} {
		n := &npc{point: point{regionX + tc.x, regionY, tc.z}, data: &npcData{Type: tc.kind}}
		if !n.place404(g, water) || n.z != tc.want {
			t.Fatal(tc, n.point, water)
		}
	}
	n := &npc{point: point{regionX, regionY, 75}, data: &npcData{Type: "Monster"}}
	if !n.place404(g, nil) || n.z != 75 {
		t.Fatal("old pack")
	}
	if n.place404(nil, water) {
		t.Fatal("missing geodata")
	}
	b := []byte{1}
	for range 64 {
		b = cell(b, 0, 0)
	}
	blocked, err := parseRegion(append(b, flatMap(0)[3:]...))
	if err != nil || n.place404(blocked, water) {
		t.Fatal("blocked cell", err)
	}
}

func TestQuest404SpawnPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[int32]int{30409: 1, 30410: 1, 30411: 1, 30412: 1, 30413: 1, 20021: 12, 20359: 34, 27030: 6}
	ids := map[int32]bool{}
	far, reachable := 0, 0
	for key, group := range p.npcs {
		for _, n := range group {
			if ids[n.id] || key != cellID(n.point) {
				t.Fatal("duplicate ID or misplaced spawn", n.id)
			}
			ids[n.id] = true
			id := n.data.ID
			if _, ok := counts[id]; !ok {
				continue
			}
			counts[id]--
			h, ok := p.geo.nearest(n.point)
			if !ok || h.mask == 0 || n.hp <= 0 || n.respawn <= 0 {
				t.Fatal(id, n.point, h)
			}
			if absDelta(n.z, h.z) >= 300 {
				far++
			}
			for _, offset := range []xy{{32, 0}, {-32, 0}, {0, 32}, {0, -32}} {
				a := point{n.x + offset.X, n.y + offset.Y, h.z}
				surface, found := p.geo.nearest(a)
				if !found || surface.mask == 0 {
					continue
				}
				a.z = surface.z
				if p.geo.canMoveToTarget(a, n.point, geoPolicy{}) && p.geo.canSeeTarget(a, n.point) {
					reachable++
					break
				}
			}
			if n.monster() {
				if id == 27030 {
					bad := *n.data
					bad.ID = 20359
					if bad.validMonster() {
						t.Fatal("ordinary monster accepted without rewards")
					}
				}
				if id == 27030 && (n.respawn != 300*time.Second || n.data.Reward.XP != 0 || n.data.Reward.SP != 0 || len(n.data.roll(19, func() float64 { return 0 })) > 0) {
					t.Fatal("Water Seer reward or respawn")
				}
			} else if n.data.pages[0] == "" {
				t.Fatal("missing NPC page", id)
			}
		}
	}
	for id, count := range counts {
		if count != 0 {
			t.Fatal("remaining", id, count)
		}
	}
	t.Logf("nearby path and sight %d/57, large Z differences %d", reachable, far)
	if far != 3 || reachable != 57 {
		t.Fatal("inspect quest geodata")
	}
}
