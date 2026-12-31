package interlude

import "testing"

func TestLionheartTraining(t *testing.T) {
	checkQARecoveryTraining(t, 287, lionheartSkill, [][3]int32{{36, 17000, 0}, {49, 82000, 0}})
}

func TestLionheartLessons(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30509: {45, 46}, 30458: {56, 57}}
	first := skillLearn{ID: 287, Level: 1, Required: 36, Cost: 17000, NPC: true, Def: lionheartSkill(t, 1)}
	second := skillLearn{ID: 287, Level: 2, Required: 49, Cost: 82000, NPC: true, Def: lionheartSkill(t, 2)}
	for _, class := range []int32{45, 46} {
		tpl := s.game.classes[class]
		tpl.training = []skillLearn{first, second}
		s.game.classes[class] = tpl
		s.selected.ClassID, s.selected.Xp, s.selected.Sp = class, tpl.curve.ToLevel[49], second.Cost
		s.learned = nil
		if v := s.nextLesson(); v.ID != 287 || v.Level != 1 || v.Cost != first.Cost {
			t.Fatal("expected first or inherited rank", class)
		}
		s.learned = []skillDefinition{first.Def}
		if class == 45 {
			if s.nextLesson().ID != 0 {
				t.Fatal("rank II before transfer")
			}
		} else {
			if v := s.nextLesson(); v.ID != 287 || v.Level != 2 || v.Cost != second.Cost {
				t.Fatal("missing Destroyer rank")
			}
			s.selected.Xp--
			if s.nextLesson().ID != 0 {
				t.Fatal("rank II before level 49")
			}
			s.selected.Xp++
		}
		s.trainer = 0
		for _, id := range []int32{30458, 30509} {
			n := &npc{id: 74, data: &npcData{Type: "Trainer", ID: id}}
			if err := s.trainingMenu(n); err != nil || (s.trainer == n.id) != (id == 30509) {
				t.Fatal("teacher eligibility", class, id, err)
			}
		}
	}
	if !orcLionheartLesson(113, second) {
		t.Fatal("Titan lost inherited rank")
	}
	second.Required--
	if orcLionheartLesson(46, second) {
		t.Fatal("mismatched tree and skill level")
	}
}

func TestLionheartHumanLessons(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.game.careers = &careerPack{}
	for _, tc := range []struct{ class, rank, level, cost int32 }{
		{1, 1, 36, 31000},
		{2, 2, 49, 65000},
		{3, 2, 49, 82000},
		{88, 3, 62, 250000},
		{89, 3, 62, 360000},
	} {
		v := skillLearn{ID: 287, Level: tc.rank, Required: tc.level, Cost: tc.cost, NPC: true, Def: lionheartSkill(t, tc.rank)}
		tpl := template{class: tc.class, level: tc.level, training: []skillLearn{v}}
		got := s.lessons(tpl, map[int32]int32{287: tc.rank - 1})
		if len(got) != 1 || got[0].Cost != tc.cost || qaFirstLesson(tc.class, 287) || orcLionheartClass(tc.class) {
			t.Fatal("human Lionheart tree changed", tc.class)
		}
	}
}
