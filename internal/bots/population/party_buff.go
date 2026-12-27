// L2Solo a09aef1 PartyBuffLoadout and BotClassPolicy.buffUseful.
package population

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

var buffCase = regexp.MustCompile("([a-z0-9])([A-Z])")

func buffFamily(effect, stack string) string {
	if stack != "" {
		return cmp.Or(buff_stackFamilies[stack], "stack:"+stack)
	}
	key := strings.ToLower(strings.Join(strings.Fields(buffCase.ReplaceAllString(effect, "${1}_${2}")), "_"))
	return cmp.Or(buff_aliases[key], key)
}

// Protected holds effects counted against the limit that cannot be replaced.
// External recipients of an aura reserve slots even if they gain no benefit.
type BuffActor struct {
	Role                      string
	BaseClass, Debuffs        int
	Caster, Bow, Shield, Dead bool
	Protected                 []PartyEffect
}

func (a BuffActor) useful(key string, context map[string]bool) bool {
	if need := buff_situational[key]; need != "" && !context[need] {
		return false
	}
	support := a.Role == "healer" || a.Role == "buffer"
	mage := a.Role == "mage"
	melee := a.BaseClass == 21 || a.BaseClass == 34
	physical := !mage && !support || melee || a.BaseClass >= 49 && a.BaseClass <= 52
	switch key {
	case "advanced_block", "bless_shield":
		return a.Shield
	case "decrease_weight", "kiss_of_eva":
		return false
	case "might", "haste", "focus", "death_whisper", "guidance", "vampiric_rage":
		return physical && (!support || !a.Caster) && (key != "vampiric_rage" || a.Role != "archer" && !a.Bow)
	case "holy_weapon":
		return physical
	case "dance_of_warrior", "dance_of_fire", "dance_of_fury", "dance_of_inspiration", "song_of_hunter", "dance_of_light":
		return physical && !a.Caster
	case "wild_magic", "dance_of_mystic":
		return mage
	case "dance_of_concentration":
		return a.Caster
	case "empower", "acumen", "concentration", "blessed_soul":
		return (support || mage) && !melee
	}
	return true
}

type BuffOption struct {
	Provider   int64
	Skill      PartySkill
	Aura       bool
	Recipients []int64 // exact aura footprint, including non-beneficiaries
}
type buffChoice struct {
	BuffOption
	family             string
	priority, benefits int
}

// Buffs plans a desired loadout independently of temporary mana and cooldowns.
func (p Party) Buffs(actors map[int64]BuffActor, options []BuffOption, context map[string]bool, preferGroup bool) []BuffOption {
	slots := map[int64]int{}
	used := map[int64]map[string]bool{}
	for id, a := range actors {
		if a.Dead {
			continue
		}
		slots[id] = 20 - max(0, a.Debuffs-10) - len(a.Protected)
		used[id] = map[string]bool{}
		for _, e := range a.Protected {
			used[id][buffFamily(e.Key, e.Stack)] = true
		}
	}
	var choices []buffChoice
	for _, o := range options {
		if used[o.Provider] == nil || o.Skill.ID <= 0 || o.Skill.Passive {
			continue
		}
		key := buffFamily(o.Skill.Effect, "")
		family := buffFamily(o.Skill.Effect, o.Skill.Stack)
		priority := cmp.Or(buff_priorities[family], 50)
		if buff_situational[family] != "" {
			priority = 92
		}
		add := func(ids []int64) {
			count := 0
			for i, id := range ids {
				if used[id] == nil || slices.Contains(ids[:i], id) {
					return
				}
				if actors[id].useful(key, context) {
					count++
				}
			}
			if count > 0 {
				c := buffChoice{o, family, priority, count}
				c.Recipients = slices.Clone(ids)
				choices = append(choices, c)
			}
		}
		if o.Aura {
			add(o.Recipients)
		} else {
			for _, b := range p {
				add([]int64{b.ID})
			}
		}
	}
	slices.SortStableFunc(choices, func(a, b buffChoice) int {
		x, y := a.Skill, b.Skill
		group := 0
		if preferGroup {
			group = cmp.Compare(b.benefits, a.benefits)
		}
		return cmp.Or(cmp.Compare(b.priority, a.priority), cmp.Compare(a.family, b.family),
			cmp.Compare(y.Order, x.Order), cmp.Compare(max(1, y.Level), max(1, x.Level)), group,
			cmp.Compare(b.benefits*len(a.Recipients), a.benefits*len(b.Recipients)),
			cmp.Compare(b.benefits, a.benefits), cmp.Compare(x.MP, y.MP), cmp.Compare(a.Provider, b.Provider), cmp.Compare(x.ID, y.ID))
	})
	var out []BuffOption
	for _, c := range choices {
		if slices.ContainsFunc(c.Recipients, func(id int64) bool { return slots[id] <= 0 || used[id][c.family] }) {
			continue
		}
		out = append(out, c.BuffOption)
		for _, id := range c.Recipients {
			slots[id]--
			used[id][c.family] = true
		}
	}
	return out
}

type BuffCast struct {
	BuffOption
	At, ReuseAt int64
}

func (s PartySkill) held(effects []PartyEffect, at int64) bool {
	duration := cmp.Or(s.DurationMS, int64(1200000))
	threshold := min(120000, max(60000, duration)/4)
	family := buffFamily(s.Effect, s.Stack)
	for _, e := range effects {
		if e.Until > 0 && e.Until <= at {
			continue
		}
		long := e.Until == 0 || e.Until-at > threshold
		if s.Stack != "" && e.Stack == s.Stack {
			existing, order := cmp.Or(e.Order, e.Level), cmp.Or(s.Order, max(1, s.Level))
			if existing > order || existing == order && long {
				return true
			}
		} else if (s.ID == e.ID || family == buffFamily(e.Key, e.Stack)) && e.Level >= max(1, s.Level) && long {
			return true
		}
	}
	return false
}

// PrepareBuffs forecasts a between-fight pass. The original party pass
// allows the same skill on several targets. Live casts still need validation.
func (p Party) PrepareBuffs(actors map[int64]BuffActor, view FightView, at int64) []BuffCast {
	var offers []BuffOption
	mana := map[int64]float64{}
	for _, b := range p {
		f := view[b.ID]
		if f.HP <= 0 || f.CombatBlocked {
			continue
		}
		mana[b.ID] = f.MP
		for _, s := range f.Skills {
			if s.Kind != "buff" || s.Blocked || s.MP < 0 {
				continue
			}
			o := BuffOption{Provider: b.ID, Skill: s}
			switch s.Target {
			case "party", "self", "ally":
				o.Aura = true
				for _, peer := range p {
					if b.ID == peer.ID || s.Target == "party" || s.Target == "ally" && b.Clan > 0 && peer.Clan == b.Clan {
						o.Recipients = append(o.Recipients, peer.ID)
					}
				}
			case "friendly":
			default:
				continue
			}
			offers = append(offers, o)
		}
	}
	var casts []BuffCast
	now := at
	for _, o := range p.Buffs(actors, offers, nil, false) {
		s := o.Skill
		if mana[o.Provider] < s.MP || !slices.ContainsFunc(o.Recipients, func(id int64) bool {
			return actors[id].useful(buffFamily(s.Effect, ""), nil) && !s.held(view[id].Effects, at)
		}) {
			continue
		}
		casts = append(casts, BuffCast{o, now, now + max(0, s.ReuseMS)})
		mana[o.Provider] -= s.MP
		now += int64(max(0, s.CastMS))
	}
	return casts
}
