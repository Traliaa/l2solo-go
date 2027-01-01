package interlude

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	pr "l2solo/internal/interlude/profession"
	q402 "l2solo/internal/interlude/quest402"
	q404 "l2solo/internal/interlude/quest404"
)

// Order is part of the opt-in allocator's contract. Rotate within a
// starter, then within its selected first profession on subsequent waves.
var normalStarts = [...]int32{0, 10, 18, 31, 44, 53, 25, 38, 49}

type normalBranch struct {
	first, quest int32
}

var normalBranches = map[int32][]normalBranch{
	0:  {{1, 401}, {4, 402}, {7, 403}},
	10: {{11, 404}, {15, 405}},
	18: {{19, 406}, {22, 407}},
	25: {{26, 408}, {29, 409}},
	31: {{32, 410}, {35, 411}},
	38: {{39, 412}, {42, 413}},
	44: {{45, 414}, {47, 415}},
	49: {{50, 416}},
	53: {{54, 417}, {56, 418}},
}

func (b normalBranch) proof() int32 {
	switch b.quest {
	case 401:
		return warriorPath.proofs[0]
	case 402:
		return q402.Proof
	case 403:
		return roguePath.proofs[0]
	case 404:
		return q404.Proof
	case 405:
		return markOfFate
	}
	items := elvenItems[b.quest]
	if len(items) == 0 {
		return 0
	}
	return items[len(items)-1]
}

func normalSecondParent(class int32) int32 {
	switch class {
	case bountyPath.class:
		return bountyPath.parent
	case warsmithPath.class:
		return warsmithPath.parent
	}
	p := int32(pr.Parent(int(class)))
	if p > 0 && class < 88 {
		return p
	}
	return 0
}

// The legacy mapping is used by other systems too. Only the opted-in
// roster groups all promoted characters by their original spawn.
func (m *courseMap) starterFor(class int32) int32 {
	if m.normalPaths {
		first := class
		if parent := normalSecondParent(class); parent != 0 {
			first = parent
		}
		for starter, branches := range normalBranches {
			for _, b := range branches {
				if b.first == first {
					return starter
				}
			}
		}
	}
	return starterFor(class)
}

func normalSecondChoice(first int32, turn int, s *play) int32 {
	switch first {
	case bountyPath.parent:
		return bountyPath.class
	case warsmithPath.parent:
		return warsmithPath.class
	}
	routes := pr.Routes(int(first))
	if len(routes) == 0 {
		return 0
	}
	choice := routes[turn%len(routes)]
	// Shared trials (for example 217) cannot distinguish sibling routes.
	// A conflicting pair of unique trials must not select either by order.
	var pinned int
	if s != nil {
		for _, r := range routes {
			for i, q := range r.Quests {
				if s.journal[q] <= 0 && s.count(int32(r.Proofs()[i])) == 0 {
					continue
				}
				if slices.ContainsFunc(routes, func(other pr.Second) bool {
					return other.Class != r.Class && slices.Contains(other.Quests[:], q)
				}) {
					continue
				}
				if pinned != 0 && pinned != r.Class {
					return 0
				}
				choice, pinned = r, r.Class
			}
		}
	}
	if choice.Parent != int(first) || pr.Parent(choice.Class) != int(first) || choice.Script() == "" {
		return 0
	}
	return int32(choice.Class)
}

func normalPathsChoice(base int32, wave int) (int32, int32) {
	branches := normalBranches[base]
	if wave < 0 || len(branches) == 0 {
		return 0, 0
	}
	first := branches[wave%len(branches)].first
	return first, normalSecondChoice(first, wave/len(branches), nil)
}

// Never assign a class. A stored promotion wins over the slot formula.
// Before transfer an active quest or its proof pins the selected branch.
func (s *play) normalProfession(m *courseMap) (int32, int32) {
	if !m.normalPaths || !s.worldBot || s.qaPilot || s.localMapBot || s.activeSlot != 0 ||
		s.game.server.ID != 1 || !s.ownsCharacter() {
		return 0, 0
	}
	const prefix = "w1_starter_"
	id, ok := strings.CutPrefix(s.user, prefix)
	slot, err := strconv.Atoi(id)
	if !ok || err != nil || slot < 4 || slot > 3000 || id != strconv.Itoa(slot) {
		return 0, 0
	}
	i := slot - 4
	base, wave := normalStarts[i%len(normalStarts)], i/len(normalStarts)
	branches := normalBranches[base]
	class := s.selected.ClassID
	if class != base {
		for _, b := range branches {
			if class == b.first {
				return b.first, normalSecondChoice(b.first, wave/len(branches), s)
			}
			if normalSecondParent(class) == b.first {
				return b.first, class
			}
		}
		return 0, 0
	}
	var pinned int32
	for _, b := range branches {
		proof := b.proof()
		if proof == 0 {
			return 0, 0
		}
		knight := b.quest == 402 && s.knight != nil && s.knight.saved.Count(q402.Proof) > 0
		if !knight && s.journal[b.quest] <= 0 && s.count(proof) == 0 {
			continue
		}
		if pinned != 0 {
			return 0, 0
		}
		pinned = b.first
	}
	if pinned != 0 {
		return pinned, normalSecondChoice(pinned, wave/len(branches), nil)
	}
	return normalPathsChoice(base, wave)
}

// The server still validates every page, proof and level. Until the proof
// has actually been earned, never route an unfinished quest to its master.
var normalFirstMasters = map[int32]firstPath{
	401: {401, 1, 30288, "Script ElfHumanFighterChange1", "02.htm", "1"},
	403: {403, 7, 30288, "Script ElfHumanFighterChange1", "08.htm", "7"},
	408: {408, 26, 30037, levianScript, "09.htm", "26"},
	409: {409, 29, 30037, levianScript, "12.htm", "29"},
	412: {412, 39, 30290, darkScript, "09.html", "2"},
	413: {413, 42, 30290, darkScript, "12.html", "3"},
	415: {415, 47, 30500, orcScript, "04.htm", "47"},
	416: {416, 50, 30500, orcScript, "07.htm", "50"},
	417: {417, 54, 30498, warehouseScript, "02.htm", "54"},
}

func (s *play) normalFirstTransfer(m *courseMap, first, level int32) courseStep {
	if level < 20 {
		return courseStep{}
	}
	for _, b := range normalBranches[s.selected.ClassID] {
		p, ok := normalFirstMasters[b.quest]
		if !ok || b.first != first || p.class != first || !s.game.hasFighterPath(b.quest) || s.count(b.proof()) == 0 {
			continue
		}
		for _, n := range m.byID[p.master] {
			if n != nil && n.data != nil && n.data.ID == p.master && hasBypass(n.data.pages[0], p.script) {
				return dialog(p.master, p.script, fmt.Sprintf("%s %d-%s", p.script, p.master, p.choice), p.script+" "+p.answer)
			}
		}
	}
	return courseStep{}
}

// Only advertise the supported opening sequence. Never substitute an
// unrelated path after acceptance, even if the next objective is absent.
func (s *play) normalFirstStart(first int32) (courseStep, bool) {
	for _, b := range normalBranches[s.selected.ClassID] {
		if b.first != first {
			continue
		}
		var step courseStep
		switch b.quest {
		case 401:
			step = pathDialog(30010, warriorScript, "05 06")
		case 403:
			step = pathDialog(30379, rogueScript, "05 06")
		case 408:
			step = pathDialog(30414, mageScript, "06")
		case 409:
			step = pathDialog(30293, oracleScript, "05")
		case 412:
			step = pathDialog(30421, darkWizardScript, "05")
		case 413:
			step = pathDialog(30330, shillienScript, "05 06")
		case 415:
			step = pathDialog(30587, monkScript, "05 06")
		case 416:
			step = pathDialog(30585, shamanScript, "05 06")
		case 417:
			step = pathDialog(30524, scavengerScript, "05")
		default:
			return courseStep{}, false
		}
		if !s.game.hasFighterPath(b.quest) || s.journal[b.quest] != 0 || s.count(b.proof()) != 0 {
			return courseStep{}, true
		}
		return step, true
	}
	return courseStep{}, true
}
