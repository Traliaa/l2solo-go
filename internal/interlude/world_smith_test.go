package interlude

import (
	"l2solo/internal/storage"
	"strings"
	"testing"
)

// Exercise the bot's routing against the server state machine. Only the
// two recipe outputs are supplied here; this is not a crafting DB test.
func TestSmithObjectives(t *testing.T) {
	s := play{selected: &storage.InterludeCharacter{ClassID: 56}, bags: map[int32]bag{}}
	items := map[int32]int32{57: 7000, 1867: 100}
	for i, q := range []int32{216, 221, 231} {
		stage := int32(0)
		for j := 0; j < 200 && stage >= 0; j++ {
			if q == 216 && stage == 6 {
				items[3139] = 7
			}
			if q == 221 && stage == 8 {
				items[3030] = 1
			}
			s.bags[0] = nil
			for id, v := range items {
				if v > 0 {
					s.bags[0] = append(s.bags[0], held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: v, EquippedSlot: -1}})
				}
			}
			s.maestroAccepted = stage == 101
			d := s.smithObjective(q, dwarfCond(q, stage), 40)
			if len(d.mobs) > 0 {
				d.npc = d.mobs[0]
				d.commands = []string{"kill"}
			}
			if d.npc == 0 {
				t.Fatal("no step", q, stage, items)
			}
			for _, a := range d.commands {
				if a == "Script" {
					a = "talk"
				} else if a != "kill" {
					a = strings.Fields(a)[2]
				}
				x := dwarfStep{class: 56, level: 40, q: q, n: d.npc, stage: stage, action: a, items: items, delta: map[int32]int32{}, first: true, roll: func(int) int { return 0 }}
				x.resolve()
				stage = x.stage
				for id, n := range x.delta {
					items[id] += n
					if items[id] < 0 {
						t.Fatal("overdraw", q, id)
					}
				}
			}
		}
		if stage != -1 || items[warsmithPath.proofs[i]] != 1 {
			t.Fatal("unfinished", q, stage, items)
		}
	}
}

func TestBotAlternatives(t *testing.T) {
	for _, c := range []int32{10, 18, 31} {
		s := play{selected: &storage.InterludeCharacter{ClassID: c}, user: "w1_starter_4"}
		if s.alternate(c) {
			t.Fatal(c)
		}
		s.user = "w1_starter_9"
		if !s.alternate(c) {
			t.Fatal(c)
		}
	}
	for _, grade := range []struct {
		name  string
		level int32
	}{{"D", 20}, {"C", 40}, {"B", 52}, {"A", 61}, {"S", 76}} {
		if wearableGrade(grade.name, grade.level-1) || !wearableGrade(grade.name, grade.level) {
			t.Fatal(grade.name)
		}
	}
}
