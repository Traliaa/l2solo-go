package interlude

import (
	"os"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
)

// Continue with the same five IDs after their first transfers. The fixtures
// intentionally include neither second-class quest scripts nor free marks.
func testFiveSecondPaths(t *testing.T, w *worldTrio, home point, spawn func(int32, point) *npc) {
	ctx := t.Context()
	g := w.g
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	setup, err := os.ReadFile("../../scripts/world_one_second_paths.sql")
	must(err)
	_, err = g.db.ExecContext(ctx, string(setup))
	must(err)
	w.campus = courseMap{}
	g.npcs = cells{}
	g.mobiles = nil
	classes := []int32{11, 19, 32, 45, 56}
	g.teachers = map[int32][]int32{30001: classes}
	spawn(30001, home).data.pages[0] = "<a action=\"bypass npc_%objectId%_SkillList\">Learn</a>"
	exp := &experienceData{Max: 41, ToLevel: make([]int64, 42)}
	copy(exp.ToLevel, g.experience.ToLevel)
	g.experience = exp
	for i := 21; i <= 41; i++ {
		exp.ToLevel[i] = exp.ToLevel[20] + int64(i-20)*100000
	}
	for _, class := range classes {
		c := g.classes[class]
		c.curve = exp
		// The starter template for class 11 otherwise has zero physical attack.
		c.pAtk, c.pDef, c.pSpeed = 50, 50, 450
		for i := 21; i <= 41; i++ {
			c.gains[i] = levelGain{Level: i, HP: 100, MP: 200}
		}
		skill := int32(141)
		if class == 11 {
			skill = 142
		}
		c.training = []skillLearn{{ID: skill, Level: 1, Required: 20, NPC: true, Cost: 15, Def: skillDefinition{ID: skill, DisplayLevel: 1, Factor: 1.05, Bonus: 2}}}
		g.classes[class] = c
	}
	for i := int32(0); i < 4; i++ {
		for range 5 {
			at := home
			at.x += i*1100 + 45
			n := spawn(20200+i, at)
			n.data.Level = 20 + i*5
			n.data.Reward.XP = 500000
			n.data.Stats.Defence.Magic = 50
			n.hp, n.maxHP = 20, 20
			n.respawn = 15 * time.Second
		}
	}
	must(w.refresh(ctx))
	if len(w.members) != 8 || !w.campus.populationSecond {
		t.Fatal("second transfer admission", len(w.members))
	}
	expected := map[string]int32{}
	for _, p := range w.parties {
		if len(p.members) != 1 {
			continue
		}
		s := p.members[0]
		if s.base().level != 20 || s.selected.Sp < 15 || len(s.learned) > 0 {
			t.Fatal("unexpected start", s.user, s.selected.Sp)
		}
		expected[s.user] = s.selected.Sp - 15
		now := time.Now()
		for i := 0; i < 350 && (s.base().level < 40 || len(s.learned) == 0); i++ {
			now = now.Add(time.Second)
			must(p.pulse(now))
		}
		if s.base().level != 40 || s.selected.Sp != expected[s.user] || len(s.learned) != 1 {
			t.Fatal("hunt and train", s.user, s.base().level, s.selected.Xp, s.selected.Sp, len(s.learned), s.nextLesson().ID, s.page, position(s.selected))
		}
	}
	must(w.close())
	must(w.refresh(ctx))
	if len(w.members) != 8 || len(expected) != 5 {
		t.Fatal("lost starters")
	}
	for i, class := range classes {
		s := w.members[3+i]
		if s.selected.ClassID != class || s.base().level != 40 || s.selected.Sp != expected[s.user] || len(s.learned) != 1 || s.nextLesson().ID != 0 || s.count(8870) != 0 {
			t.Fatal("persistence", class, s.base().level, s.selected.Sp, len(s.learned))
		}
		target := s.specialization(&w.campus, class)
		quests, proofs := [3]int{}, [3]int{}
		if class == 56 {
			quests = [3]int{216, 221, 231}
			for k, id := range warsmithPath.proofs {
				proofs[k] = int(id)
			}
		} else {
			for _, r := range pr.Routes(int(class)) {
				if r.Class == int(target) {
					quests, proofs = r.Quests, r.Proofs()
				}
			}
		}
		for j, q := range quests {
			if q == 0 || proofs[j] == 0 || s.count(int32(proofs[j])) != 0 || s.journal[q] != 0 {
				t.Fatal("unexpected proof", class, q, proofs[j])
			}
		}
		t.Log("level 40", s.user, class, "skill", s.learned[0].ID, "SP", s.selected.Sp, "blocked transfer", target, quests, proofs)
	}
}
