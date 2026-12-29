package interlude

import (
	"fmt"
	"slices"
	"time"
)

type vendorItem struct {
	npc, list int32
	offer
}

func (m *courseMap) indexVendor(g *Game, n *npc) {
	for list, shop := range g.shops {
		if !slices.Contains(shop.NPCs, n.data.ID) || !hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", list)) {
			continue
		}
		for _, v := range g.buyOffers(n, list) {
			if g.defs[v.id].grade == "C" {
				m.vendors = append(m.vendors, vendorItem{n.data.ID, list, v})
			}
		}
	}
}

func (s *play) candidateScore() func(int32) int64 {
	evaluate := s.gearEvaluator()
	return func(id int32) int64 {
		v := held{def: s.game.defs[id]}
		v.EquippedSlot = -1
		v.ItemID = id
		return evaluate(&v)
	}
}

func (s *play) gather(m *courseMap, id int32) courseStep {
	level := s.base().level
	var mobs []int32
	for _, mob := range m.drops[id] {
		for _, n := range m.byID[mob] {
			if huntSpawn(n) && n.data.Level <= level+2 {
				mobs = append(mobs, mob)
				break
			}
		}
	}
	return courseStep{mobs: mobs}
}

// The same ingredient can occur more than once. Only unequipped stacks
// can be spent by payRecipe. A scroll may also be an ingredient.
func (s *play) missing(r craftRecipe) int32 {
	need := map[int32]int64{}
	for _, v := range r.Materials {
		need[v.ID] += int64(v.Count)
	}
	if !slices.Contains(s.botBook, r.ID) {
		need[r.Scroll]++
	}
	for _, v := range s.bag() {
		if v.EquippedSlot < 0 {
			need[v.ItemID] -= int64(v.Quantity)
		}
	}
	if need[r.Scroll] > 0 {
		return r.Scroll
	}
	for _, v := range r.Materials {
		if need[v.ID] > 0 {
			return v.ID
		}
	}
	return 0
}

func (s *play) production() craftRecipe {
	if s.craftRank() == 0 {
		return craftRecipe{}
	}
	if s.selected.ClassID == 56 {
		if s.journal[216] == 6 && s.count(3139) < 7 {
			return s.game.recipes[315]
		}
		if s.journal[221] == 8 && s.count(3030) == 0 {
			return s.game.recipes[314]
		}
	}
	if s.selected.ClassID != 57 || s.base().level < 40 || s.base().level >= 52 {
		return craftRecipe{}
	}
	gainFor := s.candidateScore()
	var best craftRecipe
	var gain int64
	for _, r := range s.game.recipes {
		if r.Level > s.craftRank() || s.game.defs[r.Output.ID].grade != "C" || s.count(r.Output.ID) > 0 || !slices.Contains(s.botBook, r.ID) && s.count(r.Scroll) == 0 {
			continue
		}
		score := gainFor(r.Output.ID)
		if score <= 0 {
			continue
		}
		if s.missing(r) == 0 {
			score += 1 << 50
		}
		if score > gain || score == gain && r.ID < best.ID {
			best, gain = r, score
		}
	}
	return best
}

func (s *play) supplyStep(m *courseMap, now time.Time) courseStep {
	if !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() || now.Before(s.nextSupply) {
		return courseStep{}
	}
	s.nextSupply = now.Add(30 * time.Second)
	if s.selected.ClassID == 56 && s.game.dwarves != nil && s.game.report.Warsmith && s.base().level >= 35 && m.populationSecond {
		if s.journal[221] == 1 && s.count(3255) > 0 && s.count(3254) == 0 && s.count(1867) < 100 {
			return s.gather(m, 1867)
		}
		if s.journal[216] == 0 && s.count(57) < 2000 || s.journal[221] == 1 && s.count(57) < 5000 {
			return s.gather(m, 57)
		}
	}
	if r := s.production(); r.ID != 0 && r.Level <= s.craftRank() {
		if id := s.missing(r); id != 0 {
			if step := s.gather(m, id); len(step.mobs) > 0 {
				return step
			}
		} else {
			return courseStep{}
		}
	}
	if secondParent(s.selected.ClassID) == 0 || s.base().level < 40 || s.base().level >= 52 || s.gearUpgrade() != 0 {
		return courseStep{}
	}
	gainFor := s.candidateScore()
	budget := s.count(57) / 2
	var best vendorItem
	var gain int64
	for _, v := range m.vendors {
		if v.price > budget || s.count(v.id) != 0 {
			continue
		}
		delta := gainFor(v.id)
		if delta <= 0 {
			continue
		}
		if delta > gain || delta == gain && (v.price < best.price || v.price == best.price && (v.id < best.id || v.id == best.id && (v.npc < best.npc || v.npc == best.npc && v.list < best.list))) {
			best, gain = v, delta
		}
	}
	return courseStep{npc: best.npc, list: best.list, buy: best.offer}
}
