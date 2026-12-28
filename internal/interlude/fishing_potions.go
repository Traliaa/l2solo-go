// CT0 ConditionPlayerActiveSkillId, Player.getRandomFishLvl and DispelBySlot.
package interlude

import (
	"context"

	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/storage"
)

type fishingPotion struct {
	required, rank, level int32
	duration              time.Duration
}

func (p *gamePack) loadFishPotions(root string, f *fishingData) error {
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/02200-02299.xml"), &batch); err != nil {
		return err
	}
	var d skillDefinition
	for _, row := range batch.Skills {
		if row.ID == 2274 {
			d = row
		}
	}
	if d.Group != "FISHING_MASTERY_DOWN" {
		return fmt.Errorf("missing fishing mastery potion")
	}
	seconds, err := d.scalar(d.Lifetime)
	if err != nil {
		return err
	}
	var req []string
	for _, tbl := range d.Tables {
		if tbl.Name == "#active_skill_id_lvl" {
			req = strings.Fields(tbl.Values)
		}
	}
	f.potions = map[int32]fishingPotion{}
	for _, id := range []int32{8193, 8194, 8195, 8196, 8197, 8198, 8199, 8200, 8202} {
		item, e := p.readItem(root, id)
		if e != nil {
			return e
		}
		p.defs[id] = item
		if item.handler != "ItemSkills" {
			return fmt.Errorf("missing fishing potion %d", id)
		}
		if id == 8202 && item.shotSkill == 2275 && item.shotLevel == 1 {
			f.potions[id] = fishingPotion{}
			continue
		}
		if item.shotSkill != 2274 || item.shotLevel < 1 || int(item.shotLevel) > len(req) {
			return fmt.Errorf("invalid potion %d", id)
		}
		d.DisplayLevel = item.shotLevel
		power, e := d.scalar(d.RawPower)
		if e != nil {
			return e
		}
		raw, ok := strings.CutPrefix(req[item.shotLevel-1], "1315,")
		minRank, e := strconv.ParseInt(raw, 10, 32)
		if !ok || e != nil || minRank < 1 || power > 27 {
			return fmt.Errorf("invalid potion requirement %d", id)
		}
		f.potions[id] = fishingPotion{int32(minRank), item.shotLevel, int32(power), time.Duration(seconds) * time.Second}
	}
	return nil
}

func (s *play) drinkFishing(item *held, p fishingPotion, now time.Time) error {
	if p.required > 0 {
		var rank int32
		for _, d := range s.base().skills {
			if d.ID == 1315 {
				rank = d.DisplayLevel
			}
		}
		if rank < p.required {
			return s.send(packet{37})
		}
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, item, 1) })
	if err != nil {
		return s.exchangeResult(err)
	}
	s.applyFishingEffect(p, now.Add(p.duration))
	return s.send(s.bag().list(0), s.effects(now), s.info())
}

func (s *play) applyFishingEffect(p fishingPotion, until time.Time) {
	delete(s.boosts, 2274)
	if p.rank > 0 {
		if s.boosts == nil {
			s.boosts = map[int32]herbEffect{}
		}
		s.boosts[2274] = herbEffect{id: 2274, level: p.rank, amount: float64(p.level), until: until, duration: p.duration, group: "FISHING_MASTERY_DOWN"}
	}

}
