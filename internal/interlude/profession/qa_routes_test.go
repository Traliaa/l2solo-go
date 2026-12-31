package profession

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Use the original pages from compile_trials.py, including intermediate
// links. The separate dwarf state machine is exercised by TestSmithObjectives.
func TestQASecondRoutes(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled trial rules and local dialogs")
	}
	pages := func(dir string) map[string]string {
		t.Helper()
		base := filepath.Join(root, dir)
		entries, err := os.ReadDir(base)
		must(t, err)
		out := map[string]string{}
		for _, f := range entries {
			if pageName.MatchString(f.Name()) {
				raw, err := os.ReadFile(filepath.Join(base, f.Name()))
				must(t, err)
				out[f.Name()] = string(raw)
			}
		}
		return out
	}
	for _, tc := range []struct {
		Second
		master, action int
		success        string
	}{
		{Second{4, 5, [3]int{212, 217, 226}}, 30109, 5, "30109-50.htm"},
		{Second{19, 20, [3]int{212, 218, 226}}, 30109, 20, "30109-66.htm"},
		{Second{32, 33, [3]int{212, 219, 229}}, 30474, 0, "30474-29.html"},
		{Second{45, 46, [3]int{211, 220, 223}}, 30513, 46, "30513-22.htm"},
	} {
		bag := map[int]int{57: 100000}
		for i, id := range tc.Quests {
			q := mysticRules(t, id)
			html := pages(strconv.Itoa(id))
			mark := tc.Proofs()[i]
			start := 35 + 2*i
			for _, level := range []int{start - 1, start} {
				step := q.Propose(Progress{Bag: bag}, Request{Class: tc.Parent, Level: level, Player: 1}, html, mark, func(int) bool { return true })
				if (step.NPC != 0) != (level == start) {
					t.Fatalf("class %d trial %d level %d: %+v", tc.Parent, id, level, step)
				}
			}
			bag[mark] = 1
		}
		html := pages(tc.Script())
		path := tc.TransferPath(html)
		page := tc.Response(40, bag)
		got, ok := Promotion(tc.master, tc.Parent, tc.action, 40, bag)
		if !ok || got != tc.Second || len(path) == 0 || path[len(path)-1] != strconv.Itoa(tc.action) || page != tc.success || html[page] == "" {
			t.Fatal("transfer", tc.Class, got, path, page)
		}
		if html[RevisitPage(tc.master, tc.Class, tc.Script(), "")] == "" {
			t.Fatal("missing revisit", tc.Class)
		}
	}
}
