package profession

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// A proposal never commits an event. Interact still verifies every link
// against the current server page, player, stage and object ID.
type Proposal struct {
	NPC      int
	Actions  []string
	Monsters []int
}

func pageActions(html, script string) []string {
	var out []string
	for _, m := range actionLink.FindAllStringSubmatch(html, -1) {
		if m[1] == script {
			out = append(out, m[2])
		}
	}
	return out
}

func (r Second) TransferPath(pages map[string]string) []string {
	queue := [][]string{{r.Entry()}}
	seen := map[string]bool{}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		page := path[len(path)-1]
		if seen[page] || len(path) > 16 {
			continue
		}
		seen[page] = true
		for _, a := range pageActions(pages[page], r.Script()) {
			next := append(path[:len(path):len(path)], a)
			if n, err := strconv.Atoi(a); err == nil && r.Action(n) {
				return next[1:]
			}
			if pageName.MatchString(a) {
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// Search a bounded set of links from the current journal snapshot. The
// dry run uses a fixed sample, never the player's RNG or mutable inventory.
func (q *Rules) Propose(p Progress, e Request, pages map[string]string, mark int, available func(int) bool) Proposal {
	e.Roll = func(int) int { return 0 }
	talks := q.AddTalkId
	if p.Stage == 0 {
		talks = q.AddStartNpc
	}
	var fallback Proposal
	for _, id := range talks {
		if !available(id) {
			continue
		}
		e.NPC, e.Object = id, id
		queue := [][]string{nil}
		seen := map[string]bool{}
		for len(queue) > 0 && len(seen) < 48 {
			actions := queue[0]
			queue = queue[1:]
			e.Kind, e.Action = "onTalk", ""
			if len(actions) > 0 {
				e.Kind, e.Action = "onEvent", actions[len(actions)-1]
			}
			if seen[e.Action] || len(actions) > 12 {
				continue
			}
			seen[e.Action] = true
			r, err := q.apply(p, e)
			if err != nil || r.Page != "" && pages[r.Page] == "" {
				continue
			}
			step := Proposal{NPC: id, Actions: actions}
			if r.Bag[mark] > p.Bag[mark] || r.Stage > p.Stage {
				return step
			}
			if r.Stage != p.Stage {
				continue
			}
			for k, v := range r.Bag {
				if v > p.Bag[k] && k != 57 && k != 7562 {
					return step
				}
			}
			if !maps.Equal(r.Vars, p.Vars) || len(r.Effects) > 0 {
				fallback = step
			}
			if r.Page == "" {
				continue
			}
			for _, a := range pageActions(pages[r.Page], q.Script) {
				if !seen[a] && !strings.Contains(strings.ToLower(a), "abort") {
					queue = append(queue, append(actions[:len(actions):len(actions)], a))
				}
			}
		}
	}
	if p.Stage < 1 {
		return fallback
	}
	var targets []int
	e.Action = ""
	for _, id := range slices.Concat(q.AddKillId, q.AddAttackId) {
		if slices.Contains(targets, id) {
			continue
		}
		if !available(id) {
			continue
		}
		e.Kind, e.NPC, e.Object = "onKill", id, id
		for _, high := range []bool{false, true} {
			e.Roll = func(n int) int {
				if high && n > 0 {
					return n - 1
				}
				return 0
			}
			kill := e
			if slices.Contains(q.AddAttackId, id) {
				attack := e
				attack.Kind, attack.HP, attack.MaxHP = "onAttack", 25, 100
				if hit, err := q.apply(p, attack); err == nil {
					if advances(p, hit, mark) {
						targets = append(targets, id)
						break
					}
					kill.World = hit.World
					for _, fx := range hit.Effects {
						if fx.Name == "npc.setScriptValue" && len(fx.Args) > 0 {
							kill.ScriptValue, _ = fx.Args[0].(int)
						}
					}
				}
			}
			r, err := q.apply(p, kill)
			if err == nil && advances(p, r, mark) {
				targets = append(targets, id)
				break
			}
		}
	}
	if len(targets) > 0 {
		return Proposal{Monsters: targets}
	}
	return fallback
}

// Cosmetic effects alone (sounds, radar updates) do not justify another kill.
func advances(p Progress, r Transition, mark int) bool {
	if r.Bag[mark] > p.Bag[mark] || r.Stage > p.Stage {
		return true
	}
	if r.Stage < p.Stage {
		return false
	}
	if !maps.Equal(r.Bag, p.Bag) || !maps.Equal(r.Vars, p.Vars) {
		return true
	}
	for _, fx := range r.Effects {
		if fx.Name == "addSpawn" || fx.Name == "checkSpawn" {
			return true
		}
	}
	return false
}
