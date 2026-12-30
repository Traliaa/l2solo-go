package interlude

import (
	"os"
	"time"
)

func (s *play) bartzShotsEnabled() bool {
	return s.worldBot && s.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_SHOTS") == "1"
}

// Supplies.shot and ShotPouch.magic. Use the actual equipped weapon even
// when an advanced caster has no starter offensive spell in the rotation.
type shotPouch struct {
	kind                   int
	preferred, cost, stock int32
}

func (s *play) shotPouch() shotPouch {
	var p shotPouch
	for _, v := range s.bag() {
		if v.EquippedSlot != 7 {
			continue
		}
		w := v.def
		grade, ok := shotGrade[w.grade]
		if !ok && w.grade != "" && w.grade != "NONE" || w.nonCombatRod {
			return p
		}
		if bartzMage(classFamily(s.selected.ClassID)) && !w.bow && w.weaponType != "BOW" {
			p.kind, p.cost = 2, w.sps
			p.preferred = [...]int32{2509, 3948, 3949, 3950, 3951, 3952}[grade]
		} else {
			p.kind, p.cost = 1, w.ss
			p.preferred = [...]int32{1835, 1463, 1464, 1465, 1466, 1467}[grade]
		}
		break
	}
	if p.cost <= 0 {
		return shotPouch{}
	}
	for _, v := range s.bag() {
		if v.EquippedSlot < 0 && v.Quantity > 0 && v.def.shot() == p.kind && s.usableCharge(v.ItemID, p.kind) == p.cost {
			p.stock += min(3000-p.stock, v.Quantity)
		}
	}
	return p
}

// Prefer the Bartz grade table, then a compatible CT0 substitute. Never
// combine incomplete stacks of different items into a single charge.
func (s *play) pouchItem(p shotPouch) int32 {
	if p.cost <= 0 {
		return 0
	}
	var best int32
	for _, v := range s.bag() {
		if v.EquippedSlot >= 0 || v.Quantity < p.cost || v.def.shot() != p.kind || s.usableCharge(v.ItemID, p.kind) != p.cost {
			continue
		}
		if v.ItemID == p.preferred {
			return v.ItemID
		}
		if best == 0 || v.ItemID < best {
			best = v.ItemID
		}
	}
	return best
}

// Supplies.charge through RequestAutoSoulShot. An already paid charge
// remains available until used; normal equipment changes reset it.
func (s *play) bartzShots(now time.Time) error {
	if !s.bartzShotsEnabled() || !s.stockReady(now) || len(s.pending) > 0 || s.auto != nil {
		return nil
	}
	p := s.shotPouch()
	id := s.pouchItem(p)
	for k := 1; k <= 2; k++ {
		if loaded := s.shots.loaded[k]; loaded != 0 && s.usableCharge(loaded, k) <= 0 {
			if err := s.resetWeaponShots(); err != nil {
				return err
			}
			break
		}
		if old := s.shots.auto[k]; old != 0 && (k != p.kind || old != id) {
			if err := s.processAt(s.ctx, packet{0xd0}.short(5).ints(old, 0), now); err != nil {
				return err
			}
		}
	}
	if id == 0 || s.shots.auto[p.kind] == id && s.shots.loaded[p.kind] != 0 {
		return nil
	}
	return s.processAt(s.ctx, packet{0xd0}.short(5).ints(id, 1), now)
}

func (s *play) needsCharges(k int) bool {
	if !s.bartzShotsEnabled() {
		return s.shots.loaded[k] == 0 && s.ownedCharge(k) == 0
	}
	p := s.shotPouch()
	return p.kind == k && p.cost > 0 && p.cost <= 3000 && p.stock <= max(300, p.cost*50)
}

// ShotPouch.free reserves personal cash and, for bows, the missing part
// of 100 arrows at the equipped stack's reference price.
func (s *play) shotReserve() int32 {
	reserve := int64(3000)
	if s.base().level >= 20 {
		reserve = 12000
	}
	reserve = max(reserve, (int64(s.count(57))+9)/10)
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && v.def.bow {
			if a := s.bag().arrowFor(v.def.grade); a != nil && a.Quantity < 100 && a.def.price > 0 {
				reserve += int64(100-a.Quantity) * int64(a.def.price)
			}
		}
	}
	return int32(min(reserve, int64(s.count(57))))
}

// Keep the CT0 travel budget, cap the pouch at 3000, and do not send a
// stocked hunter back to town for a refill that leaves it below threshold.
func (s *play) pouchOrder(v offer, k int, budget int32) int32 {
	p := s.shotPouch()
	if p.kind != k || p.cost <= 0 || p.cost > 3000 || v.price <= 0 || budget <= 0 {
		return 0
	}
	low := max(300, p.cost*50)
	if p.stock > low {
		return 0
	}
	n := min(3000-p.stock, budget/v.price)
	n -= n % p.cost
	if p.stock >= p.cost*6 && (n < max(40, p.cost*5) || p.stock+n <= low) {
		return 0
	}
	return n
}
