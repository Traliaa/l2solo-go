package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUndeadPriestRewards(t *testing.T) {
	d := npcData{ID: 27024, Level: 17, Type: "Monster"}
	d.Stats.HP.Value = 1
	d.Stats.Defence.Magic = 1
	d.Stats.Defence.Physical = 1
	d.Stats.Attack.Speed = 1
	d.Stats.Attack.Power = 1
	if !d.validMonster() {
		t.Fatal("quest-only monster rejected")
	}
	for _, change := range []func(*npcData){
		func(m *npcData) { m.ID = 20030 },
		func(m *npcData) { m.Reward.XP = 1 },
		func(m *npcData) { m.Reward.SP = 1 },
		func(m *npcData) {
			m.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 1, Max: 1, Chance: 100}}}}
		},
		func(m *npcData) { m.Stats.HP.Value = 0 },
		func(m *npcData) { m.AI.Aggressive = true },
	} {
		bad := d
		change(&bad)
		if bad.validMonster() {
			t.Fatalf("invalid template accepted: %+v", bad)
		}
	}
}

func TestUndeadPriestPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range p.mobiles {
		if n.data.ID == 27024 {
			t.Fatal("unexpected standard spawn")
		}
	}
	var doc spawnList
	if err := readDataXML(filepath.Join(root, "data", "spawns", "Others", "19_22.xml"), &doc); err != nil {
		t.Fatal(err)
	}
	expected := map[xy]point{}
	for _, group := range doc.Groups {
		for _, row := range group.NPCs {
			if row.ID != 27024 {
				continue
			}
			if row.X == nil || row.Y == nil || row.Z == nil || row.Delay != 180 {
				t.Fatal("invalid fixed spawn")
			}
			pos := point{*row.X, *row.Y, *row.Z}
			if (pos.x+655360)/32768 != 19 || (pos.y+589824)/32768 != 22 {
				t.Fatal("wrong region", pos)
			}
			key := xy{pos.x, pos.y}
			if _, ok := expected[key]; ok {
				t.Fatal("duplicate position", pos)
			}
			expected[key] = pos
		}
	}
	if len(expected) != 8 {
		t.Fatal("unexpected original spawn count", len(expected))
	}
	p.report.NPCs, p.report.Monsters = 0, 0
	p.mobiles = nil
	if err := p.loadWorldNPCs(root, func(id int32) bool { return id == 27024 }); err != nil {
		t.Fatal(err)
	}
	far := 0
	for _, n := range p.mobiles {
		d := n.data
		if d.ID != 27024 {
			continue
		}
		key := xy{n.x, n.y}
		pos, ok := expected[key]
		if !ok {
			t.Fatal("unexpected spawn", n.point)
		}
		delete(expected, key)
		h, found := p.geo.nearest(pos)
		wantZ := h.z
		if absDelta(h.z, pos.z) >= 300 {
			wantZ = pos.z
			far++
		}
		if !found || h.mask == 0 || n.z != wantZ {
			t.Fatal("invalid terrain", pos, h, n.point)
		}
		if n.hp <= 0 || n.respawn != 180*time.Second || d.Level != 17 || d.Type != "Monster" || d.Name != "Undead Priest" {
			t.Fatal("unexpected quest monster", pos)
		}
		if d.Reward.XP != 0 || d.Reward.SP != 0 || len(d.Groups) != 0 || len(d.roll(19, func() float64 { return 0 })) != 0 {
			t.Fatal("unexpected ordinary reward", pos)
		}

	}
	if far != 4 {
		t.Fatal("unexpected count of distant surfaces", far)
	}
	if len(expected) != 0 {
		t.Fatal("missing spawns", expected)
	}
}
