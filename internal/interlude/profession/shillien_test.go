package profession

import (
	"maps"
	"testing"
)

func TestShillienBinding(t *testing.T) {
	q := mysticRules(t, 229)
	e := Request{Kind: "onTalk", NPC: 30417, Class: 32, Level: 39, Player: 1}
	first, err := q.apply(Progress{Stage: 6, Bag: map[int]int{3330: 1, 3326: 1, 3324: 1}}, e)
	must(t, err)
	if first.Stage != 6 || first.Bag[3029] != 1 || first.Bag[3330] != 0 {
		t.Fatal(first)
	}
	repeat, err := q.apply(first.Progress, e)
	must(t, err)
	if repeat.Page != "30417-06.htm" || !maps.Equal(repeat.Bag, first.Bag) {
		t.Fatal(repeat)
	}
	e.Kind, e.NPC, e.Action = "onEvent", 30110, "30110-08.htm"
	iker, err := q.apply(repeat.Progress, e)
	must(t, err)
	if iker.Stage != 7 || iker.Bag[3332] != 1 || iker.Bag[3331] != 1 || iker.Bag[3326] != 0 {
		t.Fatal(iker)
	}
	e.NPC, e.Action = 30633, "30633-02.htm"
	start, err := q.apply(iker.Progress, e)
	must(t, err)
	if start.Stage != 9 || start.Bag[3335] != 1 {
		t.Fatal(start)
	}
	// Re-enter with saved inventory and no temporary spawn or weapon flags.
	e.Kind, e.Action = "onTalk", ""
	retry, err := q.apply(start.Progress, e)
	must(t, err)
	if retry.World["_drevanulPrinceZeruel"] != true || !maps.Equal(retry.Bag, start.Bag) {
		t.Fatal(retry)
	}
	for _, weapons := range [][3]int{{0, 0, 0}, {3029, 0, 0}, {3029, 3029, 0}, {0, 3029, 3029}} {
		hit := Request{Kind: "onAttack", NPC: 27101, Class: 32, Level: 39, Player: 1, HP: 10, MaxHP: 20, World: retry.World}
		for _, weapon := range weapons[:2] {
			hit.Weapon = weapon
			r, err := q.apply(retry.Progress, hit)
			must(t, err)
			hit.World = r.World
		}
		hit.Kind, hit.Weapon = "onKill", weapons[2]
		win, err := q.apply(retry.Progress, hit)
		must(t, err)
		if win.World["_drevanulPrinceZeruel"] != false {
			t.Fatal("stale encounter", win)
		}
		if weapons[2] == 0 {
			if win.Stage != 9 || !maps.Equal(win.Bag, start.Bag) {
				t.Fatal(weapons, win)
			}
			continue
		}
		if win.Stage != 10 || win.Bag[3332] != 0 || win.Bag[3335] != 0 || win.Bag[3333] != 1 || win.Bag[3334] != 1 {
			t.Fatal(win)
		}
		e.Kind, e.NPC, e.Action = "onEvent", 30630, "30630-22.htm"
		checkShillienMark(t, q, win.Progress, e, 3307, 139796, 40000)
	}
}

func checkShillienMark(t *testing.T, q Rules, p Progress, e Request, mark, xp, sp int) {
	t.Helper()
	r, err := q.apply(p, e)
	must(t, err)
	if r.Stage != -1 || r.XP != xp || r.SP != sp || !maps.Equal(r.Bag, map[int]int{mark: 1}) {
		t.Fatal(r)
	}
	if _, err = q.apply(r.Progress, e); err == nil {
		t.Fatal("repeat mark", mark)
	}
}

func TestShillienGatesAndAlder(t *testing.T) {
	for _, tc := range []struct {
		id, npc, level int
		low, offer     string
	}{
		{219, 30476, 37, "30476-01.htm", "30476-03.htm"}, {229, 30630, 39, "30630-02.htm", "30630-05.htm"},
	} {
		q := mysticRules(t, tc.id)
		e := Request{Kind: "onTalk", NPC: tc.npc, Class: 32, Level: tc.level - 1, Player: 1}
		low, err := q.apply(Progress{}, e)
		must(t, err)
		e.Level++
		start, err := q.apply(Progress{}, e)
		must(t, err)
		if low.Page != tc.low || start.Page != tc.offer {
			t.Fatal(tc, low, start)
		}
	}
	q := mysticRules(t, 219)
	e := Request{Kind: "onTalk", NPC: 30476, Class: 32, Level: 37, Player: 1}
	r, err := q.apply(Progress{Stage: 9, Bag: map[int]int{3184: 1}}, e)
	must(t, err)
	if r.Stage != 10 || r.Bag[3184] != 0 {
		t.Fatal(r)
	}
	repeat, err := q.apply(r.Progress, e)
	must(t, err)
	if repeat.Page != "30476-10.htm" || repeat.Stage != 10 || len(repeat.Bag) != 0 {
		t.Fatal(repeat)
	}
	e.NPC = 30613
	alder, err := q.apply(repeat.Progress, e)
	must(t, err)
	if alder.Stage != 11 || alder.Bag[3185] != 1 {
		t.Fatal(alder)
	}
	e.NPC = 30476
	low, err := q.apply(Progress{Stage: 14, Bag: map[int]int{3187: 1, 3188: 1}}, e)
	must(t, err)
	e.Level++
	ok, err := q.apply(low.Progress, e)
	must(t, err)
	if low.Stage != 14 || ok.Stage != 15 || ok.Bag[3189] != 1 {
		t.Fatal(low, ok)
	}
	e.NPC = 30358
	checkShillienMark(t, q, Progress{Stage: 18, Bag: map[int]int{3190: 1, 3202: 1}}, e, 3172, 68183, 1750)
}

func TestShillienTrialDrops(t *testing.T) {
	fate, witch := mysticRules(t, 219), mysticRules(t, 229)
	for _, tc := range []struct {
		stage, npc, required, item, limit, chance, scale int
	}{
		{6, 20202, 3177, 3180, 10, 500000, 1000000},
		{6, 20193, 3177, 3181, 10, 600000, 1000000},
		{6, 20158, 3177, 3178, 10, 500000, 1000000},
		{6, 20230, 3177, 3182, 10, 300000, 1000000},
		{6, 20233, 3177, 3179, 10, 500000, 1000000},
		{17, 20554, 3193, 3194, 10, 1, 1},
		{17, 20600, 3193, 3195, 10, 1, 1},
		{17, 20270, 3193, 3196, 10, 1, 1},
		{17, 20582, 3193, 3197, 10, 1, 1},
		{17, 27079, 3199, 3200, 1, 1, 1},
		{2, 20557, 3310, 3311, 20, 1, 1},
		{2, 20565, 3310, 3313, 20, 1, 1},
		{2, 20577, 3310, 3312, 20, 5, 10},
		{2, 20579, 3310, 3312, 20, 6, 10},
		{2, 20582, 3310, 3312, 20, 7, 10},
		{6, 20601, 3328, 3329, 20, 5, 10},
	} {
		q := fate
		if tc.item >= 3300 {
			q = witch
		}
		check := func(count, roll, want int) {
			t.Helper()
			p := Progress{Stage: tc.stage, Bag: map[int]int{tc.required: 1, tc.item: count}}
			e := Request{Kind: "onKill", Class: 32, Level: 39, Player: 1, NPC: tc.npc, Roll: func(n int) int {
				if n != tc.scale {
					t.Fatal(tc, n)
				}
				return roll
			}}
			r, err := q.apply(p, e)
			must(t, err)
			if r.Bag[tc.item] != want {
				t.Fatal(tc, count, roll, r)
			}
		}
		check(tc.limit-1, tc.chance-1, tc.limit)
		check(tc.limit, 0, tc.limit)
		if tc.chance < tc.scale {
			check(tc.limit-1, tc.chance, tc.limit-1)
		}
	}
}
