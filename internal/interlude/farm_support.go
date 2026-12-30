package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

type farmSpell struct {
	herbEffect
	reach, escape, initial, cost int32
	attack                       *attackSkill
}

type farmSupport struct {
	attacks  []farmSpell
	buffs    []farmSpell
	recovery farmSpell
}

// FeedableBeasts chooses the template. The template chooses the skill ranks.
func (c *careerPack) loadFarmSupport(root string) error {
	defs := map[int32]skillDefinition{}
	for _, lo := range []int{5100, 5200} {
		var doc struct {
			Skills []skillDefinition `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &doc); err != nil {
			return err
		}
		for _, d := range doc.Skills {
			if d.ID >= 5186 && d.ID <= 5201 {
				defs[d.ID] = d
			}
		}
	}
	for id := 16013; id <= 16018; id++ {
		n := c.summons[id]
		support := new(farmSupport)
		for _, ref := range n.SkillList {
			if ref.ID < 5186 || ref.ID > 5201 {
				continue
			}
			rank, err := strconv.ParseInt(ref.Level, 10, 16)
			d := defs[ref.ID]
			if err != nil || rank < 1 || len(d.Effects) != 1 {
				return fmt.Errorf("invalid farm skill %d on %d", ref.ID, id)
			}
			if farmDebuff(ref.ID) {
				d.DisplayLevel = int32(rank)
				w, err := d.farmAttack()
				if err != nil {
					return fmt.Errorf("farm debuff %d on %d: %w", ref.ID, id, err)
				}
				support.attacks = append(support.attacks, w)
				continue
			}
			if d.TargetKind != "OWNER_PET" {
				return fmt.Errorf("invalid farm skill %d on %d", ref.ID, id)
			}
			d.DisplayLevel = int32(rank)
			w := farmSpell{}
			w.id, w.level = d.ID, d.DisplayLevel
			for dst, raw := range map[*int32]string{&w.hit: d.RawHit, &w.reuse: d.RawDelay, &w.reach: d.RawRange, &w.escape: d.RawEffectRange, &w.initial: d.RawInitial, &w.cost: d.RawCost, &w.magicLevel: d.RawMagic} {
				v, e := d.scalar(raw)
				if e != nil || v < 1 || v != float64(int32(v)) {
					return fmt.Errorf("invalid farm skill %d parameter %q", d.ID, raw)
				}
				*dst = int32(v)
			}
			e := d.Effects[0]
			if w.id == 5195 || w.id == 5200 {
				w.amount, err = d.scalar(e.Power)
				if err != nil || w.amount <= 0 || w.id == 5195 && e.Name != "Heal" || w.id == 5200 && e.Name != "ManaHealByLevel" {
					return fmt.Errorf("invalid farm recovery %d", w.id)
				}
				support.recovery = w
				continue
			}
			priority, err := d.scalar(d.Priority)
			seconds, durErr := strconv.Atoi(d.Lifetime)
			if err != nil || durErr != nil || seconds <= 0 || priority < 1 || d.Group == "" || e.Name != "Buff" {
				return fmt.Errorf("invalid farm buff %d", w.id)
			}
			w.priority, w.group, w.duration = int32(priority), d.Group, time.Duration(seconds)*time.Second
			switch {
			case len(e.Mul) == 1:
				w.stat = e.Mul[0].Stat
				w.amount, err = d.scalar(e.Mul[0].Raw)
			case e.Add.Stat != "":
				w.stat = e.Add.Stat
				w.amount, err = d.scalar(e.Add.Value)
			case e.Sub.Stat == "cancel":
				w.stat = e.Sub.Stat
				w.amount, err = d.scalar(e.Sub.Raw)
			}
			if err != nil || w.amount <= 0 {
				return fmt.Errorf("invalid farm stat %d", w.id)
			}
			support.buffs = append(support.buffs, w)
		}
		if len(support.attacks) != 2 || support.attacks[0].id == support.attacks[1].id || len(support.buffs) != 5 || support.recovery.id == 0 {
			return fmt.Errorf("missing support on beast %d", id)
		}
		n.farm = support
	}
	return nil
}
