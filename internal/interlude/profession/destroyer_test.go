package profession

import (
	"maps"
	"testing"
)

func TestGloryRepeatLetters(t *testing.T) {
	q := mysticRules(t, 220)
	for _, tc := range []struct {
		giver, chief, letter, token, scepter int
		action, reminder                     string
		trophies                             map[int]int
	}{
		{30515, 30615, 3228, 3223, 3211, "30515-02.htm", "30515-04.htm", map[int]int{3221: 1, 3222: 1}},
		{30515, 30616, 3229, 3225, 3212, "30515-05.htm", "30515-07.htm", map[int]int{3224: 4}},
		{30501, 30617, 3231, 3227, 3214, "30501-05.htm", "30501-07.htm", map[int]int{3226: 3}},
		{30501, 30619, 3230, 3233, 3213, "30501-02.htm", "30501-04.htm", map[int]int{3234: 30}},
	} {
		p := Progress{Stage: 4, Bag: map[int]int{3210: 1, tc.token: 1}}
		e := Request{Kind: "onEvent", Action: tc.action, NPC: tc.giver, Class: 45, Level: 37, Player: 1}
		repeat, err := q.apply(p, e)
		must(t, err)
		if !maps.Equal(p.Bag, repeat.Bag) || repeat.Page != tc.reminder {
			t.Fatal("second letter", tc, repeat)
		}
		// Simulate a saved duplicate from before the fix. Java checks the
		// letter before the glove and requires exactly two heads at Burai.
		p.Bag[tc.letter] = 1
		p.Bag[tc.token] = 2
		maps.Copy(p.Bag, tc.trophies)
		e.Kind, e.Action, e.NPC = "onTalk", "", tc.chief
		turn, err := q.apply(p, e)
		must(t, err)
		if !maps.Equal(turn.Bag, map[int]int{3210: 1, tc.scepter: 1}) || p.Bag[tc.token] != 2 || p.Bag[tc.letter] != 1 {
			t.Fatal("stale hand-in", tc, turn)
		}
		again, err := q.apply(turn.Progress, e)
		must(t, err)
		if !maps.Equal(turn.Bag, again.Bag) {
			t.Fatal("duplicate scepter", tc, again)
		}
	}
}

func TestDestroyerTrialStages(t *testing.T) {
	apply := func(q Rules, p Progress, kind string, npc, level int) Transition {
		t.Helper()
		r, err := q.apply(p, Request{Kind: kind, NPC: npc, Level: level, Class: 45, Player: 1, Roll: func(int) int { return 0 }})
		must(t, err)
		return r
	}
	for _, tc := range []struct {
		id, npc, level int
		low, offer     string
	}{
		{211, 30644, 35, "30644-01.htm", "30644-03.htm"},
		{220, 30514, 37, "30514-02.htm", "30514-03.htm"},
		{223, 30624, 39, "30624-02.htm", "30624-04.htm"},
	} {
		q := mysticRules(t, tc.id)
		if apply(q, Progress{}, "onTalk", tc.npc, tc.level-1).Page != tc.low || apply(q, Progress{}, "onTalk", tc.npc, tc.level).Page != tc.offer {
			t.Fatal("level gate", tc.id)
		}
	}
	challenger := mysticRules(t, 211)
	for _, tc := range []struct{ stage, mob int }{{7, 27113}, {10, 27114}} {
		r := apply(challenger, Progress{Stage: tc.stage}, "onKill", tc.mob, 36)
		if r.Stage != tc.stage || len(r.Bag) != 0 || len(r.Effects) != 1 || r.Effects[0].Name != "addSpawn" || r.Effects[0].Args[0] != 30646 {
			t.Fatal("Raldo after reconnect", r)
		}
	}
	low := apply(challenger, Progress{Stage: 8}, "onTalk", 30535, 35)
	if low.Stage != 8 || apply(challenger, low.Progress, "onTalk", 30535, 36).Stage != 9 {
		t.Fatal("Filaur gate")
	}
	glory := mysticRules(t, 220)
	for _, tc := range []struct {
		stage, mob, item, limit int
		items                   map[int]int
	}{
		{1, 20192, 3206, 10, map[int]int{3205: 10, 3207: 10}},
		{1, 20550, 3207, 10, map[int]int{3205: 10, 3206: 10}},
		{1, 20563, 3205, 10, map[int]int{3206: 10, 3207: 10}},
		{6, 20588, 3219, 20, map[int]int{3218: 20}},
		{6, 20602, 3218, 20, map[int]int{3219: 20}},
	} {
		tc.items[tc.item] = tc.limit - 1
		r := apply(glory, Progress{Stage: tc.stage, Bag: tc.items}, "onKill", tc.mob, 37)
		if r.Stage != tc.stage+1 || r.Bag[tc.item] != tc.limit {
			t.Fatal(tc, r)
		}
		again := apply(glory, r.Progress, "onKill", tc.mob, 37)
		if !maps.Equal(r.Bag, again.Bag) {
			t.Fatal("excess drop", tc, again)
		}
	}
	champion := mysticRules(t, 223)
	r := apply(champion, Progress{Stage: 10, Bag: map[int]int{3291: 99}}, "onKill", 20551, 39)
	if r.Stage != 11 || r.Bag[3291] != 100 || r.Bag[3292] != 0 {
		t.Fatal("ratman", r)
	}
	r = apply(champion, Progress{Stage: 12, Bag: map[int]int{3285: 1, 3291: 99, 3292: 99}}, "onKill", 20582, 39)
	if r.Stage != 13 || r.Bag[3292] != 100 || r.Bag[3291] != 99 {
		t.Fatal("fang", r)
	}
	r = apply(champion, r.Progress, "onTalk", 30196, 39)
	if r.Stage != 14 || r.Bag[3292] != 0 || r.Bag[3286] != 1 {
		t.Fatal("Mouen", r)
	}
	for _, tc := range []struct {
		q                              Rules
		stage, npc, item, mark, xp, sp int
	}{
		{challenger, 10, 30646, 2632, 2627, 72394, 11250},
		{glory, 11, 30565, 3237, 3203, 91457, 2500},
		{champion, 14, 30624, 3286, 3276, 117454, 25000},
	} {
		done := apply(tc.q, Progress{Stage: tc.stage, Bag: map[int]int{tc.item: 1}}, "onTalk", tc.npc, 39)
		if done.Stage != -1 || done.Bag[tc.mark] != 1 || done.Bag[tc.item] != 0 || done.XP != tc.xp || done.SP != tc.sp {
			t.Fatal("reward", done)
		}
		if _, err := tc.q.apply(done.Progress, Request{Kind: "onTalk", NPC: tc.npc, Class: 45, Level: 39, Player: 1}); err == nil {
			t.Fatal("duplicate mark", tc.mark)
		}
	}
}
