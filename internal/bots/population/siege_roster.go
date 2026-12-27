// L2Solo a09aef1 BotSiegeReadiness and BotAttackPlan. See docs/BOT_SIEGE.md.
package population

import (
	"cmp"
	"math"
	"slices"
)

// SiegeMember contains resolved equipment ranks, learned abilities and combat roles.
// Armor contains one rank per occupied armor slot, with duplicates resolved by max.
type SiegeMember struct {
	ID                                                                 int64
	Bot, BotAccount                                                    bool
	Level, Weapon, Highest, Expertise                                  int
	Armor                                                              []int
	Tank, Taunt, Healer, Heal, Buff, CanBuff, Recharge, Ranged, Caster bool
	Role                                                               string
	EngineSkill                                                        int
	Stock                                                              SiegeStock
}

func (m SiegeMember) Strength(bRank int) float64 {
	if len(m.Armor) == 0 {
		return 0
	}
	sum, highest := 0, max(m.Weapon, m.Highest)
	for _, r := range m.Armor {
		sum += r
		highest = max(highest, r)
	}
	grade := min(float64(m.Weapon), float64(sum)/float64(len(m.Armor)))
	gear := max(0., 1+(grade-float64(bRank))*(1-.55)) * min(1., float64(len(m.Armor))/4)
	if highest > m.Expertise {
		gear *= .22
	}
	return max(0., float64(m.Level-50)/15) * gear
}

type SiegeRoster struct {
	Parties                            [][]int64
	Engineers, Reserve, Reinforcements []int64
	Strength                           float64
}

func (r SiegeRoster) supported(members []SiegeMember, leader int64) [][]int64 {
	groups := make([][]SiegeMember, (len(members)+8)/9)
	remaining := slices.Clone(members)
	slices.SortFunc(remaining, func(a, b SiegeMember) int { return cmp.Compare(a.ID, b.ID) })
	for _, match := range []func(SiegeMember) bool{
		func(m SiegeMember) bool { return m.ID == leader },
		func(m SiegeMember) bool { return slices.Contains(r.Engineers, m.ID) },
	} {
		remaining = slices.DeleteFunc(remaining, func(m SiegeMember) bool {
			if !match(m) {
				return false
			}
			groups[0] = append(groups[0], m)
			return true
		})
		if len(groups[0]) == 0 {
			return nil
		}
	}
	mana := func(m SiegeMember) bool { return m.Recharge }
	buff := func(m SiegeMember) bool { return m.Buff }
	for _, match := range []func(SiegeMember) bool{
		mana, func(m SiegeMember) bool { return m.Healer }, buff, func(m SiegeMember) bool { return m.Tank },
		func(m SiegeMember) bool { return m.Role == "mage" }, func(m SiegeMember) bool { return m.Role == "archer" }, func(SiegeMember) bool { return true },
	} {
		remaining = slices.DeleteFunc(remaining, func(m SiegeMember) bool {
			if !match(m) {
				return false
			}
			best := -1
			var score [5]int
			for i, g := range groups {
				if len(g) >= 9 {
					continue
				}
				var s [5]int
				if m.Ranged && !slices.ContainsFunc(g, mana) {
					s[0] = 1
				}
				if m.Buff && slices.ContainsFunc(g, buff) {
					s[1] = 1
				}
				if m.Ranged && i != 1 {
					s[2] = 1
				}
				for _, x := range g {
					if match(x) {
						s[3]++
					}
				}
				s[4] = len(g)
				if best < 0 || slices.Compare(s[:], score[:]) < 0 {
					score = s
					best = i
				}
			}
			groups[best] = append(groups[best], m)
			return true
		})
	}
	out := make([][]int64, len(groups))
	for i, g := range groups {
		if !slices.ContainsFunc(g, buff) || slices.ContainsFunc(g, func(m SiegeMember) bool { return m.Ranged }) && !slices.ContainsFunc(g, mana) {
			return nil
		}
		for _, m := range g {
			out[i] = append(out[i], m.ID)
		}
	}
	return out
}

func (r *SiegeRoster) form(members []SiegeMember, leader int64, extra map[int64]bool) []int64 {
	r.Parties = r.supported(members, leader)
	if len(r.Parties) > 0 {
		return nil
	}
	var core, others []SiegeMember
	for _, m := range members {
		if m.ID == leader || slices.Contains(r.Engineers, m.ID) || m.Buff || m.Recharge || m.Tank || m.Healer {
			core = append(core, m)
		} else {
			others = append(others, m)
		}
	}
	slices.SortFunc(others, func(a, b SiegeMember) int {
		if extra[a.ID] != extra[b.ID] {
			if extra[a.ID] {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(b.Level, a.Level), cmp.Compare(a.ID, b.ID))
	})
	for n := (len(members) - 1) / 9 * 9; n > 0 && n >= len(core); n -= 9 {
		r.Parties = r.supported(append(core, others[:n-len(core)]...), leader)
		if len(r.Parties) > 0 {
			break
		}
	}
	if len(r.Parties) == 0 {
		return nil
	}
	// Fallback sizes are multiples of nine, so all supported groups are full.
	assigned := slices.Concat(r.Parties...)
	var overflow []int64
	for _, m := range members {
		if !slices.Contains(assigned, m.ID) {
			overflow = append(overflow, m.ID)
		}
	}
	for g := range slices.Chunk(overflow, 9) {
		r.Parties = append(r.Parties, g)
	}
	return overflow
}

type SiegeRoute struct {
	RequiresEngine                bool
	OuterHP, InnerHP, SealSeconds float64 // total inner HP and casting time for this route
}
type SiegePressure struct{ Total, Peak float64 }
type SiegeGuard struct {
	Level     int
	InPost    bool
	Distances []float64
}

func RoutePressure(guards []SiegeGuard) SiegePressure {
	var p SiegePressure
	loads := map[int]float64{}
	for _, g := range guards {
		level := g.Level
		if level == 0 {
			level = 56
		}
		weight := max(.5, 1+float64(level-56)/14)
		near := g.InPost
		for i, d := range g.Distances {
			if d <= 950 {
				near = true
				loads[i] += weight
				p.Peak = max(p.Peak, loads[i])
			}
		}
		if near {
			p.Total += weight
		}
	}
	return p
}

func (c SiegeCastle) required() float64 {
	switch c.ID {
	case 1:
		return 20.25
	case 2:
		return 27
	}
	if c.Dion.Total <= 0 || c.Dion.Peak <= 0 || c.Pressure.Total <= 0 {
		return math.Inf(1)
	}
	return 27 * max(c.Pressure.Total/c.Dion.Total, c.Pressure.Peak/c.Dion.Peak)
}
func (c SiegeCastle) breach(melee, outside int) bool {
	if outside <= 0 {
		return false
	}
	for _, route := range c.Routes {
		if route.RequiresEngine || route.OuterHP <= 0 {
			continue
		}
		seconds := route.OuterHP/(65*float64(outside)) + route.InnerHP/(65*float64(melee)) + route.SealSeconds
		if seconds*1000 < float64(c.End-c.Start) {
			return true
		}
	}
	return false
}

func (c SiegeCastle) roster(clan SiegeClan) (SiegeRoster, bool) {
	var r SiegeRoster
	fighters := slices.Clone(clan.Members)
	power := map[int64]float64{}
	for _, m := range fighters {
		power[m.ID] = m.Strength(clan.BRank)
	}
	slices.SortFunc(fighters, func(a, b SiegeMember) int {
		return cmp.Or(cmp.Compare(power[b.ID], power[a.ID]), cmp.Compare(a.ID, b.ID))
	})
	tank, heal := false, false
	for _, m := range fighters {
		s := power[m.ID]
		r.Strength += s
		if s >= .55 {
			tank = tank || m.Tank && m.Taunt
			heal = heal || m.Heal
		}
		if len(r.Engineers) < 2 && (m.EngineSkill == 13 || m.EngineSkill == 299) {
			r.Engineers = append(r.Engineers, m.ID)
		}
	}
	const eps = 1e-9
	needed := c.required()
	if !tank || !heal || r.Strength+eps < needed*.9 || len(r.Engineers) < c.MinEngineers {
		return SiegeRoster{}, false
	}
	extra := map[int64]bool{}
	var guards []SiegeMember
	for _, m := range clan.Members {
		if m.ID == clan.Leader || slices.Contains(r.Engineers, m.ID) {
			continue
		}
		extra[m.ID] = power[m.ID] < .55
		if !m.Tank && !m.Healer && !m.CanBuff {
			guards = append(guards, m)
		}
	}
	rank := func(m SiegeMember) int {
		n := 0
		if !extra[m.ID] {
			n = 2
		}
		if m.Ranged {
			n++
		}
		return n
	}
	slices.SortStableFunc(guards, func(a, b SiegeMember) int { return cmp.Compare(rank(a), rank(b)) })
	for _, m := range guards[:min(2, len(guards))] {
		r.Reserve = append(r.Reserve, m.ID)
	}
	overflow := r.form(clan.Members, clan.Leader, extra)
	if len(r.Parties) == 0 {
		return SiegeRoster{}, false
	}
	hand := func(m SiegeMember) bool { return !m.Ranged && !m.Caster && power[m.ID] >= .55 }
	melee, outside := 0, 0
	for _, m := range fighters {
		if hand(m) {
			melee++
			if !slices.Contains(r.Reserve, m.ID) {
				outside++
			}
		}
	}
	if len(r.Engineers) == 0 && !c.breach(melee, outside) {
		return SiegeRoster{}, false
	}
	surplus := max(0., r.Strength-needed) + eps
	for _, m := range slices.Backward(fighters) {
		if !extra[m.ID] && !slices.Contains(overflow, m.ID) {
			continue
		}
		if power[m.ID] > surplus {
			break
		}
		if len(r.Engineers) == 0 && hand(m) {
			next := outside
			if !slices.Contains(r.Reserve, m.ID) {
				next--
			}
			if !c.breach(melee-1, next) {
				continue
			}
			melee--
			outside = next
		}
		r.Reinforcements = append(r.Reinforcements, m.ID)
		surplus -= power[m.ID]
	}
	slices.Reverse(r.Reinforcements)
	return r, true
}
