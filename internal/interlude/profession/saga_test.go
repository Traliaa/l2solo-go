package profession

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSagaPack(t *testing.T) {
	root := os.Getenv("LW_SAGA_FIXTURES")
	if root == "" {
		t.Skip("requires private classes and sagas directories")
	}
	for id := 70; id <= 98; id++ {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(root, "classes", fmt.Sprintf("Q%05d_*.java", id)))
			if err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
			src, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			q, err := ParseSaga(id, src)
			if err != nil {
				t.Fatal(err)
			}
			script := strings.TrimSuffix(filepath.Base(files[0]), ".java")
			for _, marks := range []bool{false, true} {
				runSaga(t, q, marks, true, func(page, action string) {
					b, err := os.ReadFile(filepath.Join(root, "sagas", script, page+".htm"))
					if err != nil {
						t.Fatal(err)
					}
					if action != "" && !strings.Contains(string(b), "Script "+script+" "+action+"\"") {
						t.Fatalf("missing link %s %s", page, action)
					}
				})
			}
		})
	}
}
func TestSaga(t *testing.T) {
	q := Saga{ID: 70, From: 5, To: 90, Mob: [3]int{900, 901, 902}}
	for i := range q.NPC {
		q.NPC[i] = 100 + i
		q.Item[i] = 200 + i
	}
	for _, marks := range []bool{true, false} {
		runSaga(t, q, marks, false, func(string, string) {})
	}
	for _, id := range []int{69, 70, 99, 100} {
		if _, err := ParseSaga(id, nil); err == nil {
			t.Fatal(id)
		}
	}
}
func runSaga(t *testing.T, q Saga, marks, private bool, check func(string, string)) {
	t.Helper()
	now := time.Unix(1000, 0)
	state := Trial{Class: q.From, Base: q.From, Level: 75, Bag: map[int]int{}, Subclass: marks}
	var labDB *lab
	if private && !marks {
		labDB = openLab(t, q.From, 931275828, state.Bag)
	}
	var xp int
	next := func(e Event, ok bool) {
		t.Helper()
		e.Now = now
		old := maps.Clone(state.Bag)
		r, got := q.Next(state, e)
		if got != ok || !maps.Equal(old, state.Bag) {
			t.Fatalf("stage %d page %s event %+v accepted=%t", state.Stage, state.Page, e, got)
		}
		if !got {
			return
		}
		if e.Action != "" {
			check(state.Page, e.Action)
		}
		if r.Page != "" {
			check(r.Page, "")
		}
		if labDB != nil && (r.Stage != state.Stage || r.Kills != state.Kills || !maps.Equal(r.Bag, state.Bag)) {
			labDB.save(q.ID, Progress{Stage: state.Stage, Bag: state.Bag}, Transition{Progress: Progress{Stage: r.Stage, Bag: r.Bag, Vars: map[string]int{"kills": r.Kills}}, XP: r.XP})
			if r.Stage == -1 {
				labDB.db.SetMaxIdleConns(0)
				var class int
				var total int64
				must(t, labDB.db.QueryRowContext(t.Context(), "SELECT class_id,xp FROM interlude_characters WHERE object_id=$1", labDB.id).Scan(&class, &total))
				if class != q.To || total != 931275828+2299404 {
					t.Fatal(class, total)
				}
			}
		}
		state = r.Trial
		xp += r.XP
	}
	talk := func(i int, actions ...string) {
		t.Helper()
		e := Event{NPC: q.NPC[i], Owned: true}
		next(e, true)
		for _, a := range actions {
			e.Action = a
			next(e, true)
		}
	}
	state.Class = 0
	next(Event{NPC: q.NPC[0]}, false)
	state.Class = q.From
	talk(0, "0-1")
	next(Event{NPC: q.NPC[0], Action: "accept"}, false)
	state.Level = 76
	talk(0, "0-1", "accept")
	talk(2, "2-1")
	talk(1, "1-3")
	next(Event{NPC: q.NPC[1]}, false)
	state.Bag[q.Item[0]] = 1
	labDB.prerequisite(q.Item[0])
	if q.Item[11] != 0 {
		talk(1)
		next(Event{NPC: q.NPC[1], Action: "1-4"}, false)
		state.Bag[q.Item[11]] = 1
		labDB.prerequisite(q.Item[11])
	}
	talk(1, "1-4")
	talk(2, "2-2")
	talk(5, "5-1")
	for i := 0; i < 10; i++ {
		if state.Stage != 6 {
			t.Fatal(state)
		}
		next(Event{Kill: 27214 + i%3}, true)
	}
	talk(6, "6-1")
	talk(7, "7-1")
	next(Event{Kill: q.Mob[0]}, false)
	next(Event{Kill: q.Mob[0], Owned: true, Group: true}, false)
	now = now.Add(300 * time.Second)
	next(Event{Kill: q.Mob[0], Owned: true}, false)
	talk(7, "7-1")
	next(Event{Kill: q.Mob[0], Owned: true}, true)
	talk(7, "7-2")
	if marks {
		talk(3, "3-5", "3-6")
	} else {
		talk(3, "3-5", "3-7")
	}
	talk(3)
	next(Event{NPC: q.NPC[3], Action: "3-8"}, false)
	state.Bag[q.Item[2]] = 1
	labDB.prerequisite(q.Item[2])
	talk(3, "3-8")
	talk(8, "8-1")
	talk(11, "11-9")
	if marks {
		for i := 0; i < 175; i++ {
			next(Event{Kill: 21646, Marks: 4}, true)
		}
		if !state.Enemy.IsZero() || state.Bag[q.Item[3]] != 700 {
			t.Fatal(state)
		}
		next(Event{Kill: 21651}, true)
		if state.Bag[q.Item[3]] != 680 {
			t.Fatal(state)
		}
		next(Event{Kill: 21646, Marks: 1}, false)
		next(Event{Kill: q.Mob[1], Owned: true}, true)
	} else {
		next(Event{Kill: 18212}, true)
	}
	talk(9, "9-1")
	talk(10, "10-1")
	for i := 0; i < 15; i++ {
		next(Event{NPC: q.NPC[4], Owned: true}, false)
		next(Event{Hit: q.Mob[2], Owned: true}, true)
	}
	next(Event{NPC: q.NPC[4]}, false)
	talk(4, "4-1", "4-3")
	talk(10, "10-2")
	if marks {
		state.Level = 75
	}
	talk(0, "0-2")
	if marks {
		talk(0)
		if state.Stage != 20 || xp != 0 {
			t.Fatal(state)
		}
		state.Level = 76
		talk(0)
	}
	if state.Stage != -1 || state.Class != q.To || (!marks && state.Base != q.To) || (marks && state.Base != q.From) || xp != 2299404 || !maps.Equal(state.Bag, map[int]int{57: 5000000, 6622: 1}) {
		t.Fatal(state, xp)
	}
	state.Class = q.From
	next(Event{NPC: q.NPC[0], Action: "0-2"}, false)
	next(Event{NPC: q.NPC[0]}, false)
}
