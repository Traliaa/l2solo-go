package interlude

import (
	"sort"
	"time"
)

// CT0 character_summon_skills_save is keyed by owner, class slot and
// reference skill, not the temporary NPC object or summon rank. The owner
// is implicit in the skill-state transaction. Older readers see a harmless
// summon stamp with neither reuse nor a player effect.
type savedServitor struct {
	Slot             int32
	HP, MP           int32
	LifeMS, UpkeepMS int64
	Effects          []servitorEffectRow
}

type servitorEffectRow struct {
	ID, Rank, Seconds int32
}

func (s *play) snapshotServitor(now time.Time, active bool) savedSkill {
	if !s.pet.servitor() || s.pet.dead || s.companion.hp <= 0 || s.seat != nil && s.seat.olympiad {
		return savedSkill{}
	}
	w := s.pet.template.summon
	if w.ID <= 0 || w.Rank <= 0 {
		return savedSkill{}
	}
	c := &s.companion
	v := &savedServitor{Slot: s.activeSlot}
	if active && !w.Siege && c.expires.After(now) {
		v.LifeMS = c.expires.Sub(now).Milliseconds()
		v.UpkeepMS = max(0, c.upkeep.Sub(now).Milliseconds())
		v.HP, v.MP = c.hp, c.mp
	}
	add := func(id, rank int32, until time.Time) {
		if seconds := pausedSeconds(until, now); seconds > 0 {
			v.Effects = append(v.Effects, servitorEffectRow{id, rank, seconds})
		}
	}
	for id, h := range c.boons {
		add(id, h.level, h.until)
	}
	if b := c.blessing; servitorBuff(b.id) {
		add(b.id, 1, b.until)
	}
	if s.game.gludio != nil {
		powers := s.game.gludio.Powers[w.NPCID]
		if p := powers[4378]; p != nil {
			add(p.ID, p.Rank, c.reflect)
		}
		if p := powers[4711]; p != nil {
			add(p.ID, p.Rank, c.defend)
		}
	}
	if len(v.Effects) == 0 && v.LifeMS == 0 {
		return savedSkill{}
	}
	sort.Slice(v.Effects, func(i, j int) bool { return v.Effects[i].ID < v.Effects[j].ID })
	return savedSkill{skillStamp: skillStamp{ID: w.ID, Rank: w.Rank}, Servitor: v}
}

func (s *play) rememberServitor(row savedSkill) {
	if row.Servitor == nil {
		return
	}
	if s.pausedServitors == nil {
		s.pausedServitors = make(map[[2]int32]savedSkill)
	}
	s.pausedServitors[[2]int32{row.Servitor.Slot, row.ID}] = row
}

func (s *play) appendServitors(rows []savedSkill, now time.Time) []savedSkill {
	start := len(rows)
	for _, r := range s.pausedServitors {
		rows = append(rows, r)
	}
	if v := s.snapshotServitor(now, true); v.Servitor != nil {
		rows = append(rows, v)
	}
	summons := rows[start:]
	sort.Slice(summons, func(i, j int) bool {
		a, b := summons[i], summons[j]
		if a.Servitor.Slot != b.Servitor.Slot {
			return a.Servitor.Slot < b.Servitor.Slot
		}
		return a.ID < b.ID
	})
	return rows
}

// A recalled servitor keeps its buffs for the next paid summon. Only a
// servitor present at logout may reappear without another cast.
func (s *play) resumeServitor(now time.Time) error {
	if s.game.gludio == nil {
		return nil
	}
	// A single owner can only have one active summon. Never grant a free
	// summon from an ambiguous snapshot, or carry vitals into a paid cast.
	var active int32
	for key, row := range s.pausedServitors {
		v := row.Servitor
		if v.LifeMS <= 0 {
			continue
		}
		if key[0] != s.activeSlot || v.HP <= 0 {
			v.LifeMS = 0
			continue
		}
		if active != 0 {
			s.pausedServitors[[2]int32{s.activeSlot, active}].Servitor.LifeMS = 0
			v.LifeMS = 0
			continue
		}
		active = row.ID
	}
	if active == 0 {
		return nil
	}
	v := s.pausedServitors[[2]int32{s.activeSlot, active}].Servitor
	if v.LifeMS == 0 {
		return nil
	}
	for _, d := range s.base().skills {
		if d.ID != active || d.disabled {
			continue
		}
		w := s.game.gludio.bySkill[[2]int32{d.ID, d.DisplayLevel}]
		if w != nil && !w.Siege && s.canSummonServitor(s.battlefield, w) {
			return s.spawnCompanion(&w.template, 0, now)
		}
	}
	v.LifeMS = 0
	return nil
}

func (s *play) restoreServitorEffects(now time.Time) {
	w := s.pet.template.summon
	key := [2]int32{s.activeSlot, w.ID}
	v := s.pausedServitors[key].Servitor
	if v == nil {
		return
	}
	delete(s.pausedServitors, key)
	if s.seat != nil && s.seat.olympiad {
		return
	}
	c := &s.companion
	for _, e := range v.Effects {
		if e.Seconds <= 0 {
			continue
		}
		remaining := time.Duration(e.Seconds) * time.Second
		switch {
		case servitorBuff(e.ID):
			if e.Rank == 1 && e.Seconds <= 300 && c.blessing.id == 0 {
				c.blessing = herbEffect{id: e.ID, until: now.Add(remaining)}
			}
		case secondBoon(e.ID).ranks > 0 || petHealOverTime(e.ID):
			h := s.game.effectCatalog()[[2]int32{e.ID, e.Rank}]
			if h.id != e.ID || h.level != e.Rank || remaining > h.duration || c.boons[e.ID].id != 0 {
				continue
			}
			if c.boons == nil {
				c.boons = make(map[int32]herbEffect)
			}
			if petHealOverTime(e.ID) {
				if greaterHeal(e.ID) && (c.boons[1217].id != 0 || c.boons[1219].id != 0) || h.period <= 0 {
					continue
				}
				h.next = now.Add(h.period)
			}
			h.until = now.Add(remaining)
			c.boons[e.ID] = h
		case (e.ID == 4378 || e.ID == 4711) && s.game.gludio != nil:
			p := s.game.gludio.Powers[w.NPCID][uint32(e.ID)]
			if p == nil || p.Rank != e.Rank || e.Seconds > p.AbnormalTime {
				continue
			}
			if e.ID == 4378 {
				c.reflect = now.Add(remaining)
			} else {
				c.defend = now.Add(remaining)
			}
		}
	}
	if v.LifeMS > 0 {
		c.hp = min(v.HP, s.servitorMaxHP(now))
		c.mp = min(max(0, v.MP), s.pet.template.stats["org_mp"])
		c.expires = now.Add(time.Duration(min(v.LifeMS, int64(w.LifeTime)*1000)) * time.Millisecond)
		c.upkeep = now.Add(time.Duration(min(max(0, v.UpkeepMS), w.interval().Milliseconds())) * time.Millisecond)
	}
}
