package interlude

import (
	"context"
	"errors"
	"math"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

type petBag []held

func (p *gamePack) loadPetGear(root string) error {
	for id := int32(1); id <= gamedata.Count; id++ {
		v, ok := p.catalog.Lookup(id)
		if !ok || v.Type != "Weapon" && v.Type != "Armor" {
			continue
		}
		npc := false
		for _, a := range v.Sets {
			if a.Key == "for_npc" && a.Value == "true" {
				npc = true
			}
		}
		if !npc {
			continue
		}
		for _, cond := range v.Conditions {
			for _, node := range cond.Children {
				for _, a := range node.Attrs {
					if node.XMLName.Local != "player" || a.Name.Local != "categoryType" || a.Value != "WOLF" && a.Value != "HATCHLING_GROUP" && a.Value != "STRIDER" {
						continue
					}
					d, err := p.readItem(root, id)
					if err != nil {
						return err
					}
					if d.slot != 7 && d.slot != 10 {
						return errors.New("invalid pet gear slot")
					}
					d.petSpecies = a.Value
					p.defs[id] = d
				}
			}
		}
	}
	return nil
}
func (w *petTemplate) accepts(d itemDef) bool {
	switch w.npc.ID {
	case 12077:
		return d.petSpecies == "WOLF"
	case 12311, 12312, 12313:
		return d.petSpecies == "HATCHLING_GROUP"
	case 12526, 12527, 12528:
		return d.petSpecies == "STRIDER"
	}
	return false
}
func (b petBag) gear() (out [2]int32) {
	for _, i := range b {
		switch i.EquippedSlot {
		case 7:
			out[0] = i.ItemID
		case 10:
			out[1] = i.ItemID
		}
	}
	return
}
func (b petBag) list() packet {
	p := packet{0xb2}.short(uint16(len(b)))
	for _, i := range b {
		var equipped uint16
		if i.EquippedSlot >= 0 {
			equipped = 1
		}
		p = p.short(i.def.kind).ints(i.ObjectID, i.ItemID, i.Quantity).short(i.def.category).short(0).short(equipped).ints(i.def.mask).short(0).short(0)
	}
	return p
}

func (b petBag) weight() int64 {
	var total int64
	for _, i := range b {
		total += int64(i.def.weight) * int64(i.Quantity)
	}
	return total
}

func (s *play) readPetGear(ctx context.Context, q *storage.Queries) (petBag, error) {
	rows, err := q.PetGear(ctx, s.companion.stored.ControlID)
	if err != nil {
		return nil, err
	}
	var b petBag
	for _, r := range rows {
		d := s.game.defs[r.ItemID]
		if d.petSpecies == "" || r.Quantity != 1 || r.Slot >= 0 && (r.Slot != d.slot || !s.pet.template.accepts(d)) {
			return nil, errRefused
		}
		b = append(b, held{InterludeItem: storage.InterludeItem{ObjectID: r.ObjectID, ItemID: r.ItemID, Quantity: r.Quantity, EquippedSlot: r.Slot}, def: d})
	}
	return b, nil
}
func (s *play) petInventoryRequest(b []byte) error {
	if s.career != nil {
		return s.careerInventoryRequest(b)
	}
	fail := func() error { return s.send(packet{37}) }
	if !s.ownsCharacter() || s.pet.dead || s.pet.id == 0 || !s.hasPetControl() || s.companion.stored.ControlID == 0 || s.stall != nil || len(s.pending) > 0 || s.companion.cast != nil || !s.companion.hit.IsZero() {
		return fail()
	}
	if len(b) < 5 || b[0] == 0x8a && len(b) != 5 && len(b) != 9 || b[0] == 0x8b && len(b) != 9 || b[0] == 0x8c && len(b) != 13 {
		return errPacket
	}
	if b[0] != 0x8a && le.Uint32(b[5:]) != 1 {
		return fail()
	}
	id, control := int32(le.Uint32(b[1:])), s.petControl
	var next petBag
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if _, e := q.LockPetGear(ctx, storage.LockPetGearParams{ControlID: control, CharacterID: s.actor.id}); e != nil {
			return e
		}
		bag, e := s.readPetGear(ctx, q)
		if e != nil {
			return e
		}
		var count int64
		switch b[0] {
		case 0x8b:
			for _, v := range s.bag() {
				if v.ObjectID != id || !s.pet.template.accepts(v.def) || len(bag) >= 12 || bag.weight()+int64(v.def.weight) > int64(s.pet.template.stats["load"]) {
					continue
				}
				count, e = q.GivePetGear(ctx, storage.GivePetGearParams{CharacterID: s.actor.id, ObjectID: id, ItemID: v.ItemID, ControlID: control})
				break
			}
		case 0x8c:
			count, e = q.TakePetGear(ctx, storage.TakePetGearParams{CharacterID: s.actor.id, ObjectID: id, ControlID: control})
		case 0x8a:
			for _, v := range bag {
				if v.ObjectID != id || !s.pet.template.accepts(v.def) {
					continue
				}
				if e = q.UnequipPet(ctx, storage.UnequipPetParams{ControlID: control, Slot: v.def.slot}); e != nil {
					return e
				}
				count = 1
				if v.EquippedSlot < 0 {
					count, e = q.EquipPet(ctx, storage.EquipPetParams{Slot: v.def.slot, ControlID: control, ObjectID: id})
				}
				break
			}
		}
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		next, e = s.readPetGear(ctx, q)
		return e
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	s.companion.gear = next
	s.publishPeer()
	return s.send(s.bag().list(0), next.list(), s.petInfo())
}

type companionStats struct {
	attack, magic, defence, mDef        float64
	speed, critical, spread, reach, run int32
}

func (s *play) companionStats(now time.Time) companionStats {
	w := s.pet.template
	d, a := w.npc.Stats, w.stats
	lm := float64(w.npc.Level+89) / 100
	m := s.game.mods
	dex := m.dexAt(d.Dex)
	pa, ma, pd, md := a["org_pattack"], a["org_mattack"], a["org_pdefend"], a["org_mdefend"]
	speed, crit, reach, spread := d.Attack.Speed, d.Attack.Critical, d.Attack.Reach, 5+int32(math.Sqrt(float64(w.npc.Level)))
	for _, v := range s.companion.gear {
		t := v.def.stats
		switch v.EquippedSlot {
		case 7:
			pa, ma, speed, crit, reach, spread = t["pAtk"], t["mAtk"], t["pAtkSpd"], t["critRate"], t["pAtkRange"], t["randomDamage"]
		case 10:
			pd += t["pDef"]
			md += t["mDef"]
		}
	}
	x := companionStats{float64(pa) * factor(&m.str, d.Str) * lm, float64(ma) * math.Pow(factor(&m.intel, d.Int)*lm, 2), float64(pd) * lm, float64(md) * factor(&m.men, d.Men) * lm, int32(math.Round(float64(speed) * dex)), int32(math.Round(float64(crit) * dex * 10)), spread, reach, int32(float64(d.Run.Speed) * dex)}
	if now.Before(s.companion.defend) {
		buff := s.game.gludio.Powers[w.npc.ID][1004].Stats
		x.defence *= buff["pDef"]
		x.mDef *= buff["mDef"]
		x.speed = int32(math.Round(float64(speed) * dex * buff["pAtkSpd"]))
		x.run = int32(float64(x.run) * buff["runSpd"])
	}
	s.scaleServitor(&x, now)
	return x
}
