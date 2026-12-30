// SoulShots, SpiritShot, BlessedSpiritShot and RequestAutoSoulShot.
package interlude

import (
	"context"
	"slices"
	"time"
)

// CrystalType.getLevel, encoded in the low bits of Hit.flags.
var shotGrade = map[string]byte{"D": 1, "C": 2, "B": 3, "A": 4, "S": 5}

type shots struct {
	loaded [3]int32
	auto   [3]int32
}

func (d itemDef) shot() int {
	switch d.handler {
	case "SoulShots":
		return 1
	case "SpiritShot", "BlessedSpiritShot":
		return 2
	}
	return 0
}
func (s *play) shotCost(d itemDef) int32 {
	for _, w := range s.bag() {
		if w.EquippedSlot != 7 || d.grade != w.def.grade {
			continue
		}
		if d.shot() == 1 {
			return w.def.ss
		}
		if d.shot() == 2 {
			return w.def.sps
		}
	}
	return 0
}
func autoShot(id, on int32) packet { return packet{0xfe}.short(0x12).ints(id, on) }
func (s *play) toggleShot(b []byte) error {
	if len(b) != 11 || le.Uint16(b[1:]) != 5 {
		return nil
	}
	id, on := int32(le.Uint32(b[3:])), int32(le.Uint32(b[7:]))
	// RequestAutoSoulShot explicitly excludes all six fishing shots.
	if id >= 6535 && id <= 6540 {
		if on == 1 {
			return nil
		}
		if on == 0 {
			return s.send(autoShot(id, 0))
		}
		return s.send(packet{37})
	}
	d := s.game.defs[id]
	k := d.shot()
	if k == 0 || on < 0 || on > 1 {
		return s.send(packet{37})
	}
	if on == 0 {
		if s.shots.auto[k] == id {
			s.shots.auto[k] = 0
		}
		return s.send(autoShot(id, 0))
	}
	if s.count(id) == 0 || s.shotCost(d) == 0 {
		return s.send(autoShot(id, 0))
	}
	if old := s.shots.auto[k]; old != 0 && old != id {
		if err := s.send(autoShot(old, 0)); err != nil {
			return err
		}
	}
	s.shots.auto[k] = id
	if err := s.send(autoShot(id, 1)); err != nil {
		return err
	}
	return s.charge(id, true)
}
func (s *play) charge(id int32, auto bool) error {
	d := s.game.defs[id]
	k := d.shot()
	if k == 0 || d.shotSkill == 0 {
		return s.send(packet{37})
	}
	if s.shots.loaded[k] != 0 {
		if auto {
			return nil
		}
		return s.send(packet{37})
	}
	qty := s.shotCost(d)
	v := s.findItem(id)
	if v == nil || qty <= 0 || v.Quantity < qty {
		if auto {
			s.shots.auto[k] = 0
			return s.send(autoShot(id, 0))
		}
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.spend(ctx, s.game.q, v, qty); err != nil {
		return err
	}
	c := s.selected
	v.Quantity -= qty
	if v.Quantity == 0 {
		s.bags[c.ObjectID] = slices.DeleteFunc(s.bag(), func(v held) bool { return v.Quantity == 0 })
	}
	s.shots.loaded[k] = id
	return s.send(s.bag().list(0), packet{0x48}.ints(c.ObjectID, c.ObjectID, d.shotSkill, d.shotLevel, 0, 0, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ))
}
func (s *play) reload(k int) error {
	// Count consumed charges, not the preloaded charge for the next attack.
	if s.worldBot && s.selected != nil && s.shots.loaded[k] != 0 && s.visible[s.target] != nil {
		s.shotUse[k].record(s.target, s.selected.Xp)
	}
	s.shots.loaded[k] = 0
	if id := s.shots.auto[k]; id != 0 {
		return s.charge(id, true)
	}
	return nil
}
func (s *play) magicCharge(hit int32) (int32, float64) {
	id := s.shots.loaded[2]
	if id == 0 {
		return max(550, hit), 1
	}
	power := 2.0
	if s.game.defs[id].handler == "BlessedSpiritShot" {
		power = 4
	}
	return max(550, int32(float64(hit)*0.7)), power
}
