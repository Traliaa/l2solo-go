package interlude

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestQARosterContract(t *testing.T) {
	script, err := os.ReadFile("../../scripts/world_one_qa.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(qaPaths) != 5 {
		t.Fatal(len(qaPaths))
	}
	for i, r := range qaPaths {
		row := fmt.Sprintf("(%d,'%s','%s',%d,", i+1, r.login, r.name, r.starter)
		if strings.Count(string(script), row) != 1 {
			t.Fatal(row)
		}
		for j, other := range qaPaths {
			for _, class := range []int32{other.starter, other.first, other.second} {
				if r.accepts(class) != (i == j) {
					t.Fatal(r, class)
				}
			}
		}
	}
}

func TestQACutoff(t *testing.T) {
	for _, r := range qaPaths {
		for _, tc := range []struct {
			class, level int32
			reason       string
			stop         bool
		}{
			{r.second, 49, "progress", false}, {r.second, 50, "complete", true},
			{r.second, 51, "complete", true}, {r.first, 50, "missing_transfer", true},
			{-1, 1, "unexpected_class", true},
		} {
			var w qaWatch
			reason, stop := w.observe(time.Unix(1, 0), r, qaProgress{class: tc.class, level: tc.level})
			if reason != tc.reason || stop != tc.stop {
				t.Fatal(r, tc, reason, stop)
			}
		}
	}
}

func TestQAStallWindows(t *testing.T) {
	r := qaPaths[0]
	now := time.Unix(1, 0)
	var w qaWatch
	p := qaProgress{class: r.starter, level: 19, quest: r.quest}
	w.observe(now, r, p)
	if reason, stop := w.observe(now.Add(time.Second), r, p); reason != "" || stop {
		t.Fatal(reason, stop)
	}
	now = now.Add(qaInterval)
	if reason, stop := w.observe(now, r, p); reason != "no_progress" || stop {
		t.Fatal(reason, stop)
	}
	p.level = 20
	p.stage++
	w.observe(now, r, p)
	if w.attempts != 0 {
		t.Fatal("stage failed to reset")
	}
	key := p.key(7, "transfer_stalled")
	for i := 1; i <= qaLimit; i++ {
		now = now.Add(qaInterval)
		p.xp++
		reason, stop := w.observe(now, r, p)
		if stop != (i == qaLimit) || p.key(7, reason) != key || p.key(8, reason) == key {
			t.Fatal(i, reason, stop)
		}
	}
}

func TestQAKnightObjectiveAndReadmission(t *testing.T) {
	r := qaPaths[0]
	p := qaProgress{class: r.starter, level: 20, quest: 402, stage: 1}
	bag := map[int32]int32{}
	count := func(id int32) int32 { return bag[id] }
	now := time.Unix(1, 0)
	var w qaWatch
	progress := func() {
		t.Helper()
		now = now.Add(qaInterval)
		p.goal = qaObjective(402, p.stage, count)
		if reason, stop := w.observe(now, r, p); reason != "progress" || stop || w.attempts != 0 {
			t.Fatal(reason, stop, p, w)
		}
	}
	progress()
	for i, quota := range []int32{10, 12, 20} {
		mark := 1168 + int32(i)*2
		bag[mark] = 1
		progress()
		for n := int32(1); n <= quota; n++ {
			bag[mark+1] = n
			progress()
		}
		delete(bag, mark)
		delete(bag, mark+1)
		bag[1162+int32(i)] = 1
		progress()
		if p.goal.completed != int32(i+1) || p.goal.collected != 0 {
			t.Fatal(p)
		}
	}
	now = now.Add(qaInterval)
	w.observe(now, r, p)
	if w.attempts != 1 {
		t.Fatal(w)
	}
	// A fresh worker reloads committed items, not the previous window.
	w = qaWatch{}
	progress()
	if w.last.goal.completed != 3 {
		t.Fatal(w)
	}
	bag = map[int32]int32{1161: 1}
	p.stage = 0
	progress()
	if !w.last.goal.proof {
		t.Fatal(w)
	}
}

func TestQAOnlyActiveObjectiveExtendsWindow(t *testing.T) {
	for _, tc := range []struct {
		slot               int
		stage, item, other int32
	}{
		{0, 1, 1169, 1171}, {1, 1, 1205, 1206}, {1, 4, 1206, 1205},
		{2, 1, 1238, 1241}, {2, 4, 1241, 1238}, {2, 4, 1242, 1238},
		{3, 1, 1578, 1591}, {3, 1, 1580, 1591}, {3, 3, 1591, 1580}, {3, 6, 8544, 1591},
		{4, 1, 1636, 1640}, {4, 1, 1637, 1640}, {4, 5, 1640, 1636},
	} {
		r := qaPaths[tc.slot]
		bag := map[int32]int32{1168: 1}
		count := func(id int32) int32 { return bag[id] }
		var w qaWatch
		now := time.Unix(1, 0)
		p := qaProgress{class: r.starter, level: 20, quest: r.quest, stage: tc.stage}
		observe := func() (string, bool) {
			now = now.Add(qaInterval)
			p.goal = qaObjective(p.quest, p.stage, count)
			return w.observe(now, r, p)
		}
		observe()
		observe()
		observe()
		bag[tc.item]++
		if reason, stop := observe(); stop || reason != "progress" || w.attempts != 0 {
			t.Fatal(tc, w)
		}
		for i := 1; i <= qaLimit; i++ {
			bag[tc.other]++
			bag[57] += 100
			p.xp++
			if reason, stop := observe(); reason != "transfer_stalled" || stop != (i == qaLimit) {
				t.Fatal(tc, i, w)
			}
		}
	}
}

func TestQAOrcRepeatedBlood(t *testing.T) {
	r := qaPaths[3]
	p := qaProgress{level: 20, class: 44, quest: 414, stage: 1}
	var w qaWatch
	now := time.Unix(1, 0)
	for i, blood := range []int32{5, 0, 5, 0} {
		p.goal = qaGoal{collected: blood}
		_, stop := w.observe(now, r, p)
		if stop != (i == 3) {
			t.Fatal(i, w)
		}
		now = now.Add(qaInterval)
	}
}

func TestQAFutureProfession(t *testing.T) {
	first, second := fmt.Errorf("first"), fmt.Errorf("second")
	for _, r := range qaPaths {
		for _, tc := range []struct {
			class, level int32
			want         error
		}{
			{r.starter, 1, nil}, {r.starter, 18, nil}, {r.starter, 19, first},
			{r.first, 20, nil}, {r.first, 34, nil}, {r.first, 35, second}, {r.first, 49, second},
			{r.second, 40, nil},
		} {
			if got := (qaGaps{first, second}).required(r, qaProgress{class: tc.class, level: tc.level}); got != tc.want {
				t.Fatal(r, tc, got)
			}
		}
		if got := (qaGaps{second: second}).required(r, qaProgress{class: r.starter, level: 20}); got != nil {
			t.Fatal(r, got)
		}
	}
}

func TestQAMissingBypass(t *testing.T) {
	c := qaMissing(30103, 1, "npc_100_Buy 10")
	if c != qaMissing(30103, 1, "npc_200_Buy 10") || c == qaMissing(30103, 1, "npc_100_Buy 11") || c.kind != "Buy" || c.ordinal != 2 {
		t.Fatal(c)
	}
	other := qaMissing(30103, 1, "Script private-dialogue")
	if strings.Contains(fmt.Sprint(other), "private-dialogue") {
		t.Fatal("dialogue stored")
	}
	var w qaWatch
	p := qaProgress{class: 0, level: 20, quest: 402, stage: 1}
	now := time.Unix(1, 0)
	w.observe(now, qaPaths[0], p)
	for i := 1; i <= qaLimit; i++ {
		if n, stop := w.miss(c); n != i || stop != (i == qaLimit) {
			t.Fatal(n, stop)
		}
	}
	if n, stop := w.miss(other); n != 1 || stop {
		t.Fatal(n, stop)
	}
	p.goal.collected++
	w.observe(now, qaPaths[0], p)
	if n, stop := w.miss(c); n != 1 || stop {
		t.Fatal(n, stop)
	}
}

func TestQASmithAssignments(t *testing.T) {
	for _, tc := range []struct {
		quest int32
		steps [][]int32
	}{
		{221, [][]int32{
			{3246}, {3252}, {-3252, 3258}, {3253}, {3255}, {-3255, 3254}, {-3253, -3254, 3259},
			{3263}, {-3263, 3260}, {3257}, {-3257, 3261}, {3256}, {-3256, 3262},
			{-3246, -3258, -3259, -3260, -3261, -3262, 3241}, {3242}, {3428}, {-3428, 3244},
			{3264}, {3265}, {3266}, {-3264, -3265, -3266, 3267}, {-3267, 3243},
		}},
		{231, [][]int32{
			{2869}, {2870}, {-2869, -2870, 2868}, {-2868, 2864},
			{2871}, {-2871, 2916}, {-2916, 2872}, {-2872, 2866},
			{2873}, {-2873, 2875}, {2876}, {2877}, {2878}, {-2875, -2876, -2877, -2878, 2874}, {-2874, 2865},
		}},
	} {
		bag := map[int32]int32{}
		count := func(id int32) int32 { return bag[id] }
		now := time.Unix(1, 0)
		var w qaWatch
		p := qaProgress{class: 56, level: 40, quest: tc.quest, stage: 1}
		observe := func() (string, bool) {
			now = now.Add(qaInterval)
			p.goal = qaObjective(tc.quest, 1, count)
			return w.observe(now, qaPaths[4], p)
		}
		observe()
		for _, step := range tc.steps {
			old := p.goal
			for _, id := range step {
				if id < 0 {
					delete(bag, -id)
				} else {
					bag[id]++
				}
			}
			if reason, stop := observe(); reason != "progress" || stop || old.advances(p.goal) {
				t.Fatal(tc.quest, step, old, p.goal, reason, stop)
			}
		}
		if qaObjective(tc.quest, 0, count) != (qaGoal{}) {
			t.Fatal("inactive trial", tc.quest)
		}
	}
}

func TestQASmithAssignmentLossIsNotProgress(t *testing.T) {
	for _, tc := range []struct{ quest, marker, item int32 }{
		{221, 3264, 3265}, {231, 2875, 2876},
	} {
		bag := map[int32]int32{tc.marker: 1, tc.item: 4, 57: 5000, 1867: 100}
		var w qaWatch
		p := qaProgress{class: 56, level: 40, quest: tc.quest, stage: 1}
		for i := 0; i <= qaLimit; i++ {
			p.goal = qaObjective(tc.quest, 1, func(id int32) int32 { return bag[id] })
			reason, stop := w.observe(time.Unix(1, 0).Add(time.Duration(i)*qaInterval), qaPaths[4], p)
			if i > 0 && (reason != "transfer_stalled" || stop != (i == qaLimit)) {
				t.Fatal(tc.quest, i, reason, stop)
			}
			bag[tc.marker] = int32(i % 2)
			bag[57] -= 50
			bag[1867]++
		}
	}
}

func TestQASmithQuotas(t *testing.T) {
	for _, tc := range []struct{ quest, stage, marker, item, limit int32 }{
		{216, 5, 3127, 3128, 30}, {216, 5, 3129, 3132, 70}, {216, 5, 3135, 3136, 70},
		{221, 1, 3264, 3265, 20}, {221, 7, 0, 3274, 10}, {231, 1, 2875, 2878, 10},
	} {
		bag := map[int32]int32{tc.item: tc.limit - 1, 57: 999}
		count := func(id int32) int32 { return bag[id] }
		goal := func() qaGoal { return qaObjective(tc.quest, tc.stage, count) }
		if tc.marker != 0 && goal().collected != 0 {
			t.Fatal(tc)
		}
		bag[tc.marker] = 1
		before := goal()
		bag[tc.item]++
		full := goal()
		if !full.advances(before) || full.collected != tc.limit {
			t.Fatal(tc, before, full)
		}
		bag[tc.item]++
		bag[57]++
		if goal() != full {
			t.Fatal(tc, goal())
		}
	}
}
