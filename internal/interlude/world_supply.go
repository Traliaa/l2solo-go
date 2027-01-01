package interlude

import (
	"fmt"
	"slices"
	"time"
)

func (s *play) emergencyPotion(now time.Time, maxHP float64) error {
	if s.health > 0 && s.health < .70*maxHP && len(s.pending) == 0 && s.potion.next.IsZero() && !now.Before(s.potion.ready) {
		if s.bartzStock() {
			if !s.stockReady(now) || now.Before(s.skillReuse[2031]) {
				return nil
			}
		} else if s.health >= .25*maxHP {
			return nil
		}
		for _, item := range s.bag() {
			if item.ItemID == 1060 && item.def.potion != nil && item.Quantity > 0 {
				return s.process(s.ctx, packet{0x14}.ints(item.ObjectID, 0))
			}
		}
	}
	return nil
}

func (s *play) canBuySupply(v offer) bool {
	if v.id == 1060 {
		return v.price > 0 && v.price <= s.count(57)/10 && s.count(1060) == 0 && s.game.defs[v.id].potion != nil && s.potion.next.IsZero()
	}
	if s.bartzKit() {
		return s.kitQuote()(v) > 0
	}
	return v.price <= s.count(57)/2 && s.candidateScore()(v.id) > 0
}

type vendorItem struct {
	npc, list int32
	offer
}

func (m *courseMap) indexVendor(g *Game, n *npc) {
	// Peer quotes compare low-grade gear against actual NPC offers too.
	giran := bartzGiranEnabled(g) || bartzStallsEnabled(g)
	lowGrades := bartzKitEnabled(g) || bartzPeerEnabled(g) || giran
	for list, shop := range g.shops {
		if !slices.Contains(shop.NPCs, n.data.ID) || !hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", list)) {
			continue
		}
		stock := false
		for _, v := range g.buyOffers(n, list) {
			if v.id == 1060 && g.defs[v.id].potion != nil || g.defs[v.id].shot() != 0 {
				stock = true
				if giran {
					m.vendors = append(m.vendors, vendorItem{n.data.ID, list, v})
				}
				continue
			}
			if m.qaEquipment && qaSpellbook(v.id) || !m.qaEquipment && g.server.ID == 1 && v.id == 1097 {
				m.books = append(m.books, qaOutfit{townStore{n, list}, v})
			}
			if m.qaEquipment && qaGearGrade(g.defs[v.id]) {
				m.outfits = append(m.outfits, qaOutfit{townStore{n, list}, v})
			}
			if g.defs[v.id].grade == "C" || g.defs[v.id].grade == "B" || g.defs[v.id].grade == "A" || g.defs[v.id].grade == "S" || lowGrades && qaGearGrade(g.defs[v.id]) {
				m.vendors = append(m.vendors, vendorItem{n.data.ID, list, v})
			}
		}
		if stock {
			m.stores = append(m.stores, townStore{n, list})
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
	sources := m.drops[id]
	if len(m.spoil[id]) > 0 && s.harvestSkill(254) != nil && s.harvestSkill(42) != nil {
		sources = slices.Concat(sources, m.spoil[id])
	}
	for _, mob := range sources {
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
	return s.shortage(r, !slices.Contains(s.botBook, r.ID))
}
func (s *play) shortage(r craftRecipe, scroll bool) int32 {
	need := map[int32]int64{}
	for _, v := range r.Materials {
		need[v.ID] += int64(v.Count)
	}
	if scroll {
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

func supplyGrade(level int32) string {
	switch {
	case level >= 76:
		return "S"
	case level >= 61:
		return "A"
	case level >= 52:
		return "B"
	case level >= 40:
		return "C"
	}
	return ""
}

func (s *play) production() craftRecipe {
	r := s.finalRecipe()
	seen := map[int32]bool{}
	for depth := 0; depth < 8 && r.ID != 0; depth++ {
		seen[r.ID] = true
		id := s.missing(r)
		if id == 0 || id == r.Scroll || !s.game.defs[id].stackable || s.game.defs[id].category == 3 {
			break
		}
		var next craftRecipe
		for _, part := range s.game.recipes {
			if part.Output.ID != id || part.Level > s.craftRank() || seen[part.ID] || !slices.Contains(s.botBook, part.ID) && s.count(part.Scroll) == 0 {
				continue
			}
			if next.ID == 0 || part.Chance > next.Chance || part.Chance == next.Chance && part.ID < next.ID {
				next = part
			}
		}
		if next.ID == 0 {
			break
		}
		r = next
	}
	return r
}
func (s *play) finalRecipe() craftRecipe {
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
	if s.selected.ClassID != 57 && s.selected.ClassID != 118 || supplyGrade(s.base().level) == "" {
		return craftRecipe{}
	}
	grade := supplyGrade(s.base().level)
	gainFor := s.candidateScore()
	var best craftRecipe
	var gain int64
	for _, r := range s.game.recipes {
		if r.Level > s.craftRank() || s.game.defs[r.Output.ID].grade != grade || s.count(r.Output.ID) > 0 || !slices.Contains(s.botBook, r.ID) && s.count(r.Scroll) == 0 {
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

func (s *play) smithSupply() int32 {
	// The receipt (3260) is later exchanged for the certificate (3241)
	// while the player is still on the same step of Testimony of Prosperity.
	if s.journal[221] == 1 && s.count(3255) > 0 && s.count(3254) == 0 && s.count(1867) < 100 {
		return 1867
	}
	if s.journal[216] == 0 && s.count(57) < 2000 || s.journal[221] == 1 && s.count(3260) == 0 && s.count(3241) == 0 && s.count(57) < 5000 {
		return 57
	}
	return 0
}

func (s *play) supplyStep(m *courseMap, now time.Time) courseStep {
	if !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() || now.Before(s.nextSupply) {
		return courseStep{}
	}
	s.nextSupply = now.Add(30 * time.Second)
	if s.selected.ClassID == 56 && s.game.dwarves != nil && s.game.report.Warsmith && s.base().level >= 35 && m.populationSecond {
		if item := s.smithSupply(); item != 0 {
			return s.gather(m, item)
		}
	}
	if r := s.production(); r.ID != 0 && r.Level <= s.craftRank() {
		if id := s.missing(r); id != 0 {
			if step := s.gather(m, id); len(step.mobs) > 0 {
				return step
			}
			if id == 1458 && s.qaPilot {
				if step := s.qaCrystalHunt(m); len(step.mobs) > 0 {
					return step
				}
			}
		} else {
			return courseStep{}
		}
	}
	if s.qaPilot {
		if s.qaHunting(now) || s.qaShop.blocked(now, s.selected.Xp) {
			return courseStep{}
		}
		return s.qaSupplies(m, now)
	}
	if s.bartzKit() {
		if step := s.bartzKitSupply(m); step.buy.id != 0 {
			return step
		}
		return s.townSupplies(m)
	}
	if s.selected.ClassID == 4 && len(m.books) != 0 {
		if stock := s.townSupplies(m); stock.restock != nil {
			return stock
		}
		return s.knightBookTrip(m, now)
	}
	if secondParent(s.selected.ClassID) == 0 || supplyGrade(s.base().level) == "" || s.gearUpgrade() != 0 {
		return s.townSupplies(m)
	}
	grade := supplyGrade(s.base().level)
	gainFor := s.candidateScore()
	budget := s.count(57) / 2
	var best vendorItem
	var gain int64
	for _, v := range m.vendors {
		if s.game.defs[v.id].grade != grade || v.price > budget || s.count(v.id) != 0 {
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
	if best.id == 0 {
		return s.townSupplies(m)
	}
	return courseStep{npc: best.npc, list: best.list, buy: best.offer}
}
