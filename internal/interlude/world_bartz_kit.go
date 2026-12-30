package interlude

import (
	"cmp"
	"os"
	"slices"
)

func bartzKitEnabled(g *Game) bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_KIT") == "1"
}

func (s *play) bartzKit() bool {
	return s.worldBot && !s.qaPilot && bartzKitEnabled(s.game)
}

// Use the CT0 pack's actual set membership. ShopKits' two starter
// outfits are not indexed by the enchant +6 loader.
func kitPieces(chest *held) [5]int32 {
	if chest == nil {
		return [5]int32{}
	}
	if e := chest.def.enchant; e != nil && e.set != nil {
		return e.set.pieces
	}
	switch chest.ItemID {
	case 23:
		return [5]int32{23, 2386, 43}
	case 1101:
		return [5]int32{1101, 1104, 44}
	}
	return [5]int32{}
}

// KitChoice.slotNeeds and KitGuard.blocks. A positive delta already
// deducts all slots that CT0 will clear (full armor and two-handers).
func kitPriority(class int32, v *held, slot int32, worn *[13]*held, level int32, delta int64) int64 {
	d, old := v.def, worn[slot]
	if d.temporary || bartzGearPriority(class, v, old, level) <= 0 {
		return 0
	}
	var displaced *held
	if slot == 10 && d.mask == 0x8000 {
		displaced = worn[11]
	} else if slot == 7 && d.mask == 16384 {
		displaced = worn[8]
	}
	if displaced != nil && (displaced.EnchantLevel > 0 || shotGrade[displaced.def.grade] > shotGrade[d.grade]) {
		return 0
	}
	core := int64(4)
	switch slot {
	case 7:
		core = 9
	case 10:
		core = 8
	case 11:
		core = 7
	case 8:
		core = 6
	case 1, 2, 3, 4, 5:
		core = 2
	}
	// Match only actual equipped pieces, never an item sitting in the bag.
	chest := worn[10]
	if chest != nil && bartzSuitable(class, chest.def) {
		pieces := kitPieces(chest)
		if slices.Contains(pieces[:], v.ItemID) && v.ItemID > 0 {
			core += 10
		} else if shotGrade[chest.def.grade] >= shotGrade[d.grade] && old != nil && slices.Contains(pieces[:], old.ItemID) {
			matches := 0
			for _, part := range worn {
				if part != nil && part.ItemID > 0 && slices.Contains(pieces[:], part.ItemID) {
					matches++
				}
			}
			if matches >= 2 {
				return 0
			}
		}
	}
	// Empty slots outrank replacements, then set completion, slot,
	// grade and real stat gain. Stay below the craft bonus (1<<50).
	if old == nil && displaced == nil {
		core += 32
	}
	return core<<40 + int64(shotGrade[d.grade])<<36 + min(delta, 1<<36-1)
}

// KitChoice.reserve plus the existing CT0 half-wallet cap. Reserve
// ammunition at the pack's reference price, never count future sales.
func (s *play) kitBudget() int32 {
	money := int64(s.count(57))
	reserve := int64(s.shotReserve())
	if s.bartzStock() {
		reserve = max(reserve, int64(stockReserve(s.base().level)))
	}
	p := s.shotPouch()
	if d := s.game.defs[p.preferred]; p.kind != 0 && d.shot() == p.kind && d.price > 0 {
		reserve += int64(max(0, 100-p.stock)) * int64(d.price)
	}
	return int32(min(money/2, max(0, money-reserve)))
}

// A quote is short-lived. Rebuild it at the NPC after travel and on
// each supply tick, including after a purchase or an unload.
func (s *play) kitQuote() func(offer) int64 {
	reject := func(offer) int64 { return 0 }
	if !s.stockReady(s.commandTime()) || s.auto != nil || s.closingOn != nil || len(s.pending) != 0 || s.qaPair.restore.ObjectID != 0 {
		return reject
	}
	for q := 211; q <= 234; q++ {
		if s.journal[q] > 0 {
			return reject
		}
	}
	budget := s.kitBudget()
	if budget <= 0 || s.gearUpgrade() != 0 {
		return reject
	}
	slots, weight := s.kitRoom()
	if slots <= 1 || weight <= 0 {
		return reject
	}
	owned := make(map[int32]bool, len(s.bag()))
	for _, v := range s.bag() {
		if v.EquippedSlot < 0 && v.Quantity > 0 {
			owned[v.ItemID] = true
		}
	}
	score := s.candidateScore()
	return func(v offer) int64 {
		d := s.game.defs[v.id]
		if v.id <= 0 || v.price <= 0 || v.price > budget || d.price <= 0 || d.weight < 0 || int64(d.weight) >= weight || owned[v.id] {
			return 0
		}
		return score(v.id)
	}
}

func (s *play) bartzKitSupply(m *courseMap) courseStep {
	if len(m.vendors) == 0 {
		return courseStep{}
	}
	quote := s.kitQuote()
	var best vendorItem
	var gain int64
	now := s.commandTime()
	for _, v := range m.vendors {
		delta := quote(v.offer)
		if delta <= 0 || delta < gain {
			continue
		}
		if delta == gain && cmp.Or(cmp.Compare(v.price, best.price), cmp.Compare(v.id, best.id), cmp.Compare(v.npc, best.npc), cmp.Compare(v.list, best.list)) >= 0 {
			continue
		}
		n := m.find(s, courseStep{npc: v.npc}, now)
		if n == nil || distance3(position(s.selected), n.location()) > 12000 {
			continue
		}
		best, gain = v, delta
	}
	if best.id == 0 {
		return courseStep{}
	}
	return courseStep{npc: best.npc, list: best.list, buy: best.offer}
}
