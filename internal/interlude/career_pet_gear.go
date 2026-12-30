package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"l2solo/internal/gamedata"
	db "l2solo/internal/interlude/profession/professiondb"
)

func (p *gamePack) loadCareerPetGear(root string) error {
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
					if node.XMLName.Local != "player" || a.Name.Local != "categoryType" || a.Value != "WOLF" && a.Value != "HATCHLING_GROUP" {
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
func (s *play) togglePetGear(v held) error {
	if !s.pet.template.accepts(v.def) {
		return s.send(packet{0x64}.ints(972, 0))
	}
	msg := int32(1024)
	var next petBag
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		if r.Hp <= 0 {
			return errRefused
		}
		q := db.New(tx)
		b, err := s.game.readPetBag(ctx, q, r.ControlID)
		if err != nil {
			return err
		}
		for _, i := range b {
			if i.ObjectID != v.ObjectID || i.ItemID != v.ItemID || i.EquippedSlot != v.EquippedSlot {
				continue
			}
			if err = q.UnequipPet(ctx, db.UnequipPetParams{ControlID: r.ControlID, Slot: i.def.slot}); err != nil {
				return err
			}
			if i.EquippedSlot < 0 {
				count, e := q.EquipPet(ctx, db.EquipPetParams{Slot: i.def.slot, ControlID: r.ControlID, ObjectID: i.ObjectID})
				if e != nil {
					return e
				}
				if count != 1 {
					return errRefused
				}
			} else {
				msg = 1025
			}
			next, err = s.game.readPetBag(ctx, q, r.ControlID)
			return err
		}
		return errRefused
	})
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	if err != nil {
		return err
	}
	s.career.pet.bag = next
	s.publishPeer()
	return s.send(packet{0x64}.ints(msg, 1, 3, v.ItemID), next.list(), s.currentPetInfo())
}

type petStats struct {
	gear                                                       [2]int32
	attack, defence, magic, mDef                               float64
	reach, speed, casting, critical, spread, run, hit, evasion int32
}

func (s *play) petStats(now time.Time) petStats {
	w := s.pet.template
	p := &s.career.pet
	level, a := p.xp.stats(w)
	b := w.base[level]
	d := w.npc.Stats
	m := s.game.mods
	dex := m.dexAt(d.Dex)
	lm := float64(level+89) / 100
	v := petStats{gear: p.bag.gear(), reach: d.Attack.Reach, spread: 5 + int32(math.Sqrt(float64(level))), hit: accuracy(d.Dex, level, d.Attack.Hit), evasion: accuracy(d.Dex, level, 0)}
	speed, crit := d.Attack.Speed, d.Attack.Critical
	for _, i := range p.bag {
		t := i.def.stats
		switch i.EquippedSlot {
		case 7:
			b.attack, b.magic = float64(t["pAtk"]), float64(t["mAtk"])
			speed, crit, v.reach, v.spread = t["pAtkSpd"], t["critRate"], t["pAtkRange"], t["randomDamage"]
		case 10:
			b.defence += float64(t["pDef"])
			b.mDef += float64(t["mDef"])
		}
	}
	v.attack = b.attack * factor(&m.str, d.Str) * lm
	v.magic = b.magic * math.Pow(factor(&m.intel, d.Int)*lm, 2)
	v.defence = b.defence * lm
	v.mDef = b.mDef * factor(&m.men, d.Men) * lm
	v.critical = int32(math.Round(float64(crit) * dex * 10))
	v.run = int32(float64(d.Run.Speed) * dex)
	spd := float64(speed) * dex
	if h := p.ailments["ATTACK_TIME_UP"]; now.Before(h.until) {
		spd *= h.amount
	}
	if h := p.ailments["PD_DOWN"]; now.Before(h.until) {
		v.defence *= h.amount
	}
	if h := p.ailments["MD_DOWN"]; now.Before(h.until) {
		v.mDef *= h.amount
	}
	if h := p.ailments["SPEED_DOWN"]; now.Before(h.until) {
		v.run = int32(float64(v.run) * h.amount)
	}
	if h := p.ailments["PA_DOWN"]; now.Before(h.until) {
		v.attack *= h.amount
	}
	if now.Before(p.effects[4711]) {
		buff := w.commands[1004]
		v.defence *= buff.pDef
		v.mDef *= buff.mDef
		spd *= buff.speed
		v.run = int32(float64(v.run) * buff.run)
	}
	v.speed = int32(math.Round(spd))
	v.casting = int32(math.Round(333 * factor(&m.wit, d.Wit)))
	if float32(p.fed) < float32(w.hungry)/100*float32(a["max_meal"]) {
		v.speed /= 2
		v.casting /= 2
	}
	return v
}
