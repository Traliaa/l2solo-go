package interlude

import (
	"math"
	"path/filepath"
	"strconv"
)

// The legacy Cleric template inherits only Mystic lessons. Resolve the
// optional corpse spell separately. This does not grant training, change
// trainer menus or let clients cast a skill on another player's corpse.
func (p *gamePack) bindPartyRevival(root string, lessons []skillLearn) {
	var file struct {
		Skills []skillDefinition `xml:"skill"`
	}
	loaded := false
	for _, lesson := range lessons {
		if lesson.ID != 1016 || lesson.Level < 1 || !lesson.NPC || lesson.Auto || lesson.Cost <= 0 || lesson.Required < 20 {
			continue
		}
		if !loaded {
			if readDataXML(filepath.Join(root, "data", "stats", "skills", "01000-01099.xml"), &file) != nil {
				return
			}
			loaded = true
		}
		for _, raw := range file.Skills {
			if raw.ID != 1016 {
				continue
			}
			if d, ok := raw.revivalRank(lesson.Level); ok {
				lesson.Def = d
				p.partyRevival = append(p.partyRevival, lesson)
			}
		}
	}
}

func (d skillDefinition) revivalRank(rank int32) (skillDefinition, bool) {
	if d.ID != 1016 || d.Mode != "A1" || d.TargetKind != "CORPSE_PLAYER" || rank < 1 || len(d.Effects) != 1 || d.Effects[0].Name != "Resurrection" || d.Ranks == "" {
		return d, false
	}
	for _, cost := range []string{d.HPConsume, d.Reagent, d.ReagentCount} {
		if cost != "" && cost != "0" {
			return d, false
		}
	}
	d.DisplayLevel = rank
	d.DisplayID = d.ID
	var reach int32
	params := map[*int32]string{&reach: d.RawRange, &d.Cost: d.RawCost, &d.Hit: d.RawHit, &d.Delay: d.RawDelay}
	if d.RawInitial != "" && d.RawInitial != "0" {
		params[&d.Initial] = d.RawInitial
	}
	for dst, ref := range params {
		v, err := d.scalar(ref)
		if err != nil || v != math.Trunc(v) || v > math.MaxInt32 {
			return d, false
		}
		*dst = int32(v)
	}
	d.RawRange = strconv.Itoa(int(reach))
	if power := d.Effects[0].Power; power != "" && power != "0" {
		v, err := d.scalar(power)
		if err != nil {
			return d, false
		}
		d.Bonus = v
	}
	_, ok := supportRank(d)
	return d, ok
}
