// Adapted from L2Solo a09aef1 PartyClassTactics, PartyHealPolicy,
// BackgroundResolver.chooseHeal, RaidHealQueue and ColdPartyRevival.
package population

import (
	"math"
	"slices"
)

// The adapter resolves learned skills, class lineage, restrictions and effects.
// Times are Unix milliseconds. A cast is a proposal, never a resource debit.
type PartySkill struct {
	ID, Level, Order, Ticks              int
	Kind, Target, Effect, Stack          string
	MP, HP, Power, CastMS, Range, Radius float64
	ReadyAt, ReuseMS, DurationMS         int64
	Blocked, Passive, Active, ItemCost   bool
}
type PartyEffect struct {
	ID, Level, Order int
	Key, Stack       string
	Until            int64
}
type PartyFighter struct {
	HP, MaxHP, MP, MaxMP, HealMultiplier float64
	X, Y, Z                              float64
	Shield, CombatBlocked, Travel, PVP   bool
	FlagUntil                            int64
	Skills                               []PartySkill
	Effects                              []PartyEffect
}
type FightView map[int64]PartyFighter
type PartyCast struct {
	Caster, Target int64
	Skill          int
	Reason         string
}
type PartyThreat struct {
	ID, Victim int64
	Distance   float64 // horizontal distance from the deciding actor
	Disabled   bool
	Useful     map[int]bool // server's target-specific control checks
}
type PartyPressure struct {
	Threats                            []PartyThreat
	Primary                            int64
	ProtectedRole                      string
	Approaching, SelfDefense, RaidBoss bool
}

func (f PartyFighter) can(s PartySkill, at int64, reserve float64) bool {
	return f.HP > 0 && !f.CombatBlocked && s.ID > 0 && !s.Passive && !s.Blocked && s.ReadyAt <= at && s.HP >= 0 && s.HP < f.HP && s.MP >= 0 && f.MP-s.MP >= reserve*max(1, f.MaxMP)
}
func (f PartyFighter) learned(id int) PartySkill {
	for _, s := range f.Skills {
		if s.ID == id {
			return s
		}
	}
	return PartySkill{}
}

func (b PartyCandidate) Tactic(f PartyFighter, v PartyPressure, at int64) PartyCast {
	n := len(v.Threats)
	hp := f.HP / max(1, f.MaxHP)
	role := b.partyRole()
	self := func(id int, reserve float64) bool {
		s := f.learned(id)
		if s.Stack == "OrcBuff" && slices.ContainsFunc(f.Effects, func(e PartyEffect) bool { return e.Stack == s.Stack && e.Until > at }) {
			return false
		}
		return !s.Active && f.can(s, at, reserve)
	}
	if role == "tank" || v.RaidBoss && f.learned(110).ID != 0 {
		if (n >= 2 || v.RaidBoss) && !v.Approaching && hp < .45 && self(110, .05) {
			return PartyCast{b.ID, b.ID, 110, "multiple_mobs_low_hp"}
		}
		if n > 0 && hp < .85 && self(82, .25) {
			return PartyCast{b.ID, b.ID, 82, "tank_defensive_stance"}
		}
	}
	if role == "dps" && (b.ClassID == 45 || b.ClassID == 46) {
		if hp < .55 && self(121, .05) {
			return PartyCast{b.ID, b.ID, 121, "destroyer_battle_roar"}
		}
		if hp <= .30 {
			if n >= 2 && self(139, .05) {
				return PartyCast{b.ID, b.ID, 139, "destroyer_guts"}
			}
			if n < 2 && self(176, .05) {
				return PartyCast{b.ID, b.ID, 176, "destroyer_frenzy"}
			}
		}
	}
	aura := f.learned(18)
	count := 0
	var nearest PartyThreat
	for _, t := range v.Threats {
		if t.ID <= 0 || t.Distance < 0 {
			continue
		}
		if role == "tank" {
			if t.Victim == b.ID {
				continue
			}
			if t.Distance <= aura.Radius {
				count++
			}
		} else if !v.SelfDefense && t.ID == v.Primary {
			continue
		}
		if !t.Disabled && (nearest.ID == 0 || t.Distance < nearest.Distance) {
			nearest = t
		}
	}
	if role == "tank" {
		if count >= 2 && f.can(aura, at, .08) {
			return PartyCast{b.ID, b.ID, 18, "recover_multiple_targets"}
		}
		protect := v.ProtectedRole == "leader" || v.ProtectedRole == "healer" || v.ProtectedRole == "buffer"
		if nearest.ID > 0 && (n >= 2 || protect) && f.Shield && f.can(f.learned(92), at, .1) {
			return PartyCast{b.ID, nearest.ID, 92, "control_dangerous_add"}
		}
		return PartyCast{}
	}
	if v.RaidBoss || nearest.ID == 0 || !v.SelfDefense && (n < 2 || f.MP/max(1, f.MaxMP) < .45) {
		return PartyCast{}
	}
	var pref []int
	switch role {
	case "mage":
		pref = []int{1069}
	case "healer":
		pref = []int{1201, 1069}
	case "buffer":
		pref = []int{1201, 1069, 1097, 1208}
	}
	reserve, reason := .35, "control_party_add"
	if v.SelfDefense {
		reserve, reason = 0, "control_personal_attacker"
	}
	for _, id := range pref {
		if nearest.Useful[id] && f.can(f.learned(id), at, reserve) {
			return PartyCast{b.ID, nearest.ID, id, reason}
		}
	}
	return PartyCast{}
}

func healPriority(ratio float64, tank bool) int {
	switch {
	case tank && ratio <= .5:
		return 0
	case !tank && 1-ratio >= .65:
		return 1
	case tank && ratio < .85:
		return 2
	case ratio < .7:
		return 3
	}
	return 4
}
func (s PartySkill) healScore(missing, hp, power float64, recipients int) float64 {
	urgent := missing/max(1, hp) >= .65
	periodic := s.Kind == "hot"
	ticks := 1
	if periodic && !urgent {
		ticks = max(1, s.Ticks)
	}
	useful := min(missing, max(0, power)*float64(ticks))
	if urgent {
		score := useful / max(250, s.CastMS)
		if periodic {
			return score * .1
		}
		return score
	}
	return useful * float64(max(1, recipients)) / max(1, s.MP) / (1 + max(0, s.CastMS)/10000)
}
func (s PartySkill) running(f PartyFighter, at int64, urgent bool) bool {
	for _, e := range f.Effects {
		if e.Until <= at {
			continue
		}
		if e.ID == s.ID || s.Effect != "" && e.Key == s.Effect {
			if !urgent || max(1, e.Level) >= max(1, s.Level) {
				return true
			}
		} else if s.Stack != "" && e.Stack == s.Stack && (!urgent || e.Order >= s.Order) {
			return true
		}
	}
	return false
}

// Heal uses the ordinary lowest-HP rule unless a raid tank is specified.
func (p Party) Heal(view FightView, caster, raidTank, at int64) PartyCast {
	best, ratio, wounded := 4, 1., 0
	var target, provider PartyCandidate
	for _, b := range p {
		if b.ID == caster {
			provider = b
		}
		f := view[b.ID]
		if f.HP <= 0 || f.MaxHP <= 0 {
			continue
		}
		r := f.HP / f.MaxHP
		if r < .7 {
			wounded++
		}
		priority := healPriority(r, b.ID == raidTank)
		if priority < 4 && (priority < best || priority == best && r < ratio) {
			best, ratio, target = priority, r, b
		}
	}
	if target.ID == 0 || provider.ID == 0 {
		return PartyCast{}
	}
	f, t := view[caster], view[target.ID]
	missing := t.MaxHP - t.HP
	high := -1.
	var cast PartyCast
	for _, s := range f.Skills {
		if !f.can(s, at, 0) {
			continue
		}
		power := s.Power
		switch s.Kind {
		case "heal":
			if t.HealMultiplier > 0 {
				power *= t.HealMultiplier
			}
		case "heal_percent":
			power = t.MaxHP * s.Power / 100
		case "hot":
			if s.running(t, at, missing/t.MaxHP >= .65) {
				continue
			}
		default:
			continue
		}
		id, recipients := target.ID, 1
		switch s.Target {
		case "self":
			if f.HP >= f.MaxHP*.7 {
				continue
			}
			id = caster
		case "ally", "party":
			if s.Target == "ally" && caster != id && (provider.Clan <= 0 || provider.Clan != target.Clan) {
				continue
			}
			recipients = wounded
		case "friendly":
		default:
			continue
		}
		if score := s.healScore(missing, t.MaxHP, power, recipients); score > high {
			high = score
			cast = PartyCast{caster, id, s.ID, "heal"}
		}
	}
	return cast
}

type RevivalPlan struct {
	PartyCast
	Episode                             string
	RestUntil, ReadyAt                  int64
	Cost, RestoredHP, RestoreExpPercent float64
	Resting                             []int64
}

// Revival requires a complete cold roster. The server commits the episode
// once, including the resource debit, corpse reset, rest and gratitude.
func (p Party) Revival(view FightView, episode string, at int64) (RevivalPlan, bool) {
	var dead int64
	if episode == "" || at < 0 {
		return RevivalPlan{}, false
	}
	for _, b := range p {
		f, ok := view[b.ID]
		if !ok || f.MaxHP <= 0 || f.Travel || f.PVP || f.FlagUntil > at {
			return RevivalPlan{}, false
		}
		if dead == 0 && f.HP <= 0 {
			dead = b.ID
		}
	}
	if dead == 0 {
		return RevivalPlan{}, false
	}
	corpse := view[dead]
	for _, b := range p {
		f := view[b.ID]
		for _, s := range f.Skills {
			if s.Kind != "resurrect" || s.Target != "corpse_player" || s.ItemCost || s.HP != 0 || !f.can(s, at, 0) {
				continue
			}
			reach := s.Range
			if reach == 0 {
				reach = 400
			}
			if !(math.Hypot(math.Hypot(f.X-corpse.X, f.Y-corpse.Y), f.Z-corpse.Z) <= reach) {
				continue
			}
			plan := RevivalPlan{PartyCast: PartyCast{b.ID, dead, s.ID, "party_resurrected"}, Episode: episode, RestUntil: at + 15000, ReadyAt: at + s.ReuseMS, Cost: s.MP, RestoredHP: max(1, math.Round(corpse.MaxHP*.7)), RestoreExpPercent: s.Power}
			for _, peer := range p {
				if peer.ID == dead || view[peer.ID].HP > 0 {
					plan.Resting = append(plan.Resting, peer.ID)
				}
			}
			return plan, true
		}
	}
	return RevivalPlan{}, false
}

// Readiness applies the party lines from RestPolicy and BotRoles. Check
// after Continuation, before committing to another pull.
func (p Party) Readiness(vitals map[int64]Recovery) string {
	if len(p) < 2 {
		return "recruit"
	}
	rest := false
	for _, b := range p {
		v, ok := vitals[b.ID]
		if !ok || v.MaxHP <= 0 {
			return "unloaded"
		}
		if v.HP <= 0 {
			return "rescue"
		}
		hp, mp := .30, .18
		mana := b.manaRole() || b.Role == "tank" || b.ClassID == 21 || b.ClassID == 34
		if v.Locked || v.Resting {
			hp, mp = .95, .95
		}
		if v.Resting {
			mana = b.manaRole()
			if v.Whole {
				hp, mp, mana = 1, 1, true
			}
		}
		if v.HP/v.MaxHP < hp || v.petLow(min(hp, .95)) || mana && v.MP/max(1, v.MaxMP) < mp {
			rest = true
		}
	}
	if rest {
		return "rest"
	}
	return "hunt"
}

// CombatAction considers the cold party heal before class tactics. The
// adapter keeps ownership of executing casts and normal attacks.
func (p Party) CombatAction(view FightView, id, raidTank, at int64, pressure PartyPressure) PartyCast {
	if cast := p.Heal(view, id, raidTank, at); cast.Skill != 0 {
		return cast
	}
	for _, b := range p {
		if b.ID == id {
			return b.Tactic(view[id], pressure, at)
		}
	}
	return PartyCast{}
}
