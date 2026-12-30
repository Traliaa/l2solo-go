package interlude

import "testing"

func TestDarkErrandProgress(t *testing.T) {
	for q, d := range darkOpenings {
		n := darkVillage[q].start
		x := dwarfStep{q: q, n: n, race: 2, level: d.level - 1, action: wolfFile(n, d.offer+1), delta: map[int32]int32{}}
		x.resolve()
		if x.stage != 0 || len(x.delta) > 0 {
			t.Fatal(q, "low level")
		}
		x.level++
		x.race = 0
		x.resolve()
		if (x.stage == 1) != (q == 167) {
			t.Fatal(q, "race")
		}
	}
	type event struct {
		npc    int32
		action string
		next   int32
	}
	for _, tc := range []struct {
		q             int32
		items         map[int32]int32
		steps         []event
		reward, count int32
		xp            int64
	}{
		{165, map[int32]int32{1160: 12}, []event{{20456, "kill", 2}, {30348, "talk", -1}}, 1060, 5, 1000},
		{166, map[int32]int32{1088: 1}, []event{{30143, "talk", 1}, {30143, "talk", 1}, {30135, "talk", 1}, {30139, "talk", 2}, {30130, "talk", -1}}, 57, 500, 500},
		{167, map[int32]int32{1076: 1}, []event{{30255, "30255-04.htm", -1}}, 57, 3000, 0},
		{167, map[int32]int32{1076: 1}, []event{{30255, "30255-03.htm", 2}, {30255, "30255-03.htm", 2}, {30210, "30210-02.htm", -1}}, 57, 22000, 0},
		{168, map[int32]int32{1153: 1}, []event{{30360, "talk", 2}, {30349, "talk", 3}, {30357, "talk", 3}, {30357, "talk", 3}, {30355, "talk", 4}, {30349, "talk", -1}}, 57, 820, 0},
		{169, map[int32]int32{1030: 2}, []event{{20105, "kill", 2}, {20025, "kill", 2}, {30145, "30145-08.htm", -1}}, 57, 17060, 0},
		{170, map[int32]int32{}, []event{{27022, "kill", 2}, {30305, "talk", -1}}, 57, 102680, 0},
	} {
		stage := int32(1)
		for _, e := range append(tc.steps, tc.steps[len(tc.steps)-1]) {
			x := dwarfStep{q: tc.q, n: e.npc, stage: stage, action: e.action, items: tc.items, delta: map[int32]int32{}, roll: func(n int) int { return n - 1 }}
			x.resolve()
			if x.stage != e.next {
				t.Fatal(tc.q, e, x.stage)
			}
			if stage < 0 && len(x.delta) != 0 {
				t.Fatal("repeated reward", tc.q)
			}
			if x.stage < 0 && stage > 0 {
				if x.xp != tc.xp {
					t.Fatal(tc.q, x.xp)
				}
				x.cleanup()
			}
			for k, v := range x.delta {
				tc.items[k] += v
				if tc.items[k] < 0 {
					t.Fatal(tc.q, k)
				}
			}
			stage = x.stage
		}
		if tc.items[tc.reward] != tc.count || tc.q == 169 && tc.items[31] != 1 {
			t.Fatal(tc.q, tc.items)
		}
	}
}
func TestDarkSharedNPCs(t *testing.T) {
	s := &play{game: &Game{}}
	s.game.darkPages = darkPages{8: {}, 103: {}, 168: {}}
	s.journal[8], s.journal[103], s.journal[168] = 2, 3, 3
	for npcID, want := range map[int32]int32{30144: 103, 30355: 168} {
		choices := s.darkOptions(&npc{data: &npcData{ID: npcID}})
		if len(choices) != 2 || choices[0].id != 8 || choices[1].id != want {
			t.Fatal(choices)
		}
	}
}
