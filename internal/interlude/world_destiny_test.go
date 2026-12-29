package interlude

import (
	"l2solo/internal/storage"
	"strings"
	"testing"
	"time"
)

// Drive the same server quest transitions used by player dialogue. Supply
// raid outcomes, missing stock and deterministic quest rolls in this test.
func TestBotDestiny(t *testing.T) {
	g := &Game{}
	g.classes = roster{5: {class: 5}}
	s := &play{game: g, selected: &storage.InterludeCharacter{ClassID: 118, ObjectID: 1}, bags: map[int32]bag{}}
	m := &courseMap{masters: []*npc{{data: &npcData{Type: "VillageMasterFighter", ID: 30109}}}}
	items := map[int32]int32{79: 1, 1460: 984, 1831: 5, 1061: 1, 6013: 10, 6018: 1, 6023: 59, 6019: 7, 6022: 10, 6025: 10, 6020: 2}
	stages := map[int32]int32{}
	var choice destinyChoice
	spawn := func(id int32) {
		n := g.spawnTemporaryLocked(&npcData{ID: id}, point{}, time.Now().Add(time.Hour))
		n.dwarfOwner = 1
	}
	for turn := 0; turn < 450; turn++ {
		s.bags[1] = nil
		for id, count := range items {
			if count > 0 {
				s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: count, EquippedSlot: -1}})
			}
		}
		step := s.destinyStep(m, 80)
		if step.npc == 30109 {
			if s.activeSlot == 0 {
				if step.commands[0] != "ClassSlot add 5" || items[80] != 1 || items[729] != 1 || items[1460] != 0 {
					t.Fatal("class prerequisite", items)
				}
				s.activeSlot = 1
				s.selected.ClassID = 5
				if s.destinyStep(m, 49).npc != 0 {
					t.Fatal("premature soul")
				}
				continue
			}
			if step.commands[0] != "ClassSlot switch 0" || items[7694] != 1 || items[7595] != 0 || items[6033] != 0 || items[6029] != 0 {
				t.Fatal("noble return", items)
			}
			return
		}
		if step.npc == 31862 {
			items[4295]--
			s.selected.PosX = 114077
			s.selected.PosY = 15882
			s.selected.PosZ = 10078
			continue
		}
		q := int32(step.trial)
		if len(step.mobs) > 0 {
			step.npc = step.mobs[0]
			step.commands = []string{"kill"}
			switch step.npc {
			case 25035, 25054, 25126, 25220:
				spawn(map[int32]int32{25035: 31027, 25054: 31028, 25126: 31029, 25220: 31030}[step.npc])
				continue
			case 20657, 20829:
				q = 348
			case 29020:
				step.commands = []string{"stab"}
			case 20965, 21090:
				q = 235
			case 27113, 20244, 21508:
				q = 241
			case 27317:
				q = 242
			case 21541, 21544:
				q = 246
			}
		}
		if q == 0 || len(step.commands) == 0 {
			t.Fatal("no objective", turn, step, stages, items)
		}
		for _, cmd := range step.commands {
			action := cmd
			if cmd == "Script" {
				action = "talk"
			} else if strings.HasPrefix(cmd, "Script ") {
				action = strings.Fields(cmd)[2]
			}
			x := dwarfStep{class: s.selected.ClassID, sub: s.activeSlot > 0, level: 80, q: q, n: step.npc, bit: step.unused & -step.unused, stage: stages[q], items: items, delta: map[int32]int32{}, action: action, choice: choice, roll: func(int) int { return 0 }}
			x.resolve()
			if x.spawn != 0 {
				spawn(x.spawn)
			}
			choice = x.choice
			stages[q] = x.stage
			s.rememberDestiny(q, x.stage)
			s.journal[q] = dwarfCond(q, x.stage)
			for id, d := range x.delta {
				items[id] += d
				if items[id] < 0 {
					t.Fatal("overdraw", q, id)
				}
			}
		}
	}
	t.Fatal("stalled", stages, items)
}

func TestBotOlympiad(t *testing.T) {
	s := &play{selected: &storage.InterludeCharacter{ClassID: 118}, bags: map[int32]bag{}}
	base := template{level: 80, hp: 100, mp: 100}
	if s.olympiadPlan(base) != "" {
		t.Fatal("non noble")
	}
	s.journal[247] = -1
	s.activeSlot = 1
	if !strings.Contains(s.olympiadPlan(base), "основной") {
		t.Fatal("sub")
	}
	s.activeSlot = 0
	if !strings.Contains(s.olympiadPlan(base), "HP") {
		t.Fatal("recovery")
	}
	s.health = 100
	s.mp = 100
	for _, slot := range []int32{7, 10} {
		s.bags[0] = append(s.bags[0], held{InterludeItem: storage.InterludeItem{EquippedSlot: slot}, def: itemDef{grade: "S"}})
	}
	base.skills = []skillDefinition{{ID: 3, DisplayLevel: 1, BlockedOlympiad: "true", Attack: &attackSkill{id: 3, rank: 1, hit: 1}}}
	if strings.Contains(s.olympiadPlan(base), "готов") {
		t.Fatal("blocked")
	}
	base.skills[0].BlockedOlympiad = ""
	if !strings.Contains(s.olympiadPlan(base), "готов") {
		t.Fatal("ready", s.olympiadPlan(base))
	}
	mob := &npc{data: &npcData{}}
	mob.data.Reward.XP = 50000
	if cost := highFieldCost(2000, mob); cost >= 2000 || cost < 800 {
		t.Fatal(cost)
	}
}
