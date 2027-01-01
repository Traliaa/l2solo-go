package interlude

import (
	"fmt"

	pr "l2solo/internal/interlude/profession"
)

// Check only the remaining transfers. A missing route is local to this
// character, unlike a lost lock, an unsafe identity or unreadable controls.
func (a *qaActor) prepare(g *Game, m *courseMap) error {
	r := a.path
	if !r.accepts(a.id.class) {
		return fmt.Errorf("unsupported class %d", a.id.class)
	}
	tpl, ok := g.classes[a.id.class]
	if !ok || tpl.curve == nil || tpl.curve.Max <= 50 || len(tpl.curve.ToLevel) < tpl.curve.Max || tpl.mods == nil || tpl.atXP(tpl.curve.ToLevel[50]).level < 50 {
		return fmt.Errorf("missing class or XP data for %d", a.id.class)
	}
	a.current.level = tpl.atXP(a.current.xp).level
	if a.current.level >= 50 {
		return nil
	}
	home := point{-71354, 258267, -3104}
	if r.starter != 0 {
		points := g.classes[r.starter].points
		if len(points) == 0 {
			return fmt.Errorf("missing spawn for class %d", r.starter)
		}
		home = points[0]
	}
	a.party.home, a.party.origin = home, home
	if a.id.class == r.second {
		return nil
	}
	if a.id.class == r.starter {
		if len(g.kits[r.starter]) == 0 {
			return fmt.Errorf("missing starter kit %d", r.starter)
		}
		a.gaps.first = a.firstRoute(g, m)
	}
	a.gaps.second = a.secondRoute(g, m)
	if a.gaps.first != nil && a.current.level < 19 {
		a.record("first_route_pending", false, a.gaps.first)
	}
	if a.gaps.second != nil && (a.current.class != r.first || a.current.level < 35) {
		a.record("second_route_pending", false, a.gaps.second)
	}
	return a.gaps.required(r, a.current)
}

// Use the same class-specific dialogue checks at admission and at level 20.
func (m *courseMap) firstFighterChange(g *Game, class int32) courseStep {
	for _, id := range fighterSteps[0].masters {
		menu, ok := g.fighters[id]
		if !ok {
			continue
		}
		for _, n := range m.byID[id] {
			if n == nil || n.data == nil || n.data.ID != id || n.data.Type != "VillageMasterFighter" {
				continue
			}
			if choice := menu.firstFighterChoice(id, class); choice != "" {
				script := "Script " + menu.script
				return dialog(id, script, script+" "+choice, fmt.Sprintf("%s %d", script, class))
			}
		}
	}
	return courseStep{}
}

func (a *qaActor) firstRoute(g *Game, m *courseMap) error {
	r := a.path
	if g.classes[r.first].class != r.first {
		return fmt.Errorf("missing first class %d", r.first)
	}
	master, start := int32(30066), int32(30417)
	if r.quest == 402 {
		if !g.report.KnightQuest || len(g.knightPages) == 0 {
			return fmt.Errorf("missing knight quest")
		}
	} else {
		path := firstPaths[r.starter]
		if !g.hasFighterPath(r.quest) || path.quest != r.quest || path.class != r.first {
			return fmt.Errorf("missing first profession route %d", r.quest)
		}
		master = path.master
		start = racialObjective(r.quest, 0, func(int32) int32 { return 0 }).npc
	}
	if len(m.byID[start]) == 0 {
		return fmt.Errorf("missing first quest NPC %d", start)
	}
	if r.quest == 402 || r.quest == 406 {
		if m.firstFighterChange(g, r.first).npc == 0 {
			return fmt.Errorf("missing knight master for class %d", r.first)
		}
	} else if len(m.byID[master]) == 0 {
		return fmt.Errorf("missing first master %d", master)
	}
	return nil
}

func (a *qaActor) secondRoute(g *Game, m *courseMap) error {
	r := a.path
	if secondChoices[r.first] != r.second || g.classes[r.second].class != r.second {
		return fmt.Errorf("missing second class %d", r.second)
	}
	if r.first == 56 {
		if !g.report.Warsmith || g.dwarves == nil {
			return fmt.Errorf("missing Warsmith route")
		}
		for _, trial := range [...]struct{ id, start int32 }{{216, 30103}, {221, 30104}, {231, 30531}} {
			id := trial.id
			if len(m.byID[trial.start]) == 0 {
				return fmt.Errorf("missing Warsmith trial NPC %d", trial.start)
			}
			if len(g.dwarves.pages[id]) == 0 {
				return fmt.Errorf("missing Warsmith trial %d", id)
			}
		}
		for _, id := range warsmithPath.masters {
			if len(m.byID[id]) > 0 {
				return nil
			}
		}
		return fmt.Errorf("missing Warsmith master")
	}
	for _, route := range pr.Routes(int(r.first)) {
		if route.Class != int(r.second) {
			continue
		}
		if g.careers == nil {
			return fmt.Errorf("missing profession pack")
		}
		for _, id := range route.Quests {
			q := g.careers.rules[id]
			if q == nil || len(g.careers.pages[q.Script]) == 0 {
				return fmt.Errorf("missing trial %d", id)
			}
			available := false
			for _, npc := range q.AddStartNpc {
				if len(m.byID[int32(npc)]) > 0 {
					available = true
					break
				}
			}
			if !available {
				return fmt.Errorf("missing start NPC for trial %d", id)
			}
		}
		if len(route.TransferPath(g.careers.pages[route.Script()])) == 0 {
			return fmt.Errorf("missing %s transfer dialogue", route.Script())
		}
		for id, spawns := range m.byID {
			if len(spawns) > 0 && route.Master(int(id)) {
				return nil
			}
		}
		return fmt.Errorf("missing %s master", route.Script())
	}
	return fmt.Errorf("missing route %d to %d", r.first, r.second)
}
