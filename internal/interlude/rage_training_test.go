package interlude

import "testing"

func TestRageTraining(t *testing.T) {
	checkQARecoveryTraining(t, 94, rageSkill, [][3]int32{{24, 5300, 0}})
}

func TestRageLessons(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30509: {45, 46}}
	first := skillLearn{ID: 94, Level: 1, Required: 24, Cost: 5300, NPC: true, Def: rageSkill(t, 1)}
	second := skillLearn{ID: 94, Level: 2, Required: 55, Cost: 142000, NPC: true, Def: rageSkill(t, 2)}
	for _, class := range []int32{45, 46} {
		tpl := s.game.classes[class]
		tpl.training = []skillLearn{first, second}
		s.game.classes[class] = tpl
		s.selected.ClassID, s.selected.Xp, s.selected.Sp = class, tpl.curve.ToLevel[24], 5300
		if v := s.nextLesson(); v.ID != 94 || v.Level != 1 || v.Cost != 5300 {
			t.Fatal("missing Rage I", class)
		}
		tpl.level = 54
		if len(s.lessons(tpl, map[int32]int32{94: 1})) != 0 {
			t.Fatal("early Rage II", class)
		}
		tpl.level = 55
		if list := s.lessons(tpl, map[int32]int32{}); len(list) != 1 || list[0].Level != 1 {
			t.Fatal("rank skip", class)
		}
		list := s.lessons(tpl, map[int32]int32{94: 1})
		if class == 45 && len(list) != 0 || class == 46 && (len(list) != 1 || list[0].Level != 2 || list[0].Cost != 142000) {
			t.Fatal("wrong Rage II eligibility", class)
		}
	}
	for _, class := range []int32{44, 47, 56, 57} {
		if qaFirstLesson(class, 94) || orcSpiritLesson(class, first) {
			t.Fatal("unrelated class", class)
		}
	}
	if !orcSpiritLesson(113, second) {
		t.Fatal("Titan lost inherited Rage II")
	}
	second.Required = 49
	if orcSpiritLesson(46, second) {
		t.Fatal("tree and magic level mismatch")
	}
}
