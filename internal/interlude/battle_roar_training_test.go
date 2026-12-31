package interlude

import "testing"

// CT0 OrcRaider.xml and Destroyer.xml through level 50.
var battleRoarPrices = [][3]int32{{28, 11000, 0}, {40, 33000, 0}, {49, 82000, 0}}

func TestBattleRoarTraining(t *testing.T) {
	checkQARecoveryTraining(t, 121, battleRoarSkill, battleRoarPrices)
}

func TestBattleRoarLessons(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30509: {45, 46}}
	var tree []skillLearn
	for i, row := range battleRoarPrices {
		rank := int32(i + 1)
		class := int32(46)
		if rank == 1 {
			class = 45
		}
		v := skillLearn{ID: 121, Level: rank, Required: row[0], Cost: row[1], NPC: true, Def: battleRoarSkill(t, rank)}
		if firstCombatSkill(45, 121, rank) != (rank == 1) || !battleRoarLesson(class, v) || !battleRoarLesson(46, v) {
			t.Fatal("missing class or inherited lesson", rank)
		}
		for _, other := range []int32{44, 47, 56, 57} {
			if firstCombatSkill(other, 121, rank) || qaFirstLesson(other, 121) || battleRoarLesson(other, v) {
				t.Fatal("unrelated class", other, rank)
			}
		}
		if rank > 1 && battleRoarLesson(45, v) {
			t.Fatal("Destroyer rank before transfer", rank)
		}
		for _, change := range []func(*skillLearn){
			func(x *skillLearn) { x.NPC = false },
			func(x *skillLearn) { x.Auto = true },
			func(x *skillLearn) { x.Cost = 0 },
			func(x *skillLearn) { x.Required-- },
			func(x *skillLearn) { x.Level++ },
			func(x *skillLearn) { x.Def.Attack = nil },
		} {
			bad := v
			change(&bad)
			if battleRoarLesson(class, bad) {
				t.Fatal("malformed lesson", rank)
			}
		}
		tree = append(tree, v)
		tpl := s.game.classes[class]
		tpl.training = tree
		s.game.classes[class] = tpl
		s.selected.ClassID, s.selected.Xp, s.selected.Sp = class, tpl.curve.ToLevel[row[0]]-1, row[1]
		if s.nextLesson().ID != 0 {
			t.Fatal("early lesson", rank)
		}
		s.selected.Xp++
		s.selected.Sp--
		if s.nextLesson().ID != 0 {
			t.Fatal("insufficient SP", rank)
		}
		s.selected.Sp++
		if got := s.nextLesson(); got.ID != 121 || got.Level != rank || got.Cost != row[1] {
			t.Fatal("wrong QA lesson", got.ID, got.Level, got.Cost)
		}
		s.learned = []skillDefinition{v.Def}
		if s.nextLesson().ID != 0 {
			t.Fatal("repeated lesson", rank)
		}
	}
}
