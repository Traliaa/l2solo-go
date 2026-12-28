package interlude

import "testing"

func TestTrialRequirements(t *testing.T) {
	for _, v := range []struct{ id, npc, level, mark int32 }{{217, 30191, 37, 2734}, {226, 30473, 39, 2820}} {
		e := trialEvent{quest: v.id, npc: v.npc, choice: "04"}
		for _, class := range []int32{0, 5, 10, 53} {
			if r := e.resolve(0, class, 40, false, nil); r.stage != 0 || len(r.delta) > 0 {
				t.Fatalf("class %d accepted for %d", class, v.id)
			}
		}
		if r := e.resolve(0, 4, v.level-1, false, nil); r.stage != 0 {
			t.Fatal("early start")
		}
		if r := e.resolve(0, 4, v.level, false, nil); r.stage != 1 || r.delta[7562] == 0 {
			t.Fatal("no diamonds")
		}
		if r := e.resolve(0, 4, v.level, true, nil); r.stage != 1 || r.delta[7562] != 0 {
			t.Fatal("duplicate diamonds")
		}
		if v.id == 217 {
			e.npc = 30031
		} else {
			e.choice = "09"
		}
		for _, stage := range []int32{-1, 1, 22} {
			if r := e.resolve(stage, 4, 40, true, nil); r.delta[v.mark] != 0 || r.xp != 0 || r.sp != 0 {
				t.Fatal("invalid reward")
			}
		}
	}
}
func TestTrialCollection(t *testing.T) {
	for _, v := range []struct{ mob, part int32 }{{20088, 2750}, {20234, 2751}, {20550, 2749}} {
		e := trialEvent{quest: 217, npc: v.mob, kill: true}
		bag := map[int32]int32{2752: 1, 2753: 1, 2754: 1, v.part: 8}
		delete(bag, v.part+3)
		if r := e.resolve(6, 4, 37, true, bag); r.stage != 6 || r.delta[v.part] != 1 {
			t.Fatal("early exchange")
		}
		bag[v.part] = 9
		if r := e.resolve(6, 4, 37, true, bag); r.stage != 7 || r.delta[v.part] != -9 || r.delta[v.part+3] != 1 {
			t.Fatal("missing exchange")
		}
		bag[v.part+3] = 1
		if r := e.resolve(6, 4, 37, true, bag); len(r.delta) > 0 {
			t.Fatal("repeat")
		}
	}
}
