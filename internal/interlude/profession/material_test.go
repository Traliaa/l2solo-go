package profession

import "testing"

func TestTrialMaterial(t *testing.T) {
	q, err := ReadRules([]byte(`{"Script":"Test","AddStartNpc":[30001],"AddTalkId":[30001],"Events":{
 "onTalk":{"Op":"block","Args":[{"Op":"if","Args":[{"Op":">=","Args":[{"Op":"call:getQuestItemsCount","Args":[{"Op":"var:player"},{"Op":"n:1867"}]},{"Op":"n:3"}]},{"Op":"block","Args":[{"Op":"call:takeItems","Args":[{"Op":"var:player"},{"Op":"n:1867"},{"Op":"n:3"}]},{"Op":"call:st.setCond","Args":[{"Op":"n:2"}]}]}]}]},
 "onEvent":{"Op":"block"},"onKill":{"Op":"block"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := Progress{Stage: 1, Bag: map[int]int{1867: 2}}
	e := Request{Class: 11, Level: 35, Player: 1}
	yes := func(int) bool { return true }
	if q.MissingMaterial(p, e, nil, 2674, yes, yes) != 1867 || p.Bag[1867] != 2 {
		t.Fatal("missing or mutated", p)
	}
	if q.MissingMaterial(p, e, nil, 2674, yes, func(int) bool { return false }) != 0 {
		t.Fatal("unavailable source")
	}
	p.Stage = 2
	if q.MissingMaterial(p, e, nil, 2674, yes, yes) != 0 {
		t.Fatal("unrelated stage")
	}
	p.Stage = 1
	p.Bag[1867] = 3
	if q.MissingMaterial(p, e, nil, 2674, yes, yes) != 0 || q.Propose(p, e, nil, 2674, yes).NPC != 30001 {
		t.Fatal("ready")
	}
}
