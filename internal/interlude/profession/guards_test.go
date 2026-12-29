package profession

import (
	"testing"
	"testing/fstest"
)

func TestTransfers(t *testing.T) {
	if len(routes) != 29 {
		t.Fatal(len(routes))
	}
	seen := map[int]bool{}
	for _, r := range routes {
		if seen[r.Class] {
			t.Fatal(r)
		}
		seen[r.Class] = true
		bag := map[int]int{}
		for _, q := range r.Quests {
			bag[proofs[q].mark] = 1
		}
		action := r.Class
		if r.Script() == "DarkElfChange2" {
			for action = 0; action < 7 && actionClass(r.Script(), action) != r.Class; action++ {
			}
		}
		npc := masters[r.Script()][0]
		verify := func(master, parent, act, lv int, want bool) {
			t.Helper()
			got, ok := Promotion(master, parent, act, lv, bag)
			if ok != want || ok && got != r {
				t.Fatal(r, got, master, parent, act, lv)
			}
		}
		verify(npc, r.Parent, action, 40, true)
		verify(0, r.Parent, action, 40, false)
		verify(npc, r.Class, action, 40, false)
		verify(npc, r.Parent, -1, 40, false)
		verify(npc, r.Parent, action, 39, false)
		for k := range bag {
			bag[k] = 0
			verify(npc, r.Parent, action, 40, false)
			bag[k] = 1
		}
	}
	for _, pair := range classes {
		if !seen[pair[0]] {
			t.Fatal(pair)
		}
	}
}
func TestDialogGuard(t *testing.T) {
	q, err := ReadRules([]byte(`{"script":"Trial","addStartNpc":[1],"addTalkId":[1],"events":{"onTalk":{"op":"block","args":[{"op":"return","args":[{"op":"s:1-01.htm"}]}]},"onKill":{"op":"block"},"onEvent":{"op":"block","args":[{"op":"call:st.startQuest"}]}}}`))
	must(t, err)
	files := fstest.MapFS{"1-01.htm": {Data: []byte(`<a action="bypass Script Trial start">Go</a>`)}}
	p := Progress{}
	e := Request{Kind: "onTalk", NPC: 1, Object: 2, Player: 3, Class: 11, Level: 35}
	_, d, err := q.Interact(files, p, e, Dialog{})
	must(t, err)
	e.Kind = "onEvent"
	e.Action = "start"
	r, _, err := q.Interact(files, p, e, d)
	must(t, err)
	if r.Stage != 1 {
		t.Fatal(r)
	}
	for i := range 7 {
		x := e
		state := p
		switch i {
		case 0:
			x.Action = "finish"
		case 1:
			x.Object++
		case 2:
			x.Player++
		case 3:
			x.Level--
		case 4:
			x.Class = 54
		case 5:
			state.Stage = r.Stage
		case 6:
			state.Stage = -1
		}
		if _, _, err = q.Interact(files, state, x, d); err == nil {
			t.Fatal("stale dialog accepted", i)
		}
	}
}
