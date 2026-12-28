package interlude

import "testing"

func TestDarkFighterMysticConditions(t *testing.T) {
	for q, e := range map[int32]pathEvent{
		412: {30421, darkWizardScript + "30421-05.htm", 0},
		413: {30330, shillienScript + "30330-06.htm", 0},
	} {
		var empty, done fighterState
		done.items[len(elvenItems[q])-1] = 1
		for _, tc := range []struct {
			state        fighterState
			class, level int32
			page         string
		}{{empty, 38, 18, "02"}, {empty, 31, 20, "03"}, {done, 38, 20, "04"}} {
			if next, page := tc.state.advance(q, e, tc.class, tc.level); next != tc.state || page != tc.page {
				t.Fatal(q, tc, next, page)
			}
		}
	}
	for _, tc := range []struct {
		state fighterState
		event pathEvent
	}{
		{fighterState{stage: 2}, pathEvent{20776, pathKill, 0}},
		{fighterState{stage: 5}, pathEvent{20457, pathKill, 0}},
		{fighterState{stage: 6, items: pathItems{6: 10}}, pathEvent{30375, "Script", 0}},
		{fighterState{stage: 7, items: pathItems{3: 1}}, pathEvent{30330, "Script", 0}},
		{fighterState{stage: 7, items: pathItems{7: 1}}, pathEvent{30330, "Script", 0}},
	} {
		if next, _ := tc.state.advance(413, tc.event, 38, 19); next != tc.state {
			t.Fatal(tc, next)
		}
	}
}

func TestDarkFighterSeedOrders(t *testing.T) {
	start := fighterState{stage: 1, items: pathItems{1: 1, 8: 1, 9: 1, 10: 1}}
	for mob, slot := range map[int32]int{20015: 4, 20022: 6, 20517: 6, 20518: 6, 20045: 7} {
		for roll := range 10 {
			want := start
			if roll < 5 {
				want.items[slot]++
			}
			if next, _ := start.advance(412, pathEvent{mob, pathKill, roll}, 38, 19); next != want {
				t.Fatal(mob, roll, next)
			}
		}
	}
	ids := []int32{30415, 30418, 30419}
	finish := pathEvent{30421, "Script", 0}
	for _, a := range ids {
		for _, b := range ids {
			if a == b {
				continue
			}
			s := start
			s.items[4], s.items[6], s.items[7] = 3, 2, 3
			for _, id := range []int32{a, b, ids[0] + ids[1] + ids[2] - a - b} {
				if next, _ := s.advance(412, finish, 38, 19); next != s {
					t.Fatal("early turn-in", a, b)
				}
				s, _ = s.advance(412, pathEvent{id, "Script", 0}, 38, 19)
			}
			done, page := s.advance(412, finish, 38, 19)
			if done != (fighterState{items: pathItems{11: 1}}) || page != "16" {
				t.Fatal(a, b, done, page)
			}
			if next, _ := done.advance(412, finish, 38, 19); next != done {
				t.Fatal("duplicate reward")
			}
		}
	}
}
