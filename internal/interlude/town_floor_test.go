package interlude

import (
	"os"
	"testing"
	"time"
)

func TestTownFloorLimits(t *testing.T) {
	g, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	x, y := int32(regionX+40), int32(regionY+40)
	zone := spawnZone{Shape: "Cuboid", territory: territory{Min: -1000, Max: 100, Nodes: []xy{{x - 100, y - 100}, {x + 100, y + 100}}}}
	towns := []spawnZone{zone}
	dry := []spawnZone{{Shape: "Cuboid", territory: territory{Min: 80, Max: 100, Nodes: zone.Nodes}}}
	check := func(r *region, water []spawnZone, z, want int32) {
		t.Helper()
		n := npc{data: &npcData{Type: "Merchant"}, point: point{x, y, z}, heading: 17}
		n.alignTownFloor(r, towns, water)
		if n.point != (point{x, y, want}) || n.heading != 17 {
			t.Fatal(z, n.point, want)
		}
	}
	check(g, dry, -40, 0)
	check(g, dry, -41, -41)
	check(g, dry, 8, 8)
	check(g, dry, -8, -8)
	check(g, towns, -25, -25)
	check(g, nil, -25, -25)
	check(nil, dry, -25, -25)
	for _, tc := range []surface{{-8, 15}, {0, 0}} {
		b := []byte{1}
		for i := range 64 {
			if i == 9 {
				b = cell(b, int16(tc.z), tc.mask)
			} else {
				b = cell(b, 0, 15)
			}
		}
		r, e := parseRegion(append(b, flatMap(0)[3:]...))
		if e != nil {
			t.Fatal(e)
		}
		check(r, dry, -25, -25)
	}
	// A bridge above the authored floor must never win over a closer lower layer.
	b := []byte{2}
	for range 64 {
		b = cell(append(b, 2), 0, 15)
		b = cell(b, -40, 15)
	}
	r, e := parseRegion(append(b, flatMap(0)[3:]...))
	if e != nil {
		t.Fatal(e)
	}
	check(r, dry, -36, -36)
}

func TestTownFloorPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_TOWN_FLOOR")
	if root == "" {
		t.Skip("requires complete CT0 0.1.27 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[int32][4]int32{
		30843: {148859, 27258, -2184, 49152}, 30844: {148155, 26254, -2184, 0}, 30845: {148960, 26145, -2184, 24576},
		30768: {86986, -142001, -1336, 60246}, 31755: {146553, -52608, -2728, 49500}, 31424: {-46397, -112935, -200, 16000},
		30097: {79599, 145522, -3494, 0}, 30350: {13763, 17501, -4542, 30768}, 30914: {108656, 219056, -3676, 48500},
		30409: {-53760, 110720, -3610, 0}, 30006: {-84108, 244604, -3728, 40960},
	}
	checked := 0
	for key, group := range p.npcs {
		for _, n := range group {
			if n.monster() {
				continue
			}
			if key != cellID(n.point) {
				t.Fatal("cell", n.data.ID)
			}
			at, heading := n.pose()
			b := n.info(p.mods)
			if b[0] != 0x16 || readPoint(b[13:]) != at || int32(le.Uint32(b[25:])) != heading {
				t.Fatal("NpcInfo", n.data.ID)
			}
			checked++
			v, ok := want[n.data.ID]
			if !ok {
				continue
			}
			if [4]int32{at.x, at.y, at.z, heading} != v {
				t.Fatal(n.data.ID, at, heading, v)
			}
			delete(want, n.data.ID)
			if n.data.ID == 30844 {
				s := &play{selected: &character{PosX: at.x + 32, PosY: at.y, PosZ: at.z}, visible: map[int32]*npc{n.id: n}, target: n.id}
				s.health = 100
				if s.serviceNPC() != n {
					t.Fatal("warehouse out of range")
				}
				now := time.Now()
				n.health(now, n.hp)
				n.moved.Store(&point{})
				if n.health(now.Add(n.respawn), 0) <= 0 || n.location() != at || readPoint(n.info(p.mods)[13:]) != at {
					t.Fatal("respawn")
				}
			}
		}
	}
	if len(want) != 0 {
		t.Fatal("missing NPCs", want)
	}
	t.Log("verified static NpcInfo", checked)
}
