// Selected active C4 skills from L2Solo a09aef1. Fighters receive only
// learned ranks, from the class tree or an explicit scenario loadout.
package siegepreview

import (
	"encoding/json"
	"errors"
	"io"
)

type Skill struct {
	Undispellable                              bool
	BaseChance, MagicLevel                     float64
	ID, Level                                  int
	Kind, Effect, Family                       string
	Range, Radius, Factor                      float64
	Power, Cost, HP, CastMS, ReuseMS, Duration int64
	Aura, Physical                             bool
}
type Book map[[2]int]Skill

// ReadSkills reads only the supported subset of Skills/Active/active.json.
// Death Spike is the only supported item-consuming attack (one cursed bone).
func ReadSkills(r io.Reader) (Book, error) {
	var rows []struct {
		SelfID   int
		Template struct {
			Passive, Spell bool
			Distance       float64
		}
		Time   struct{ HitTime, Reuse, Buff int64 }
		Levels []struct {
			Level                     int
			Power                     float64
			MP, HP, ItemCount, ItemID int64
		}
	}
	if err := json.NewDecoder(r).Decode(&rows); err != nil {
		return nil, err
	}
	book := Book{}
	for _, row := range rows {
		if row.Template.Passive {
			continue
		}
		for _, l := range row.Levels {
			bone := row.SelfID == 1148 && l.ItemID == 2508 && l.ItemCount == 1
			if (l.ItemCount != 0 || row.SelfID == 1148) && !bone || l.Level <= 0 || l.MP < 0 || l.HP < 0 {
				continue
			}
			s := Skill{ID: row.SelfID, Level: l.Level, Power: int64(l.Power), Cost: l.MP, HP: l.HP, Range: max(0, row.Template.Distance), Physical: !row.Template.Spell,
				CastMS: row.Time.HitTime, ReuseMS: row.Time.Reuse, Duration: row.Time.Buff}
			switch s.ID {
			case 28:
				s.Kind = "taunt"
			case 18:
				s.Kind = "taunt"
				s.Radius = 200
				s.Aura = true
			case 92:
				s.Kind = "control"
				s.Effect = "stun"
			case 1013:
				s.Kind = "recharge"
			case 1157:
				s.Kind = "convert"
			case 1064:
				s.Kind = "control"
				s.Effect = "silence"
			case 1069, 1097:
				s.Kind = "control"
				s.Effect = "sleep"
			case 1169:
				s.Kind = "control"
				s.Effect = "fear"
			case 1201, 1208:
				s.Kind = "control"
				s.Effect = "root"
				if s.ID == 1208 {
					s.Aura = true
					s.Radius = 200
				}
			case 1148, 1234:
				s.Kind = "damage"
			case 1263:
				s.Kind, s.Effect, s.Factor = "debuff", "curse_gloom", .77
				s.MagicLevel = skillLevel(s.Level, []int{44, 48, 52, 56, 58, 60, 62, 64, 66, 68, 70, 72, 74})
			case 1164:
				s.Kind = "debuff"
				s.Effect = "curse_weakness"
				s.Factor = .77
				if l.Level == 1 {
					s.Factor = .83
				} else if l.Level <= 5 {
					s.Factor = .8
				}
			case 1040, 1059, 1068, 1085:
				if l.Level > 3 {
					continue
				}
				s.Kind = "buff"
				index := l.Level - 1
				switch s.ID {
				case 1040:
					s.Effect = "shield"
					s.Factor = []float64{1.08, 1.12, 1.15}[index]
				case 1059:
					s.Effect = "empower"
					s.Factor = []float64{1.55, 1.65, 1.75}[index]
				case 1068:
					s.Effect = "might"
					s.Factor = []float64{1.08, 1.12, 1.15}[index]
				case 1085:
					s.Effect = "acumen"
					s.Factor = []float64{1.15, 1.23, 1.30}[index]
				}
			case 264, 275, 276:
				s.Kind = "buff"
				s.Aura = true
				s.Radius = 1000
				switch s.ID {
				case 264:
					s.Effect = "song_of_earth"
					s.Factor = 1.25
				case 275:
					s.Effect = "dance_of_fury"
					s.Factor = 1.15
				case 276:
					s.Effect = "dance_of_concentration"
					s.Factor = 1.30
				}
			case 8, 50:
				s.Kind = "focus"
			case 1078:
				if s.Level > 6 {
					continue
				}
				s.Kind = "buff"
				s.Effect = "concentration"
			case 7, 9, 17, 35:
				s.Kind = "damage"
				s.Radius = 200
				switch s.ID {
				case 7:
					s.Radius = 205
				case 35:
					s.Radius = 150
				}
			case 24, 347:
				s.Kind = "damage"
				s.Radius = 150
				s.Aura = s.ID == 347
			case 343, 344, 5, 6, 54, 261, 284, 345, 346, 3, 16, 29, 30, 56, 263, 1177, 1175, 1230, 1239:
				s.Kind = "damage"
			case 1171, 1176, 1181, 1295, 1296:
				s.Kind = "damage"
				s.Radius = 200
				s.Aura = s.ID == 1171
				if s.ID == 1296 {
					s.Radius = 100
				}
			default:
				if !defensiveSkill(&s) {
					continue
				}
			}
			if s.Kind == "control" || s.Kind == "debuff" {
				s.BaseChance = 80
				switch s.ID {
				case 1169:
					s.BaseChance = 20
				case 1069:
					s.MagicLevel = skillLevel(s.Level, []int{23, 24, 25, 28, 29, 30, 33, 34, 35, 38, 39, 40, 42, 43, 44, 46, 47, 48, 50, 51, 52, 54, 55, 56})
				case 1208:
					s.BaseChance = 40
					s.MagicLevel = skillLevel(s.Level, []int{25, 30, 35, 40, 44, 48, 52, 56, 58, 60, 62, 64, 66, 68, 70, 72, 74})
				}
			}
			s.Family = s.Effect
			if s.ID == 86 || s.ID == 1232 || s.ID == 1238 {
				s.Family = "DmgShield"
			}
			book[[2]int{s.ID, s.Level}] = s
		}
	}
	return book, nil
}

func (b Book) Learned(levels ...[2]int) ([]Skill, error) {
	result := make([]Skill, 0, len(levels))
	seen := map[int]bool{}
	for _, k := range levels {
		s, ok := b[k]
		if !ok || seen[k[0]] {
			return nil, errors.New("unavailable or duplicate siege skill")
		}
		seen[k[0]] = true
		result = append(result, s)
	}
	return result, nil
}

type SpellCast struct {
	CorpseAt              int64
	Charge                Charge
	Skill                 Skill
	Target, Due, Takeover int64
}
type Status struct {
	Source, Tick, Period int64
	Skill                Skill
	Until                int64
}
type Magic struct {
	Loadout
	NPCLevel                              int
	Resist                                map[string]float64
	BaseClass                             int
	Shield, DualSwords                    bool
	MaxMP, RegenPerSecond, RegenRemainder int64
	MAtk, MDef                            float64
	Skills                                []Skill
	Effects                               []Status
	Casting                               *SpellCast
	Reuse                                 map[int]int64
	ControlClaims                         map[string]int64
}

func (c *combatant) role() string {
	if c.member.Healer {
		return "healer"
	}
	if c.member.Tank {
		return "tank"
	}
	return c.member.Role
}
func (c *combatant) caster() bool {
	switch c.role() {
	case "mage", "healer", "buffer":
		return true
	}
	return false
}
func (c *combatant) restsForMP() bool {
	switch c.role() {
	case "mage", "healer", "archer":
		return true
	case "buffer":
		return c.BaseClass == 17 || c.BaseClass >= 49 && c.BaseClass <= 52
	}
	return false
}

func reserve(role string, pvp bool) float64 {
	switch role {
	case "healer", "buffer":
		if pvp {
			return .30
		}
		return .45
	case "mage":
		return 0
	case "tank":
		if !pvp {
			return .2
		}
	}
	if pvp {
		return 0
	}
	return .10
}
func (c *combatant) has(key string) bool {
	for _, a := range c.Effects {
		if a.Skill.Effect == key {
			return true
		}
	}
	return false
}
func (c *combatant) disabled() bool  { return c.has("paralyze") || c.has("stun") || c.protected() }
func (c *combatant) protected() bool { return c.has("sleep") || c.has("fear") }
func (c *combatant) factor(keys ...string) float64 {
	v := 1.
	for _, a := range c.Effects {
		for _, k := range keys {
			if k == a.Skill.Effect && a.Skill.Factor > 0 {
				v *= a.Skill.Factor
			}
		}
	}
	return v
}
func (s Skill) similar(other Skill) bool {
	return s.ID == other.ID || s.Effect != "" && s.Effect == other.Effect || s.Family != "" && s.Family == other.Family
}
func (c *combatant) needs(s Skill, at int64) bool {
	for _, a := range c.Effects {
		if !s.similar(a.Skill) || a.Until <= at {
			continue
		}
		if a.Skill.Level > s.Level || a.Skill.Level == s.Level && (s.Kind != "buff" || a.Until-at > min(120000, s.Duration/4)) {
			return false
		}
	}
	return true
}
func (c *combatant) ready(s Skill, at int64, keep float64) bool {
	if c.Wyvern != nil && s.Physical && s.ID != 325 {
		return false
	}
	s.Cost = c.jewels().cost(s.Cost)
	if s.ID == 1148 && c.CursedBones <= 0 || s.ID <= 0 || c.MaxMP <= 0 || s.Cost < 0 || s.HP < 0 || s.HP >= c.HP || c.MP < s.Cost || float64(c.MP-s.Cost)/float64(c.MaxMP) < keep || c.Reuse[s.ID] > at {
		return false
	}
	if !s.compatible(c.Weapon.Kind) {
		return false
	}
	if s.blow() && c.Weapon.Kind != "Weapon.Knife" || (s.ID == 24 || s.ID == 343) && c.Weapon.Kind != "Weapon.Bow" || s.ID == 347 && c.Weapon.Kind != "Weapon.Pole" || s.ID == 29 && c.Weapon.Kind != "Weapon.DualFist" {
		return false
	}
	if s.ID == 3 && c.Weapon.Kind != "Weapon.GreatSword" && c.Weapon.Kind != "Weapon.Sword" && c.Weapon.Kind != "Weapon.Blunt" || s.ID == 56 && c.Weapon.Kind != "Weapon.Bow" {
		return false
	}
	if !s.Physical && c.has("silence") || s.ID == 92 && !c.Shield || (s.ID == 275 || s.ID == 276 || s.ID == 307 || s.ID == 310) && !c.DualSwords {
		return false
	}
	return s.CastMS >= 0 && s.ReuseMS >= 0 && (s.Effect == "" || s.Kind == "dispel" || s.Duration > 0)
}

func (u *Fighter) rooted() bool {
	for _, a := range u.Effects {
		if a.Skill.Effect == "root" || a.Skill.ID == 110 {
			return true
		}
	}
	return false
}
