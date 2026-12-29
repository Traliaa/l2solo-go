package interlude

import (
	"encoding/json"
	"fmt"
	"l2solo/internal/storage"
	"time"
)

func decodeDefences(row storage.InterludeCastle, m *castleMap) (improvements, []hiredGuard, error) {
	var levels improvements
	var hired []hiredGuard
	if len(row.Fortifications) > 0 {
		if err := json.Unmarshal(row.Fortifications, &levels); err != nil {
			return nil, nil, err
		}
	}
	for k, v := range levels {
		_, pair := gludioPairs[k]
		door := pair && (v == 2 || v == 3 || v == 5)
		trap := (k == "Trap0" || k == "Trap1") && v == 1
		if !door && !trap {
			return nil, nil, fmt.Errorf("invalid Gludio upgrade %q", k)
		}
	}
	if len(row.Mercenaries) > 0 {
		if err := json.Unmarshal(row.Mercenaries, &hired); err != nil {
			return nil, nil, err
		}
	}
	for _, h := range hired {
		if h.Item == 0 || m.tickets[h.Item].Item == 0 || !insideAreas(m.Hall)(h.X, h.Y, h.Z) {
			return nil, nil, fmt.Errorf("invalid Gludio hire %d", h.Item)
		}
	}
	return levels, hired, nil
}
func (g *Game) spawnCastleArmy(f *NobleField, hired []hiredGuard, levels improvements, old *NobleField) {
	m := g.gludio
	for i, r := range m.Towers {
		d := m.defs[r[3]]
		hp := int32(d.Stats.HP.Value * g.mods.conAt(d.Stats.Con))
		n := &npc{castleTower: true, id: 0x32000000 + int32(i), data: d, point: point{r[0], r[1], r[2]}, hp: hp, maxHP: hp}
		f.towers = append(f.towers, n)
		if i >= 3 && levels[fmt.Sprint("Trap", i-3)] == 1 {
			f.traps = append(f.traps, castleTrap{n, m.Traps[r[4]], m.Traps[r[5]]})
		}
	}
	if old != nil {
		return
	}
	for i, h := range hired {
		d := m.defs[m.tickets[h.Item].NPC]
		hp := int32(d.Stats.HP.Value * g.mods.conAt(d.Stats.Con))
		f.guards = append(f.guards, &npc{mobileHire: m.tickets[h.Item].Mobile, castleGuard: true, id: 0x33000000 + int32(i), data: d, point: point{h.X, h.Y, h.Z}, heading: h.Heading, hp: hp, maxHP: hp})
	}
	for _, guard := range f.guards {
		guard.passiveUntil = f.start.Add(10 * time.Second)
		guard.guardSkill = m.guardSkill(guard.data)
		kind := guard.data.Stats.Attack.Kind
		guard.mobileHire = (guard.mobileHire || guard.data.ID >= 35064) && (kind == "SWORD" || kind == "POLE")
		for _, tower := range f.towers[:3] {
			if guard.control == nil || distance3(guard.point, tower.point) < distance3(guard.point, guard.control.point) {
				guard.control = tower
			}
		}
	}
}

type castleTrap struct {
	tower        *npc
	slow, damage territory
}

func (s *play) trapTick(now time.Time) error {
	slow, hurt := false, false
	if f := s.battlefield; f != nil && !f.retired.Load() && s.health > 0 && !f.castle.Defenders[s.actor.clan.id] {
		p := position(s.selected)
		for _, trap := range f.traps {
			if trap.tower.destroyed.Load() {
				continue
			}
			slow = slow || trap.slow.includes(p)
			hurt = hurt || trap.damage.includes(p)
		}
	}
	var out []packet
	if slow != s.swamp {
		s.swamp = slow
		out = append(out, s.info())
	}
	if !hurt {
		s.trapNext = time.Time{}
	} else if s.trapNext.IsZero() {
		s.trapNext = now.Add(10 * time.Millisecond)
	} else if !now.Before(s.trapNext) {
		s.trapNext = now.Add(5 * time.Second)
		out = append(out, s.takeDamageAt(200, now)...)
	}
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}
func (t territory) includes(p point) bool {
	return p.z >= t.Min && p.z <= t.Max && t.contains(p.x, p.y)
}
