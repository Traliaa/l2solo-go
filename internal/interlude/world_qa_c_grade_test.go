package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

// Artisan.xml and Warsmith.xml. Rebuild a lapsed first rank before
// offering 248/2. Keep the third rank out of the level 1-50 route.
func qaCGradeStudent(t *testing.T) *play {
	t.Helper()
	s := qaMidHunter(t, qaPaths[4])
	s.selected.Name, s.selected.ClassID, s.selected.Xp, s.selected.Sp = qaPaths[4].name, 57, 4000, 46700
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30527: {56, 57}}
	tpl := s.game.classes[57]
	for i, row := range [][2]int32{{20, 3700}, {40, 43000}, {52, 167000}} {
		rank := int32(i + 1)
		tpl.training = append(tpl.training, skillLearn{ID: 248, Level: rank, Required: row[0], Cost: row[1], NPC: true, Def: skillDefinition{ID: 248, DisplayID: 248, DisplayLevel: rank, Mode: "P", TargetKind: "SELF"}})
	}
	s.game.classes[57] = tpl
	return s
}

func TestQACGradeLesson(t *testing.T) {
	s := qaCGradeStudent(t)
	if v := s.nextLesson(); v.ID != 248 || v.Level != 1 {
		t.Fatal("missing prerequisite", v.ID, v.Level)
	}
	s.learned = []skillDefinition{s.game.classes[57].training[0].Def}
	for _, tc := range []struct {
		xp       int64
		sp, want int32
	}{{3999, 43000, 0}, {4000, 42999, 0}, {4000, 43000, 2}, {4900, 43000, 2}, {5000, 43000, 0}} {
		s.selected.Xp, s.selected.Sp = tc.xp, tc.sp
		if v := s.nextLesson(); v.Level != tc.want {
			t.Fatal(tc, v.ID, v.Level)
		}
	}
	s.selected.Xp = 4000
	s.qaPilot = false
	if s.nextLesson().ID != 0 {
		t.Fatal("ordinary bot")
	}
	s.qaPilot = true
	s.selected.Name = "different"
	if s.nextLesson().ID != 0 {
		t.Fatal("wrong character")
	}
}

func TestQACGradeTraining(t *testing.T) {
	db := qaCartDB(t)
	s := qaCGradeStudent(t)
	g := s.game
	g.db, g.q = db, storage.New(db)
	g.experience = &experienceData{Max: 53, ToLevel: make([]int64, 53)}
	for i := range g.experience.ToLevel {
		g.experience.ToLevel[i] = int64(i) * 100
	}
	n := &npc{id: 74, point: position(s.selected), data: &npcData{Type: "Blacksmith", ID: 30527}}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.trainer = n.id, n.id
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,class_id integer NOT NULL,xp bigint NOT NULL,sp integer NOT NULL)")
	exec("CREATE TEMP TABLE interlude_training(character_id integer,skill_id integer,skill_level integer,PRIMARY KEY(character_id,skill_id))")
	exec("INSERT INTO interlude_characters VALUES(1,$1,57,4000,46700)", s.user)
	request := func(rank int32) {
		t.Helper()
		if err := s.learn(packet{0x6c}.ints(248, rank, 0)); err != nil {
			t.Fatal(err)
		}
	}
	request(2)
	if s.selected.Sp != 46700 {
		t.Fatal("skipped rank")
	}
	for rank, want := range []int32{43000, 0} {
		v := s.nextLesson()
		if v.ID != 248 || v.Level != int32(rank+1) {
			t.Fatal(v.ID, v.Level)
		}
		request(v.Level)
		request(v.Level)
		s.learned = nil
		if err := s.resumeTraining(t.Context()); err != nil {
			t.Fatal(err)
		}
		var sp, stored int32
		if err := db.QueryRowContext(t.Context(), "SELECT sp,skill_level FROM pg_temp.interlude_characters JOIN pg_temp.interlude_training ON character_id=object_id WHERE skill_id=248").Scan(&sp, &stored); err != nil || sp != want || stored != v.Level || s.selected.Sp != want || len(s.learned) != 1 || s.learned[0].DisplayLevel != v.Level {
			t.Fatal("persisted skill", sp, stored, err)
		}
	}
}
