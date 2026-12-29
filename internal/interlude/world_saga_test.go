package interlude

import (
	"strings"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

// Check every planner decision with the server's Saga state machine.
// Prerequisite items and combat outcomes are isolated inputs here.
func TestBotSaga(t *testing.T) {
	tested := 0
	for id := 70; id <= 98; id++ {
		var q pr.Saga
		for class := 88; class <= 116; class++ {
			from := pr.Parent(class)
			if secondParent(int32(from)) == 0 {
				continue
			}
			candidate := pr.Saga{ID: id, From: from, To: class}
			candidate.NPC[0] = 30000
			if _, ok := candidate.Next(pr.Trial{Class: from, Level: 76, Bag: map[int]int{}}, pr.Event{NPC: 30000, Now: time.Now()}); ok {
				q = candidate
				break
			}
		}
		if q.ID == 0 {
			continue
		}
		tested++
		for i := range q.NPC {
			q.NPC[i] = 30000 + i
			q.Item[i] = 7000 + i
		}
		q.Item[0], q.Item[2], q.Item[11] = 7080, 7081, 0
		q.Mob = [3]int{27001, 27002, 27003}
		g := &Game{}
		g.classes = roster{int32(q.To): {class: int32(q.To)}}
		g.careers = &careerPack{sagas: map[int]pr.Saga{id: q}, scripts: map[int]string{id: "Saga"}}
		s := &play{game: g, selected: &storage.InterludeCharacter{ClassID: int32(q.From)}, bags: map[int32]bag{}}
		s.career = &career{}
		state := pr.Trial{Class: q.From, Base: q.From, Level: 76, Bag: map[int]int{}}
		apply := func(e pr.Event) {
			e.Now = time.Now()
			e.Owned = true
			r, ok := q.Next(state, e)
			if !ok {
				t.Fatalf("saga %d stage %d event %+v", id, state.Stage, e)
			}
			state = r.Trial
		}
		for turn := 0; turn < 260 && state.Stage >= 0; turn++ {
			if state.Stage == 3 {
				state.Bag[7080] = 1
			}
			if state.Stage == 11 || state.Stage == 12 {
				state.Bag[7081] = 1
			}
			s.journal[id] = int32(state.Stage)
			s.career.saga = state
			s.bags[0] = nil
			for item, count := range state.Bag {
				s.bags[0] = append(s.bags[0], held{InterludeItem: storage.InterludeItem{ItemID: int32(item), Quantity: int32(count), EquippedSlot: -1}})
			}
			step := s.sagaStep(&courseMap{})
			if len(step.mobs) > 0 {
				mob := int(step.mobs[0])
				if state.Stage == 17 {
					apply(pr.Event{Hit: mob})
				} else {
					apply(pr.Event{Kill: mob, Marks: 4})
				}
				continue
			}
			if step.npc == 0 {
				t.Fatal(id, state.Stage)
			}
			for i, cmd := range step.commands {
				action := ""
				if i > 0 {
					action = strings.TrimPrefix(cmd, "Script Saga ")
				}
				apply(pr.Event{NPC: int(step.npc), Action: action})
			}
		}
		if state.Class != q.To || state.Stage != -1 || state.Bag[6622] != 1 || starterFor(int32(q.To)) != starterFor(int32(q.From)) {
			t.Fatal(id, state.Class, state.Stage)
		}
	}
	if tested != 16 {
		t.Fatal("saga count", tested)
	}
}

func TestBotMaestro(t *testing.T) {
	g := &Game{}
	g.dwarves = &dwarfPack{}
	g.report.Warsmith = true
	g.classes = roster{118: {class: 118}}
	s := &play{game: g, selected: &storage.InterludeCharacter{ClassID: 57, ObjectID: 1}, bags: map[int32]bag{}, visible: map[int32]*npc{}}
	items := map[int32]int32{}
	stages := map[int32]int32{}
	watched := false
	for turn := 0; turn < 650; turn++ {
		s.bags[1] = nil
		for id, n := range items {
			if n > 0 {
				s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, Quantity: n, EquippedSlot: -1}})
			}
		}
		step := s.sagaStep(&courseMap{})
		if step.key {
			items[1661]++
			continue
		}
		q := int32(step.trial)
		if len(step.mobs) > 0 {
			step.npc = step.mobs[0]
			step.commands = []string{"kill"}
			switch {
			case step.npc >= 21314 && step.npc <= 21321:
				q = 624
			case step.npc >= 21350 && step.npc <= 21355:
				q = 605
			default:
				q = 100
			}
			delete(s.visible, step.npc)
		}
		if q == 0 || step.npc == 0 {
			t.Fatal("missing", turn, stages)
		}
		for _, cmd := range step.commands {
			action := cmd
			if cmd == "Script" {
				action = "talk"
			} else if cmd != "kill" {
				action = strings.Fields(cmd)[2]
			}
			x := dwarfStep{class: 57, level: 76, q: q, n: step.npc, stage: stages[q], items: items, delta: map[int32]int32{}, action: action, roll: func(n int) int { return n - 1 }}
			if q == 605 {
				x.roll = func(int) int { return 0 }
			}
			x.resolve()
			if x.spawn > 0 {
				s.visible[x.spawn] = &npc{dwarfOwner: 1, data: &npcData{ID: x.spawn}}
			}
			if q == 609 && x.stage == 2 && !watched {
				x.action = "watched"
				x.resolve()
				watched = true
			}
			if q == 609 {
				s.wisdomAlert = 0
				if x.stage == 102 {
					s.wisdomAlert = q
				}
			}
			stages[q] = x.stage
			s.journal[q] = dwarfCond(q, x.stage)
			s.sagaAlly = stages[100] == 1701
			for id, n := range x.delta {
				items[id] += n
				if items[id] < 0 {
					t.Fatal("overdraw", id)
				}
			}
			if x.profession == 118 {
				if !watched || items[1661] != 0 || items[6622] != 1 || items[57] != 5000000 {
					t.Fatal("reward", items)
				}
				return
			}
		}
	}
	t.Fatal("unfinished", stages, items)
}
