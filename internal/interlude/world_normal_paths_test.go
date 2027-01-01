package interlude

import (
	"fmt"
	"slices"
	"testing"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

// Read-only session snapshots, not a way of creating or promoting actors.
// The live entry boundary is covered separately by the population PG test.
func normalPathSnapshot(g *Game, slot int, class int32) *play {
	user := fmt.Sprintf("w1_starter_%d", slot)
	c := &storage.InterludeCharacter{ObjectID: int32(slot), OwnerName: user, ClassID: class}
	s := &play{game: g, user: user, worldBot: true, inside: true, selected: c}
	s.actor = &participant{id: c.ObjectID, owner: user}
	s.health = 1
	return s
}

func TestNormalPathsMatrix(t *testing.T) {
	m := &courseMap{normalPaths: true, racial: true, populationSecond: true}
	g := &Game{}
	g.server.ID = 1
	g.classes = roster{}
	g.pathPages = map[string]string{}
	g.report.KnightQuest, g.report.WizardQuest, g.report.ClericQuest = true, true, true
	g.report.ElvenPaths, g.report.ElvenMystics, g.report.DarkFighters, g.report.DarkMystics = true, true, true, true
	g.report.OrcPaths, g.report.ShamanScavenger, g.report.Artisan = true, true, true
	npcs := [...]int32{30010, 30417, 30379, 30391, 30022, 30327, 30328, 30414, 30293, 30329, 30416, 30421, 30330, 30570, 30587, 30585, 30524, 30527}
	proofs := [...]int32{1145, 1161, 1190, 1292, 1201, 1204, 1217, 1230, 1235, 1244, 1252, 1261, 1270, 1592, 1615, 1631, 1642, 1635}
	starts := [...]int32{0, 10, 18, 31, 44, 53, 25, 38, 49}
	firstByQuest := [...]int32{1, 4, 7, 11, 15, 19, 22, 26, 29, 32, 35, 39, 42, 45, 47, 50, 54, 56}
	for _, id := range starts {
		g.classes[id] = template{class: id}
	}
	for _, id := range firstByQuest {
		g.classes[id] = template{class: id}
	}
	firsts, seconds := map[int32]bool{}, map[int32]bool{}
	for slot := 4; slot <= 3000; slot++ {
		base := starts[(slot-4)%len(starts)]
		s := normalPathSnapshot(g, slot, base)
		f, b := s.normalProfession(m)
		if f == 0 || b == 0 || m.starterFor(f) != base || m.starterFor(b) != base || normalSecondParent(b) != f {
			t.Fatalf("slot %d illegal %d -> %d -> %d", slot, base, f, b)
		}
		if x, y := normalPathSnapshot(g, slot, base).normalProfession(m); x != f || y != b {
			t.Fatal("unstable session", slot)
		}
		promoted := normalPathSnapshot(g, slot, f)
		if got := promoted.specialization(m, f); got != b || promoted.specialization(m, 0) != 0 {
			t.Fatal("wrong specialization", slot, got, b)
		}
		if x, y := normalPathSnapshot(g, slot, b).normalProfession(m); x != f || y != b {
			t.Fatal("second parent", slot)
		}
		if slot > 57 {
			continue
		}
		firsts[f], seconds[b] = true, true
		i := slices.Index(firstByQuest[:], f)
		if i < 0 {
			t.Fatal("unexpected first", f)
		}
		q := int32(i + 401)
		if (normalBranch{f, q}).proof() != proofs[i] {
			t.Fatal("proof", q)
		}
		s.knight = &route402{}
		if step := s.careerObjective(m, 18); step.npc != 0 {
			t.Fatal("early opening", q)
		}
		step := s.careerObjective(m, 19)
		if step.npc != npcs[i] || len(step.commands) < 2 || step.commands[0] != "Script" {
			t.Fatalf("slot %d Q%d: %d %v", slot, q, step.npc, step.commands)
		}
		if _, extra := s.normalFirstStart(f); extra {
			var state fighterState
			for _, cmd := range step.commands {
				var page string
				state, page = state.advance(q, pathEvent{npc: step.npc, cmd: cmd}, base, 19)
				if page == "" {
					t.Fatal("invalid opening", q, cmd)
				}
			}
			if state.stage != 1 {
				t.Fatal("quest did not open", q)
			}
		}
	}
	if len(firsts) != 18 || len(seconds) != 31 {
		t.Fatal(firsts, seconds)
	}
}

func TestNormalPathsResume(t *testing.T) {
	g := &Game{}
	g.server.ID = 1
	m := &courseMap{normalPaths: true, racial: true, populationSecond: true}
	for offset, base := range normalStarts {
		slot := 4 + offset
		for _, branch := range normalBranches[base] {
			s := normalPathSnapshot(g, slot, base)
			s.journal[branch.quest] = 1
			f, b := s.normalProfession(m)
			if f != branch.first || normalSecondParent(b) != f {
				t.Fatal("quest pin", branch.quest, f, b)
			}
			s = normalPathSnapshot(g, slot, base)
			s.bags = map[int32]bag{s.selected.ObjectID: {{InterludeItem: storage.InterludeItem{ItemID: branch.proof(), Quantity: 1, EquippedSlot: -1}}}}
			if x, y := s.normalProfession(m); x != f || y != b {
				t.Fatal("proof pin", branch.quest)
			}
			restored := normalPathSnapshot(g, slot, f)
			if x, y := restored.normalProfession(m); x != f || y != b {
				t.Fatal("promotion pin", branch.quest)
			}
			for _, r := range pr.Routes(int(f)) {
				restored := normalPathSnapshot(g, slot, f)
				restored.journal[r.Quests[1]] = 1
				if got := restored.specialization(m, f); got != b {
					t.Fatal("shared trial changed choice", r)
				}
				restored.journal[r.Quests[2]] = 1
				if got := restored.specialization(m, f); got != int32(r.Class) {
					t.Fatal("unique trial", r, got)
				}
				restored = normalPathSnapshot(g, slot, f)
				restored.bags = map[int32]bag{restored.selected.ObjectID: {{InterludeItem: storage.InterludeItem{ItemID: int32(r.Proofs()[2]), Quantity: 1, EquippedSlot: -1}}}}
				if got := restored.specialization(m, f); got != int32(r.Class) {
					t.Fatal("unique proof", r, got)
				}
			}
		}
	}
}

func TestNormalPathsGuard(t *testing.T) {
	g := &Game{}
	g.server.ID = 1
	m := &courseMap{normalPaths: true, racial: true, populationSecond: true}
	s := normalPathSnapshot(g, 4, 0)
	if f, b := s.normalProfession(&courseMap{}); f != 0 || b != 0 {
		t.Fatal("enabled by default")
	}
	if step := s.careerObjective(m, 19); step.npc != 0 {
		t.Fatal("missing pack")
	}
	for _, slot := range []int{1, 2, 3, 3001} {
		if f, b := normalPathSnapshot(g, slot, 0).normalProfession(m); f != 0 || b != 0 {
			t.Fatal("slot", slot)
		}
	}
	for _, class := range []int32{10, 11, 12, 88} {
		if f, b := normalPathSnapshot(g, 4, class).normalProfession(m); f != 0 || b != 0 {
			t.Fatal("foreign class", class)
		}
	}
	for i, mutate := range []func(*play){
		func(s *play) { s.qaPilot = true }, func(s *play) { s.worldBot = false }, func(s *play) { s.localMapBot = true },
		func(s *play) { s.activeSlot = 1 }, func(s *play) { s.actor.owner = "other" }, func(s *play) { s.game.server.ID = 2 },
	} {
		bot := normalPathSnapshot(g, 4, 0)
		mutate(bot)
		if f, b := bot.normalProfession(m); f != 0 || b != 0 {
			t.Fatal("invalid session", i)
		}
	}
	g.server.ID = 1
	s.journal[401], s.journal[402] = 1, 1
	if f, b := s.normalProfession(m); f != 0 || b != 0 {
		t.Fatal("conflicting quests")
	}
	s = normalPathSnapshot(g, 4, 4)
	s.journal[226], s.journal[229] = 1, 1
	if s.specialization(m, 4) != 0 {
		t.Fatal("conflicting trials")
	}
	if got := s.specialization(&courseMap{}, 4); got != 5 {
		t.Fatal("legacy fallback", got)
	}
}
