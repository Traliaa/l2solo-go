package interlude

import (
	pr "l2solo/internal/interlude/profession"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Defaults for older views and the protected trio. Proofs, quest order,
// masters and accepted actions come from the server's transfer rules.
var secondChoices = map[int32]int32{4: 5, 11: 12, 15: 16, 19: 20, 22: 23, 32: 33, 35: 36, 45: 46, 56: 57}

func secondParent(class int32) int32 {
	if class == 118 {
		return 56
	}
	if class >= 88 && class <= 116 {
		class = int32(pr.Parent(int(class)))
	}
	if parent := int32(pr.Parent(int(class))); secondChoices[parent] != 0 {
		return parent
	}
	for first, second := range secondChoices {
		if class == second {
			return first
		}
	}
	return 0
}

func (s *play) specialization(m *courseMap, class int32) int32 {
	if m.normalPaths && !s.qaPilot && strings.HasPrefix(s.user, "w1_starter_") {
		first, second := s.normalProfession(m)
		if first != class || s.selected == nil || s.selected.ClassID != first {
			return 0
		}
		return second
	}
	base := secondChoices[class]
	slot, err := strconv.Atoi(strings.TrimPrefix(s.user, "w1_starter_"))
	if !m.extended || err != nil || slot < 4 || base == 0 {
		return base
	}
	routes := pr.Routes(int(class))
	if len(routes) < 2 {
		return base
	}
	wave := (slot - 4) / 5
	if slot > 18 {
		wave = 3 + (slot-19)/6
	}
	if class != 4 {
		wave /= 2
	}
	var choices []int32
	for _, r := range routes {
		id := int32(r.Class)
		// Shared trials do not distinguish a branch. Honor a unique trial or proof.
		for i, q := range r.Quests {
			if s.journal[q] <= 0 && s.count(int32(r.Proofs()[i])) == 0 {
				continue
			}
			matches := 0
			for _, other := range routes {
				if slices.Contains(other.Quests[:], q) {
					matches++
				}
			}
			if matches == 1 {
				return id
			}
		}
		if s.game.classes[id].class == id {
			choices = append(choices, id)
		}
	}
	if len(choices) == 0 {
		return base
	}
	return choices[wave%len(choices)]
}

func (s *play) secondStep(m *courseMap, class, level int32) courseStep {
	target := s.specialization(m, class)
	if target == 0 || s.game.classes[target].class != target {
		return courseStep{}
	}
	if class == 56 {
		return s.smithStep(m, level)
	}
	pack := s.game.careers
	if pack == nil || s.career == nil {
		return courseStep{}
	}
	for _, r := range pr.Routes(int(class)) {
		if r.Class != int(target) {
			continue
		}
		proofs := r.Proofs()
		for i, id := range r.Quests {
			if s.count(int32(proofs[i])) > 0 {
				continue
			}
			q := pack.rules[id]
			if level < int32(35+2*i) || q == nil || s.journal[id] < 0 {
				return courseStep{}
			}
			e := pr.Request{Class: int(class), Player: int(s.selected.ObjectID), Level: int(level), Weapon: int(s.dutyHand()), World: s.career.worlds[id]}
			now := time.Now()
			available := func(n int) bool {
				if !slices.Contains(q.Summons, n) {
					return len(m.byID[int32(n)]) > 0
				}
				for _, v := range s.visible {
					if int(v.data.ID) == n && s.careerOwns(v, id, now) {
						return true
					}
				}
				return false
			}
			plan := q.Propose(s.progress(id), e, pack.pages[q.Script], proofs[i], available)
			if len(plan.Monsters) > 0 {
				step := courseStep{trial: id}
				for _, n := range plan.Monsters {
					step.mobs = append(step.mobs, int32(n))
				}
				return step
			}
			if plan.NPC == 0 {
				material := q.MissingMaterial(s.progress(id), e, pack.pages[q.Script], proofs[i], available, func(v int) bool {
					d, ok := s.game.defs[int32(v)]
					return ok && d.stackable && d.category != 3 && len(m.drops[int32(v)]) > 0
				})
				if material > 0 {
					return s.gather(m, int32(material))
				}
				return courseStep{}
			}
			step := scriptDialog(int32(plan.NPC), q.Script, plan.Actions)
			step.trial = id
			return step
		}
		if level < 40 {
			return courseStep{}
		}
		pages := pack.pages[r.Script()]
		actions := r.TransferPath(pages)
		if len(actions) == 0 || pages[r.Response(int(level), s.progress(0).Bag)] == "" {
			return courseStep{}
		}
		master := m.nearestMaster(s, r.Master)
		if master != 0 {
			return scriptDialog(master, r.Script(), actions)
		}
	}
	return courseStep{}
}
func scriptDialog(n int32, script string, actions []string) courseStep {
	root := "Script " + script
	step := dialog(n, root)
	for _, a := range actions {
		step.commands = append(step.commands, root+" "+a)
	}
	return step
}
func (m *courseMap) nearestMaster(s *play, accept func(int) bool) int32 {
	var best int32
	var d float64
	for id, spawns := range m.byID {
		if !accept(int(id)) {
			continue
		}
		for _, n := range spawns {
			if dist := distance3(position(s.selected), n.location()); best == 0 || dist < d || dist == d && id < best {
				best, d = id, dist
			}
		}
	}
	return best
}
