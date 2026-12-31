package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

// GetLevel and levelUpSp for 172 in DwarvenFighter, Artisan and Warsmith.
// The fixture uses a small XP curve, a single skill and a synthetic teacher.
func TestQASmithShotTraining(t *testing.T) {
	db := qaCartDB(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,class_id integer NOT NULL,xp bigint NOT NULL,sp integer NOT NULL)")
	exec("CREATE TEMP TABLE interlude_training(character_id integer,skill_id integer,skill_level integer,PRIMARY KEY(character_id,skill_id))")
	s := qaMidHunter(t, qaPaths[4])
	g := s.game
	g.db, g.q = db, storage.New(db)
	g.recipes = map[int32]craftRecipe{20: {ID: 20}}
	g.experience = &experienceData{Max: 52, ToLevel: make([]int64, 52)}
	for i := range g.experience.ToLevel {
		g.experience.ToLevel[i] = int64(i) * 100
	}
	n := &npc{id: 74, point: position(s.selected), data: &npcData{Type: "Blacksmith", ID: 90001}}
	s.visible = map[int32]*npc{n.id: n}
	s.target, s.trainer = n.id, n.id
	g.teachers = map[int32][]int32{n.data.ID: {53, 56, 57}}
	exec("INSERT INTO interlude_characters VALUES(1,$1,53,0,0)", s.user)
	var tree []skillLearn
	for i, row := range [][3]int32{{53, 5, 310}, {56, 20, 3700}, {56, 28, 13000}, {56, 36, 34000}, {57, 43, 46000}, {57, 49, 98000}} {
		class, level, price := row[0], row[1], row[2]
		rank := int32(i + 1)
		tree = append(tree, skillLearn{ID: 172, Level: rank, Required: level, Cost: price, NPC: true, Def: skillDefinition{ID: 172, DisplayID: 172, DisplayLevel: rank, Mode: "P", TargetKind: "SELF"}})
		tpl := g.classes[56]
		tpl.class = class
		tpl.training = tree
		g.classes[class] = tpl
		s.selected.ClassID, s.selected.Xp, s.selected.Sp = class, g.experience.ToLevel[level]-1, price
		if s.nextLesson().ID != 0 {
			t.Fatal("early rank", rank)
		}
		s.selected.Xp++
		s.selected.Sp--
		if s.nextLesson().ID != 0 {
			t.Fatal("unaffordable rank", rank)
		}
		s.selected.Sp++
		if v := s.nextLesson(); v.ID != 172 || v.Level != rank || v.Cost != price {
			t.Fatal("missing rank", rank, v)
		}
		exec("UPDATE pg_temp.interlude_characters SET xp=$1,sp=$2,class_id=$3", s.selected.Xp, price, class)
		check := func(wantRank, wantSP int32) {
			t.Helper()
			var sp, got int32
			must(db.QueryRowContext(ctx, "SELECT sp, COALESCE((SELECT skill_level FROM pg_temp.interlude_training WHERE skill_id=172),0) FROM pg_temp.interlude_characters").Scan(&sp, &got))
			if got != wantRank || sp != wantSP {
				t.Fatalf("request %d stored rank %d SP %d, want %d/%d", rank, got, sp, wantRank, wantSP)
			}
		}
		request := packet{0x6c}.ints(172, rank, 0)
		if rank == 4 {
			s.trainer = 0
			must(s.learn(request))
			check(rank-1, price)
			s.trainer = n.id
			exec("UPDATE pg_temp.interlude_characters SET xp=xp-1")
			must(s.learn(request))
			check(rank-1, price)
			exec("UPDATE pg_temp.interlude_characters SET xp=xp+1,class_id=53")
			must(s.learn(request))
			check(rank-1, price)
			exec("UPDATE pg_temp.interlude_characters SET class_id=$1", class)
		}
		if rank == 2 || rank == 5 {
			// The session still knows the previous rank, but storage has lost it.
			exec("DELETE FROM pg_temp.interlude_training")
			must(s.learn(request))
			check(0, price)
			exec("INSERT INTO pg_temp.interlude_training VALUES (1,172,$1)", rank-1)
		}
		exec("UPDATE pg_temp.interlude_characters SET sp=sp-1")
		must(s.learn(request))
		check(rank-1, price-1)
		exec("UPDATE pg_temp.interlude_characters SET sp=sp+1")
		must(s.learn(request))
		must(s.learn(request))
		check(rank, 0)
		s.learned = nil
		must(s.resumeTraining(ctx))
		if s.craftRank() != rank {
			t.Fatal("restored rank", rank, s.craftRank())
		}
	}
}
