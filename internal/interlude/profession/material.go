package profession

import (
	"strconv"
	"strings"
)

// MissingMaterial probes literal turn-in costs on a private snapshot.
// Never return a target solely because it occurs in a different stage.
// The proposed dialog must consume it and advance the current trial.
func (q *Rules) MissingMaterial(p Progress, e Request, pages map[string]string, mark int, available, source func(int) bool) int {
	if p.Stage < 0 {
		return 0
	}
	var ids []int
	bag := clone(p.Bag)
	var scan func(node)
	scan = func(n node) {
		if n.Op == "call:takeItems" && len(n.Args) == 3 {
			id, err := strconv.Atoi(strings.TrimPrefix(n.Args[1].Op, "n:"))
			count, err2 := strconv.Atoi(strings.TrimPrefix(n.Args[2].Op, "n:"))
			if err == nil && err2 == nil && id > 0 && count > bag[id] && source(id) {
				if bag[id] == p.Bag[id] {
					ids = append(ids, id)
				}
				bag[id] = count
			}
		}
		for _, a := range n.Args {
			scan(a)
		}
	}
	scan(q.Events["onTalk"])
	scan(q.Events["onEvent"])
	if len(ids) == 0 {
		return 0
	}
	p.Bag = bag
	plan := q.Propose(p, e, pages, mark, available)
	if plan.NPC == 0 {
		return 0
	}
	e.NPC, e.Object = plan.NPC, plan.NPC
	e.Kind, e.Action = "onTalk", ""
	if len(plan.Actions) > 0 {
		e.Kind, e.Action = "onEvent", plan.Actions[len(plan.Actions)-1]
	}
	e.Roll = func(int) int { return 0 }
	r, err := q.apply(p, e)
	if err != nil || r.Stage <= p.Stage && r.Bag[mark] <= bag[mark] {
		return 0
	}
	for _, id := range ids {
		if r.Bag[id] < bag[id] {
			return id
		}
	}
	return 0
}
