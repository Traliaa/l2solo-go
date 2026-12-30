package interlude

import (
	"bytes"
	"testing"
)

func TestFirstKnightAggression(t *testing.T) {
	g := &Game{}
	g.careers = &careerPack{}
	s := &play{game: g}
	lesson := func(rank int32) skillLearn {
		return skillLearn{ID: 28, Level: rank, Required: 24, NPC: true, Cost: 3300,
			Def: skillDefinition{ID: 28, DisplayID: 28, DisplayLevel: rank, Mode: "A2", Attack: &attackSkill{id: 28, rank: rank}}}
	}
	for _, tc := range []struct {
		class, level, known, rank int32
		offer                     bool
	}{
		{4, 23, 0, 1, false}, {4, 24, 0, 1, true}, {19, 24, 1, 2, true}, {32, 24, 2, 3, true},
		{4, 24, 1, 1, false}, {4, 24, 0, 2, false}, {19, 50, 12, 13, false}, {32, 50, 12, 13, false},
		{0, 50, 0, 1, false}, {18, 50, 0, 1, false}, {31, 50, 0, 1, false}, {45, 50, 0, 1, false}, {56, 50, 0, 1, false},
	} {
		tpl := template{class: tc.class, level: tc.level, training: []skillLearn{lesson(tc.rank)}}
		if got := len(s.lessons(tpl, map[int32]int32{28: tc.known})); (got == 1) != tc.offer {
			t.Fatalf("%+v: %d offers", tc, got)
		}
	}
	bad := lesson(1)
	bad.Def.Attack = nil
	free := lesson(1)
	free.Cost = 0
	tpl := template{class: 4, level: 24, training: []skillLearn{bad, free}}
	if len(s.lessons(tpl, map[int32]int32{})) != 0 {
		t.Fatal("unresolved or free Aggression")
	}
	tpl.skills = []skillDefinition{lesson(1).Def}
	s.learned = []skillDefinition{lesson(2).Def}
	if got, want := s.withTraining(tpl).skillList(), (packet{0x58}).ints(1, 0, 2, 28).bytes(0); !bytes.Equal(got, want) {
		t.Fatalf("skill list %x, want %x", got, want)
	}
}

// Check the actual profession loader against the six CT0 trees through level 50.
func checkKnightAggression(t *testing.T, p gamePack) {
	s := &play{game: &Game{gamePack: p}}
	for _, route := range []struct {
		first, second int32
		sp            [8]int32
	}{
		{4, 5, [8]int32{3300, 4000, 8300, 13000, 12000, 14000, 18000, 27000}},
		{19, 20, [8]int32{2900, 5000, 8300, 13000, 10000, 12000, 17000, 27000}},
		{32, 33, [8]int32{2900, 4400, 7400, 9000, 9000, 10000, 13000, 19000}},
	} {
		for _, class := range []int32{route.first, route.second} {
			tpl := p.classes[class]
			tpl.level = 50
			seen := map[int32]bool{}
			for _, v := range s.lessons(tpl, nil) {
				if v.ID != 28 || v.Required > 50 {
					continue
				}
				if v.Level < 1 || v.Level > 24 || seen[v.Level] || class == route.first && v.Level > 12 {
					t.Fatalf("unexpected Aggression %d/%d", class, v.Level)
				}
				seen[v.Level] = true
				i := (v.Level - 1) / 3
				if v.Required != [8]int32{24, 28, 32, 36, 40, 43, 46, 49}[i] || v.Cost != route.sp[i] || len(v.Books) != 0 {
					t.Fatalf("wrong price or level %d/%d", class, v.Level)
				}
				if v.Level == 12 {
					checkSingleThreat(t, v.Def)
				}
			}
			if class == route.first && len(seen) != 12 || class == route.second && len(seen) != 24 {
				t.Fatalf("class %d Aggression ranks %v", class, seen)
			}
		}
	}
}
