package profession

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func mysticRules(t *testing.T, id int) Rules {
	t.Helper()
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled trial rules")
	}
	raw, err := os.ReadFile(filepath.Join(root, fmt.Sprintf("%d.json", id)))
	must(t, err)
	q, err := ReadRules(raw)
	must(t, err)
	return q
}

func TestMysticLevelGates(t *testing.T) {
	for _, c := range []struct {
		id, class, npc, stage, level int
		action                       string
		before, after                map[int]int
	}{
		{214, 11, 30461, 18, 36, "", map[int]int{2676: 1, 2678: 1, 2698: 1}, map[int]int{2677: 1}},
		{215, 15, 30362, 12, 36, "", nil, nil},
		{217, 11, 30657, 11, 38, "30657-03.htm", map[int]int{2739: 1}, map[int]int{2737: 1, 2738: 1}},
		{217, 4, 30657, 11, 38, "30657-03.htm", map[int]int{2739: 1}, map[int]int{2737: 1, 2738: 1}},
		{218, 26, 30371, 13, 38, "", map[int]int{3148: 1}, map[int]int{3147: 1}},
		{218, 19, 30371, 13, 38, "", map[int]int{3148: 1}, map[int]int{3147: 1}},
		{219, 39, 30476, 14, 38, "", map[int]int{3187: 1, 3188: 1}, map[int]int{3189: 1}},
	} {
		t.Run(fmt.Sprintf("%d/%d", c.id, c.class), func(t *testing.T) {
			q := mysticRules(t, c.id)
			p := Progress{Stage: c.stage, Bag: c.before}
			e := Request{Kind: "onTalk", NPC: c.npc, Class: c.class, Level: c.level - 1, Player: 7, Action: c.action}
			if e.Action != "" {
				e.Kind = "onEvent"
			}
			low, err := q.apply(p, e)
			must(t, err)
			if low.Stage != c.stage || !maps.Equal(low.Bag, c.before) {
				t.Fatal(low)
			}
			e.Level++
			next, err := q.apply(low.Progress, e)
			must(t, err)
			if next.Stage != c.stage+1 || !maps.Equal(next.Bag, c.after) {
				t.Fatal(next)
			}
		})
	}
}

func TestSummonerLaraSources(t *testing.T) {
	q := mysticRules(t, 230)
	for _, class := range []int{11, 26, 39} {
		for _, level := range []int{38, 39} {
			start, err := q.apply(Progress{}, Request{Kind: "onTalk", NPC: 30634, Class: class, Level: level, Player: 7})
			must(t, err)
			if start.Page != fmt.Sprintf("30634-%02d.htm", level-36) {
				t.Fatal(class, level, start)
			}
		}
	}
	for i, pair := range [][2][2]int{
		{{20555, 3338}, {20577, 3337}},
		{{20600, 3339}, {20563, 3340}},
		{{20552, 3342}, {20267, 3341}},
		{{20553, 3345}, {20192, 3343}},
		{{20089, 3344}, {20176, 3346}},
	} {
		p := Progress{Stage: 2, Vars: map[string]int{"Lara": i + 1}, Bag: map[int]int{3347 + i: 1}}
		e := Request{Kind: "onKill", Class: 11, Level: 39, Player: 7, Roll: func(int) int { return 0 }}
		for _, source := range pair {
			e.NPC = source[0]
			p.Bag[source[1]] = 29
			for range 2 {
				r, err := q.apply(p, e)
				must(t, err)
				if r.Bag[source[1]] != 30 {
					t.Fatal(i, source, r)
				}
				p = r.Progress
			}
		}
		e.Kind, e.NPC = "onTalk", 30063
		r, err := q.apply(p, e)
		must(t, err)
		if r.Stage != 3 || r.Vars["Lara"] != 0 || !maps.Equal(r.Bag, map[int]int{3353: 2}) {
			t.Fatal(i, r)
		}
		repeat, err := q.apply(r.Progress, e)
		must(t, err)
		if !maps.Equal(repeat.Bag, r.Bag) {
			t.Fatal("duplicate arcana", repeat)
		}
	}
}
