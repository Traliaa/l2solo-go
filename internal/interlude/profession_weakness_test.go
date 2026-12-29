package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDetectWeakness(t *testing.T) {
	now := time.Unix(100, 0)
	table := &weaknessTable{passive: [7]float32{.85, .85, .85, .85, .85}}
	table.ranks[3] = [7]float32{1.0085, 1.01, 1.01, 1.01}
	s := &play{game: &Game{reference: now, gamePack: gamePack{weakness: table}}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}}
	n := &npc{id: 2, point: point{x: 16}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Defence.Physical = 76
	hit := func(at time.Time, want int32, refs ...npcSkillRef) {
		t.Helper()
		n.data.SkillList = refs
		s.pending = nil
		if err := s.strike(at, n, template{attack: 1000, pSpeed: 500}, func(int32) int32 { return 0 }); err != nil {
			t.Fatal(err)
		}
		if len(s.pending) != 1 || s.pending[0].damage != want {
			t.Fatalf("traits %v: got %+v want %d", refs, s.pending, want)
		}
	}
	animal := npcSkillRef{4058, "1"}
	common := npcSkillRef{4416, "4"}
	hit(now, 1000, animal)
	for i, id := range []int32{87, 104, 80, 88} {
		w := attackSkill{id: id, rank: 1, modifier: &attackModifier{duration: 10 * time.Minute, group: "DETECT_WEAKNESS", priority: 1, factor: float64(float32(1.3))}}
		if !s.applyModifier(now, w.buff(now)) || len(s.boosts) != 1 {
			t.Fatal("replacement", id)
		}
		hit(now, 1000)
		hit(now, 1449, npcSkillRef{4058 + int32(i), "1"})
		hit(now, 1000, npcSkillRef{4058 + int32((i+1)%4), "1"})
		if id == 87 {
			hit(now, 1291, common)
			hit(now, 1442, common, animal, animal)
			if s.attackTraits(now, n.data, 0) != 0 || s.attackTraits(now, n.data, 1.7) != 2 {
				t.Fatal("weapon bound")
			}
		}
		hit(now.Add(10*time.Minute), 1000, common)
	}
	apply := func(id, priority int32) bool {
		w := attackSkill{id: id, rank: 1, modifier: &attackModifier{duration: 10 * time.Minute, group: "DETECT_WEAKNESS", priority: priority, factor: float64(float32(1.3))}}
		return s.applyModifier(now, w.buff(now))
	}
	bug := npcSkillRef{4057, "1"}
	if !apply(75, 1) || !apply(359, 2) || apply(75, 1) {
		t.Fatal("Hunter priority")
	}
	hit(now, 1449, bug)
	hit(now, 2000, bug, animal)
	if !apply(360, 2) {
		t.Fatal("Slayer priority")
	}
	hit(now, 1000, bug)
	hit(now, 1449, npcSkillRef{4061, "1"})
}

func TestDetectWeaknessPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	table, err := loadWeakness(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range []int{4, 5, 3, 10} {
		if table.passive[i] != .85 || table.ranks[r-1][i] != 1.0085 || table.ranks[0][i] != 1.01 {
			t.Fatal(i, table.ranks[r-1][i])
		}
	}

	rows, err := readXMLNPCBatch(filepath.Join(root, "data", "stats", "npcs", "20000-20099.xml"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	s := &play{game: &Game{gamePack: gamePack{weakness: table}}}
	for _, d := range rows {
		if d.ID != 20021 {
			continue
		}
		for _, id := range []int32{87, 104} {
			var batch struct {
				Skills []skillDefinition `xml:"skill"`
			}
			file := "00000-00099.xml"
			if id == 104 {
				file = "00100-00199.xml"
			}
			if err := readDataXML(filepath.Join(root, "data", "stats", "skills", file), &batch); err != nil {
				t.Fatal(err)
			}
			for _, skill := range batch.Skills {
				if skill.ID != id {
					continue
				}
				w, err := skill.resolveAttack(1)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := skill.resolveAttack(2); err == nil {
					t.Fatal("unexpected second rank", id)
				}
				s.applyModifier(now, w.buff(now))
			}
			want := int32(1291)
			if id == 104 {
				want = 1289
			}
			if got := autoPhysicalDamage(1000 * s.attackTraits(now, d, 1)); got != want {
				t.Fatal(id, got, want)
			}
		}
		return
	}
	t.Fatal("missing NPC 20021")
}
