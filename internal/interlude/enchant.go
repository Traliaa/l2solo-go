// Adapted from CT0 RequestEnchantItem, FuncEnchant and ItemTemplate. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"

	"l2solo/internal/storage"
)

func (b bag) weaponGlow() byte {
	for i := range b {
		if b[i].EquippedSlot == 7 {
			return byte(b[i].EnchantLevel)
		}
	}
	return 0
}

func (d itemDef) crystalReturn(level int32) (int32, int32) {
	if d.enchant.crystals == 0 {
		return 0, 0
	}
	g := crystalGrades[d.grade]
	over := max(0, level-3)
	extra := g.armor * (level + 2*over)
	if d.slot == 7 {
		extra = g.weapon * (level + over)
	}
	return g.id, max(1, d.enchant.crystals/2+extra)
}

// Clone only the per-instance stats, never mutate the shared game pack.
func (d itemDef) enchanted(level int32) itemDef {
	if level == 0 {
		return d
	}
	d.stats = maps.Clone(d.stats)
	over := max(0, level-3)
	switch d.slot {
	case 7:
		g := crystalGrades[d.grade]
		p := g.one
		if d.bow {
			p = g.bow
		} else if d.mask == 16384 {
			p = g.two
		}
		d.stats["pAtk"] += p * (level + over)
		d.stats["mAtk"] += g.magic * (level + over)
	case 1, 3, 4:
		d.stats["mDef"] += level + 2*over
	case 8:
		d.stats["sDef"] += level + 2*over
	default:
		d.stats["pDef"] += level + 2*over
	}
	return d
}

func (b bag) weaponBonus() *enchantGear {
	for i := range b {
		if b[i].EquippedSlot == 7 && b[i].EnchantLevel >= 4 {
			return b[i].def.enchant
		}
	}
	return nil
}
func (s *play) clampGear() {
	t := s.base()
	s.health = min(s.health, t.hp)
	if float64(s.mp)+s.mpPart > t.mp {
		s.setMana(t.mp)
	}
}

func (s *play) chooseEnchant(scroll *held) error {
	if !s.ownsCharacter() || s.enchantObject != 0 || scroll.EquippedSlot != -1 || s.managing {
		return s.send(packet{37})
	}
	s.enchantObject = scroll.ObjectID
	return s.send(packet{0x6f}.ints(scroll.ItemID), packet{0x64}.ints(303, 0))
}
func (s *play) requestEnchant(msg []byte) error {
	scrollID := s.enchantObject
	s.enchantObject = 0
	reject := func() error { return s.send(packet{0x81}.ints(0), packet{0x64}.ints(355, 0)) }
	if len(msg) != 5 || scrollID == 0 || !s.ownsCharacter() || s.stall != nil || s.managing || len(s.pending) > 0 {
		return reject()
	}
	targetID := int32(le.Uint32(msg[1:]))
	if targetID == 0 {
		return s.send(packet{0x81}.ints(0))
	}
	var scroll, target *held
	b := s.bag()
	for i := range b {
		switch b[i].ObjectID {
		case scrollID:
			scroll = &b[i]
		case targetID:
			target = &b[i]
		}
	}
	if scroll == nil || target == nil || scroll.EquippedSlot != -1 || target.Quantity != 1 || target.def.enchant == nil {
		return reject()
	}
	sc, ok := s.game.enchants[scroll.ItemID]
	old := target.EnchantLevel
	if !ok || sc.weapon != (target.def.slot == 7) || sc.Grade != target.def.grade || old < 0 || old > 16 || old >= sc.Max {
		return reject()
	}
	base := target.def.enchant.rates[old]
	chance := min(100, base+sc.Bonus)
	var success bool
	var level, crystal, count int32
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		id := s.actor.id
		if _, e := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: id, OwnerName: s.user}); e != nil {
			return e
		}
		rows, e := q.LockEnchantItems(ctx, storage.LockEnchantItemsParams{ActorID: id, OwnerName: s.user, ScrollID: scrollID, TargetID: targetID})
		if e != nil {
			return e
		}
		if len(rows) != 2 {
			return errRefused
		}
		for _, r := range rows {
			if r != scroll.InterludeItem && r != target.InterludeItem {
				return errRefused
			}
		}
		if e = s.spend(ctx, q, scroll, 1); e != nil {
			return e
		}
		draw := s.enchantDraw
		if draw == nil {
			draw = rand.Float64
		}
		success = draw()*100 < chance
		var n int64
		if success || sc.blessed {
			// CT0 consumes a crystal scroll at +16 but only raises a nonzero base rate.
			if success {
				level = old
				if base > 0 {
					level++
				}
			}
			n, e = q.SetEnchant(ctx, storage.SetEnchantParams{CharacterID: id, ObjectID: targetID, Level: level, Unequip: !success})
		} else {
			n, e = q.BreakEnchantedItem(ctx, storage.BreakEnchantedItemParams{CharacterID: id, ObjectID: targetID})
			crystal, count = target.def.crystalReturn(old)
		}
		if e != nil {
			return e
		}
		if n != 1 {
			return errRefused
		}
		if !success && target.def.bow && target.EquippedSlot == 7 {
			if _, e = q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: 8}); e != nil {
				return e
			}
		}
		if count > 0 {
			return s.give(ctx, q, crystal, count)
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		return reject()
	}
	if err != nil {
		return err
	}
	if target.EquippedSlot >= 0 {
		if !success && target.EquippedSlot == 7 {
			if err = s.resetWeaponShots(); err != nil {
				return err
			}
		}
		s.clampGear()
		s.publishPeer()
	}
	var out []packet
	switch {
	case !success && sc.blessed:
		out = append(out, packet{0x64}.ints(1517, 0))
	case !success:
		out = append(out, packet{0x64}.ints(65, 2, 1, old, 3, target.ItemID))
		if count > 0 {
			out = append(out, packet{0x64}.ints(53, 2, 3, crystal, 1, count))
		}
	case old == 0:
		out = append(out, packet{0x64}.ints(62, 1, 3, target.ItemID))
	default:
		out = append(out, packet{0x64}.ints(63, 2, 1, old, 3, target.ItemID))
	}
	out = append(out, packet{0x81}.ints(level))
	if success && (sc.weapon && (level == 7 || level == 15) || !sc.weapon && level == 6) {
		out = append(out, s.enchantCelebration(target, level))
	}
	return s.send(append(out, s.bag().list(0), s.info())...)
}

func (b bag) applyWeaponVitals(t template) template {
	for _, s := range t.skills {
		for _, op := range s.passive {
			if op.stat == "maxCp" {
				t.cp *= op.value
			}
		}
	}
	if set := b.armorBonus(); set != nil && set.load > 0 {
		t.maxLoad = int32(float64(t.maxLoad) * set.load)
	}
	if g := b.weaponBonus(); g != nil {
		switch g.skill {
		case 3013:
			t.hp = math.Trunc(t.hp * 1.25)
		case 3570:
			t.hp = math.Trunc(t.hp * 1.15)
			t.mp = math.Trunc(t.mp * 1.2)
			t.cp = math.Trunc(t.cp * 1.3)
		}
	}
	for _, s := range t.skills {
		for _, op := range s.passive {
			switch op.stat {
			case "maxHp":
				t.hp = math.Trunc(t.hp + op.value)
			case "maxMp":
				t.mp = math.Trunc(t.mp + op.value)
			case "maxCp":
				t.cp = math.Trunc(t.cp)
			}
		}
	}
	return t
}

// CT0 broadcasts the message to visible players and the firework to the owner as well.
func (s *play) enchantCelebration(target *held, level int32) packet {
	c := s.selected
	fire := packet{0x48}.ints(c.ObjectID, c.ObjectID, 2024, 1, 0, 1000, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ)
	notice := packet{0x64}.ints(1983, 1, 0).text(fmt.Sprintf("%s has successfully enchanted a +%d %s.", c.Name, level, target.def.enchant.name))
	peers := s.nearbyPeers()
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	for _, peer := range peers {
		in := s.game.chat[peer.actor]
		for _, msg := range []packet{notice, fire} {
			select {
			case in <- msg:
			default:
			}
		}
	}
	return fire
}
