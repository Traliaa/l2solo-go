package profession

import (
	"maps"
	"testing"
	"testing/fstest"
)

func TestHealerGupuReentry(t *testing.T) {
	q := mysticRules(t, 226)
	files := fstest.MapFS{
		"30658-06.htm": {Data: []byte(`<a action="bypass Script Q00226_TestOfTheHealer 30658-07.htm">`)},
		"30658-07.htm": {Data: []byte("done")},
	}
	for _, class := range []int{4, 19} {
		e := Request{Kind: "onTalk", NPC: 30658, Object: 123, Class: class, Level: 39, Player: 2}
		start := Progress{Stage: 8, Bag: map[int]int{2814: 1}}
		paid, _, err := q.Interact(files, start, e, Dialog{})
		must(t, err)
		if paid.Stage != 8 || !maps.Equal(paid.Bag, map[int]int{2813: 1}) {
			t.Fatal("exchange", paid)
		}
		reopen, d, err := q.Interact(files, paid.Progress, e, Dialog{})
		must(t, err)
		if !maps.Equal(reopen.Bag, paid.Bag) || reopen.Page != "30658-06.htm" {
			t.Fatal("duplicate statue", reopen)
		}
		link := e
		link.Kind, link.Action = "onEvent", "30658-07.htm"
		next, _, err := q.Interact(files, reopen.Progress, link, d)
		must(t, err)
		if next.Stage != 9 || next.Bag[2813] != 1 {
			t.Fatal(next)
		}
		if _, _, err = q.Interact(files, next.Progress, link, d); err == nil {
			t.Fatal("replayed link")
		}
		missing, err := q.apply(Progress{Stage: 8}, e)
		must(t, err)
		if len(missing.Bag) != 0 || missing.Page != "" {
			t.Fatal("free statue", missing)
		}
		declined, err := q.apply(Progress{Stage: 6, Vars: map[string]int{"gupu": 1}}, e)
		must(t, err)
		if declined.Stage != 9 {
			t.Fatal(declined)
		}
		for _, stage := range []int{10, 11, 18, 22, 23} {
			p := Progress{Stage: stage, Vars: map[string]int{"gupu": 1}, Bag: map[int]int{57: 5}}
			r, err := q.apply(p, e)
			must(t, err)
			if r.Stage != stage || r.Page != "30658-07.htm" || !maps.Equal(r.Bag, p.Bag) {
				t.Fatal("rewound trial", r)
			}
		}
	}
}

func TestKnightTrialWeapons(t *testing.T) {
	for _, tc := range []struct{ id, class, stage, mob, weapon, item int }{
		{212, 4, 2, 27119, 3027, 2635}, {212, 19, 2, 27119, 3027, 2635}, {218, 19, 18, 27077, 3026, 3159},
	} {
		q := mysticRules(t, tc.id)
		p := Progress{Stage: tc.stage, Bag: map[int]int{tc.weapon: 1}}
		if tc.id == 218 {
			p.Bag[3158] = 1
		}
		e := Request{Kind: "onKill", NPC: tc.mob, Class: tc.class, Level: 39, Player: 1}
		miss, err := q.apply(p, e)
		must(t, err)
		if miss.Stage != p.Stage || !maps.Equal(miss.Bag, p.Bag) {
			t.Fatal("weapon in bag", miss)
		}
		e.Weapon = tc.weapon
		win, err := q.apply(miss.Progress, e)
		must(t, err)
		if win.Stage != p.Stage+1 || win.Bag[tc.item] != 1 || tc.id == 218 && (win.Bag[3026] != 0 || win.Bag[3158] != 0) {
			t.Fatal("weapon equipped", win)
		}
		repeat, err := q.apply(win.Progress, e)
		must(t, err)
		if !maps.Equal(repeat.Bag, win.Bag) || repeat.Stage != win.Stage {
			t.Fatal("repeated credit", repeat)
		}
	}
}

func TestKnightTrialMarks(t *testing.T) {
	for _, tc := range []struct {
		id, class, start, level, stage, end, item, mark, xp, sp int
		low, offer                                              string
	}{
		{212, 4, 30109, 35, 18, 30109, 2634, 2633, 79832, 3750, "30109-01.htm", "30109-03.htm"},
		{212, 19, 30109, 35, 18, 30109, 2634, 2633, 79832, 3750, "30109-01.htm", "30109-03.htm"},
		{217, 4, 30191, 37, 23, 30031, 2744, 2734, 39571, 2500, "30191-01.htm", "30191-03.htm"},
		{218, 19, 30460, 37, 21, 30460, 3142, 3140, 104591, 11250, "30460-02.htm", "30460-03.htm"},
		{226, 4, 30473, 39, 23, 30473, 2813, 2820, 134839, 50000, "30473-02.htm", "30473-03.htm"},
		{226, 19, 30473, 39, 23, 30473, 0, 2820, 118304, 26250, "30473-02.htm", "30473-03.htm"},
	} {
		q := mysticRules(t, tc.id)
		e := Request{Kind: "onTalk", NPC: tc.start, Class: tc.class, Level: tc.level - 1, Player: 2}
		low, err := q.apply(Progress{}, e)
		must(t, err)
		e.Level++
		offer, err := q.apply(Progress{}, e)
		must(t, err)
		if low.Page != tc.low || offer.Page != tc.offer {
			t.Fatal(tc.id, low, offer)
		}
		e.Level, e.NPC = 39, tc.end
		p := Progress{Stage: tc.stage, Bag: map[int]int{}}
		if tc.item != 0 {
			p.Bag[tc.item] = 1
		}
		if tc.item == 2813 {
			e.Kind, e.Action = "onEvent", "30473-09.htm"
		}
		done, err := q.apply(p, e)
		must(t, err)
		if done.Stage != -1 || !maps.Equal(done.Bag, map[int]int{tc.mark: 1}) || done.XP != tc.xp || done.SP != tc.sp {
			t.Fatal(tc, done)
		}
		if _, err = q.apply(done.Progress, e); err == nil {
			t.Fatal("duplicate mark", tc.mark)
		}
	}
}

func TestKnightTrialRespawnAfterLogin(t *testing.T) {
	for _, tc := range []struct {
		id, class, stage, npc, target int
		kind, effect                  string
	}{
		{212, 19, 8, 20144, 30656, "onKill", "addSpawn"},
		{217, 4, 2, 20013, 27121, "onKill", "addSpawn"},
		{226, 4, 11, 30674, 27123, "onTalk", "addSpawn"},
		{226, 19, 14, 30661, 27124, "onTalk", "checkSpawn"},
		{226, 19, 16, 30661, 27125, "onTalk", "checkSpawn"},
		{226, 19, 18, 30661, 27127, "onTalk", "checkSpawn"},
	} {
		q := mysticRules(t, tc.id)
		r, err := q.apply(Progress{Stage: tc.stage}, Request{Kind: tc.kind, Class: tc.class, NPC: tc.npc, Player: 1, Level: 39, Roll: func(int) int { return 0 }})
		must(t, err)
		found := false
		for _, fx := range r.Effects {
			if fx.Name == tc.effect && fx.Args[0] == tc.target {
				found = true
			}
		}
		if !found || r.Stage != tc.stage {
			t.Fatal(tc, r)
		}
	}
}
