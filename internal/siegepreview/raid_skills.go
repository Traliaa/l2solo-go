package siegepreview

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed raid_rules.json
var raidRulesData []byte

type raidRule struct {
	ID, Level                                        int
	Kind, Effect, Area                               string
	Magic                                            bool
	Radius, Chance, Range                            float64
	Duration, Cast, Reuse, Cost, Power, Period, Tick int64
	Stats                                            map[string]float64
}

var raidRules = func() map[[2]int]raidRule {
	var rows []raidRule
	if err := json.Unmarshal(raidRulesData, &rows); err != nil {
		panic(err)
	}
	out := map[[2]int]raidRule{}
	for _, row := range rows {
		out[[2]int{row.ID, row.Level}] = row
	}
	for _, spells := range highSpells {
		for _, a := range spells {
			k := [2]int{a.ID, 1}
			if _, exists := out[k]; exists {
				panic("duplicate epic ability")
			}
			a.Level = 1
			out[k] = a
		}
	}
	return out
}()

func (r *RegionIndex) learnRaidSkills(b bossData, ranks []npcRank, templates []npcSpell) error {
	book := map[[2]int]Skill{}
	for _, v := range templates {
		if v.Template.Passive {
			continue
		}
		for _, l := range v.Levels {
			k := [2]int{v.SelfID, l.Level}
			a, ok := raidRules[k]
			if !ok {
				continue
			}
			s := Skill{ID: v.SelfID, Level: l.Level, Kind: "raid_spell", Range: v.Template.Distance, Power: int64(l.Power), Cost: int64(l.MP), CastMS: int64(v.Time.HitTime), ReuseMS: int64(v.Time.Reuse), Duration: int64(v.Time.Buff), Physical: !a.Magic, Effect: a.Effect, Radius: a.Radius, Aura: a.Area == "aura", BaseChance: a.Chance}
			if a.Power > 0 {
				s.Power = a.Power
			}
			if a.Duration > 0 {
				s.Duration = a.Duration
			}
			if a.Cast > 0 {
				s.CastMS = a.Cast
			}
			if a.Reuse > 0 {
				s.ReuseMS = a.Reuse
			}
			if a.Cost > 0 {
				s.Cost = a.Cost
			}
			if a.Range > 0 {
				s.Range = a.Range
			}
			if s.Effect != "" && s.Duration <= 0 {
				s.Duration = 3000
			}
			if s.Range <= 0 {
				s.Range = 100
			}
			switch s.Effect {
			case "boss_might":
				s.Effect = "might"
			case "boss_shield":
				s.Effect = "shield"
			case "boss_haste":
				s.Effect = "haste"
			case "weaken_p_atk", "decrease_p_atk":
				s.Effect = "curse_weakness"
			}
			for _, key := range []string{"pAtkMul", "pDefMul", "pAtkSpdMul", "runSpdMul", "reflectDam", "maxMpAdd"} {
				if n := a.Stats[key]; n != 0 {
					s.Factor = n
					break
				}
			}
			book[k] = s
		}
	}
	for _, rank := range ranks {
		k := [2]int{rank.SkillID, rank.Level}
		a, ok := raidRules[k]
		if !ok {
			continue
		}
		if a.Kind == "passive" {
			id := int64(rank.NPCID)
			u, ok := r.templates[id]
			if !ok {
				continue
			}
			if u.Resist == nil {
				u.Resist = map[string]float64{}
			}
			for key, n := range a.Stats {
				switch key {
				case "fireVuln":
					u.Resist["fire"] = n
				case "bowWpnVuln":
					u.Resist["bow"] = n
				case "pDefMul":
					u.Defence *= n
				case "pCritDamageMul", "pCritRateMul":
					if u.Physical == nil {
						p := (&combatant{Fighter: &u}).profile()
						p.Critical = 40
						u.Physical = &p
					}
					if key == "pCritDamageMul" {
						u.Physical.CritDamageMul = n
					} else {
						u.Physical.Critical *= n
					}
				default:
					if len(key) > 4 && key[len(key)-4:] == "Vuln" {
						u.Resist[key[:len(key)-4]] = n
					}
				}
			}
			r.templates[id] = u
			continue
		}
		s, ok := book[k]
		if !ok {
			return fmt.Errorf("missing CT0 raid skill %v", k)
		}
		b.skills[rank.NPCID] = append(b.skills[rank.NPCID], s)
	}
	return nil
}

func (c *combatant) mpLimit() int64 {
	n := c.MaxMP
	for _, a := range c.Effects {
		if a.Skill.Effect == "decrease_max_mp" {
			n += int64(a.Skill.Factor)
		}
	}
	return max(0, n)
}
func (r raidRule) friendly() bool {
	return r.Area == "clan" || r.Kind == "hot" || r.Kind == "heal" || r.Effect == "boss_might" || r.Effect == "boss_shield" || r.Effect == "boss_haste" || r.Effect == "boss_reflect_damage"
}

func (e *encounter) chooseRaidSkill(c, o, boss *combatant, g *Guard) {
	skills := e.regions.boss.skills[int(g.Post.Template)]
	for i := range skills {
		n := (g.Raid.Cursor + i) % len(skills)
		s := skills[n]
		if (s.ID == 4689 || s.ID == 4690) && c.HP*2 > c.MaxHP {
			continue
		}
		a := raidRules[[2]int{s.ID, s.Level}]
		target := o
		if a.friendly() {
			target = c
			if a.Kind == "heal" {
				if g.Raid.Boss == 12001 || g.Raid.Boss == 12169 || boss.HP*4 >= boss.MaxHP*3 {
					continue
				}
				target = boss
			}
			if a.Kind == "hot" && boss.HP == boss.MaxHP && c.HP == c.MaxHP {
				continue
			}
		}
		if s.Effect != "" && target.has(s.Effect) && a.Kind != "damageEffect" {
			continue
		}
		if e.begin(c, target, s) {
			g.Raid.Cursor = (n + 1) % len(skills)
			g.Raid.Next = e.at + max(1000, s.CastMS)
			return
		}
	}
}

func (e *encounter) raidImpact(c, o *combatant, s Skill) {
	a := raidRules[[2]int{s.ID, s.Level}]
	if a.Kind == "heal" {
		e.applyRaidHeal(c, o, s.Power, s.ID)
		return
	}
	targets := []*combatant{o}
	if a.Area != "" {
		targets = nil
		center := c
		if a.Area == "area" {
			center = o
		}
		radius := s.Radius
		if a.Area == "clan" {
			radius = 1000
		}
		for _, v := range e.all {
			if !v.present() || distance(center.Actor.Position, v.Actor.Position) > radius || !e.visible(c, v) {
				continue
			}
			if a.Area == "clan" {
				if v.id >= 0 {
					continue
				}
				r := e.world.Guards[-v.id].Raid
				if r == nil || r.Boss != e.world.Guards[-c.id].Raid.Boss {
					continue
				}
			} else if v.id < 0 || !c.enemy(v) || !e.zoneAccess(c, v) {
				continue
			}
			targets = append(targets, v)
		}
	}
	for _, v := range targets {
		if a.Kind == "damage" || a.Kind == "damageEffect" || a.Kind == "blow" {
			n := int64(e.rawDamage(c, v, s, Charge{}))
			if n > 0 {
				before := v.HP
				e.damage(blow{c, v, n}, "raid_skill")
				if s.ID == 4218 || s.ID == 4192 || s.ID == 4193 || s.ID == 4316 {
					c.HP = min(c.MaxHP, c.HP+(before-v.HP)/2)
				}
			}
		}
		if !v.present() || s.Effect == "" || v.has(s.Effect) {
			continue
		}
		if !a.friendly() && e.world.wildRoll()*100 >= s.BaseChance*v.vulnerability(s.Effect) {
			continue
		}
		effect := s
		if a.friendly() {
			effect.Kind = "buff"
		} else {
			effect.Kind = "debuff"
		}
		status := Status{Source: c.id, Until: e.at + s.Duration}
		if a.Period > 0 {
			status.Tick = e.at + a.Period
			status.Period = a.Period
			effect.Power = a.Tick
			if a.Kind == "hot" {
				effect.Kind = "raid_hot"
			}
		}
		status.Skill = effect
		v.Effects = slices.DeleteFunc(v.Effects, func(x Status) bool { return x.Skill.similar(effect) })
		v.Effects = append(v.Effects, status)
		if s.Effect == "decrease_max_mp" {
			v.MP = min(v.MP, v.mpLimit())
		}
		if v.disabled() {
			v.Casting = nil
			e.used[v.id] = true
		}
		e.log("raid_effect", c, v, int64(s.ID))
	}
}
