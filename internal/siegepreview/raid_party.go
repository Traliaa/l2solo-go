package siegepreview

import (
	"cmp"
	"maps"
	"math"
	"slices"
)

// Raids are opt-in by squad. Boss zero lets the group select a compatible site.
// Members start with a tank, two healers and six damage dealers, then helper parties.
type RaidPlan struct {
	ForgeGate      int   `json:",omitempty"`
	Passage        int   `json:",omitempty"`
	PassageUntil   int64 `json:",omitempty"`
	AccessBoss     int   `json:",omitempty"`
	Admitted, Gift bool
	Finance        RaidFinance
	Calendar       *EpicCalendar `json:",omitempty"`
	Patrol         *RaidPatrol   `json:",omitempty"`
	Channel        RaidChannel
	Review         RaidReview
	PrepareUntil   int64
	Drops          []RaidDrop
	Boss           int
	Members        []int64
	Stage          string
	Next           int64
}

func raidBuffs(c *combatant) int {
	mask := 0
	for _, s := range c.Skills {
		if s.Kind != "buff" {
			continue
		}
		switch s.Effect {
		case "might":
			mask |= 1
		case "shield":
			mask |= 2
		}
	}
	return mask
}

func (e *encounter) roster(clan int64, id int) []int64 {
	return e.selectRoster(clan, id, true)
}
func (e *encounter) rosterFailure(clan int64, id int) string {
	if highEpics[id].pass != 0 && len(e.selectRoster(clan, id, false)) == raidPartySize {
		return "raid_access_item"
	}
	return "raid_composition"
}
func (e *encounter) selectRoster(clan int64, id int, requirePass bool) []int64 {
	level := e.regions.templates[int64(id)].NPCLevel
	top := level + 7
	if _, ok := e.regions.boss.hours[id]; ok {
		top = 78
	}
	var bands [3][]*combatant
	for _, c := range e.all {
		if c.clan != clan || !c.member.Bot || !c.present() || requirePass && !hasPass(c, id) || c.member.Level < min(top, max(20, level-2)) || c.member.Level > top || c.Actor.Busy || c.Wyvern != nil || c.PetPlan != nil && c.PetPlan.Karma > 0 {
			continue
		}
		switch c.role() {
		case "tank":
			if slices.ContainsFunc(c.Skills, func(s Skill) bool { return s.Kind == "taunt" && (s.ID == 18 || s.ID == 28) && s.Cost <= c.MP }) {
				bands[0] = append(bands[0], c)
			}
		case "healer", "buffer":
			if c.Heal > 0 && c.SupportRange > 0 && c.MP >= c.jewels().cost(c.HealCost) {
				bands[1] = append(bands[1], c)
			}
		default:
			if c.Attack > 0 || c.MAtk > 0 {
				bands[2] = append(bands[2], c)
			}
		}
	}
	// Keep a feasible roster for each Might/Shield coverage mask.
	options := map[int][]int64{0: nil}
	for i, n := range []int{1, 2, 6} {
		if len(bands[i]) < n {
			return nil
		}
		choices := make([]map[int][]int64, n+1)
		choices[0] = options
		for k := 1; k <= n; k++ {
			choices[k] = map[int][]int64{}
		}
		for _, c := range bands[i] {
			for k := n; k > 0; k-- {
				for mask := range 4 {
					prior, ok := choices[k-1][mask]
					combined := mask | raidBuffs(c)
					if ok && choices[k][combined] == nil {
						choices[k][combined] = append(slices.Clone(prior), c.id)
					}
				}
			}
		}
		options = choices[n]
	}
	return options[3]
}

func (e *encounter) recruit(clan int64, p *RaidPlan) {
	if p.Stage == "won" || p.Stage == "failed" {
		return
	}
	seen := map[int64]bool{}
	for _, key := range p.Members {
		if key <= 0 || seen[key] || len(p.Members) > raidMaxMembers || e.byID[key] != nil && e.byID[key].clan != clan {
			p.Stage = "failed"
			p.Review.Reason = "raid_composition"
			return
		}
		seen[key] = true
	}
	if len(p.Members) < raidPartySize {
		p.Members = nil
		p.Stage = "recruit"
		p.Review = RaidReview{Reason: "raid_composition"}
		best := math.Inf(1)
		selected := 0
		for _, id := range slices.Sorted(maps.Keys(e.regions.boss.sites)) {
			if p.Boss != 0 && p.Boss != id {
				continue
			}
			if g := e.world.Guards[bossSlot(id)]; p.Calendar == nil && g != nil && !g.Unit.Actor.Alive && g.ReturnAt > e.at {
				continue
			}
			roster := e.roster(clan, id)
			if len(roster) != 9 {
				if p.Boss == id {
					p.Review.Reason = e.rosterFailure(clan, id)
				}
				continue
			}
			roster, review := e.reinforce(clan, id, roster, e.review(roster, id))
			if review.Reason != "" {
				if selected == 0 {
					p.Review = review
				}
				continue
			}
			d := 0.
			for _, member := range roster {
				d += distance(e.byID[member].Actor.Position, e.regions.boss.sites[id][0])
			}
			d /= float64(len(roster))
			if d < best {
				best, p.Members = d, roster
				p.Review = review
				p.Stage = "gather"
				selected = id
			}
		}
		if len(p.Members) < raidPartySize {
			return
		}
		p.Channel = RaidChannel{Leader: p.Members[0], Order: "auto"}
		p.Boss = selected
		if _, epic := e.regions.boss.hours[selected]; epic {
			if w := e.world.Squads[clan].RaidStore; w != nil {
				e.equipStored(p, w)
				p.Review = e.review(p.Members, selected)
			}
		}
		p.Next = 0
		e.events = append(e.events, CombatEvent{"raid_formed", p.Members[0], -bossSlot(p.Boss), int64(len(p.Members))})
	}
	if p.Channel.Leader == 0 {
		p.Channel = RaidChannel{Leader: p.Members[0], Order: "auto"}
	}
	for i, id := range p.Members {
		if c := e.byID[id]; c != nil && c.clan == clan {
			c.raid = p
			c.raidGroup = i / raidPartySize
			if _, ok := e.regions.boss.hours[p.Boss]; ok {
				c.epic = &e.world.Squads[clan].Clan
			}
		}
	}
}

func (e *encounter) raidOrders() {
	e.prepareMarch()
	for _, a := range e.all {
		if a.access != nil && !e.used[a.id] {
			e.accessOrder(a)
		}
		a.patrol = false
		a.intercept = nil
	}
	e.releaseZones()
	clans := slices.Sorted(maps.Keys(e.world.Raids))
	slices.SortStableFunc(clans, func(a, b int64) int { return cmp.Compare(e.raidArrival(a), e.raidArrival(b)) })
	for _, clan := range clans {
		p := e.world.Raids[clan]
		if p == nil || len(p.Members) < raidPartySize || len(p.Members) > raidMaxMembers || p.Stage == "won" || p.Stage == "failed" {
			continue
		}
		boss := e.byID[-bossSlot(p.Boss)]
		if h, ok := highEpics[p.Boss]; ok {
			if e.highEntry(clan, p, boss, h) {
				continue
			}
		} else if p.Calendar != nil && e.survey(p, boss) {
			continue
		}
		if boss == nil || !boss.present() {
			continue
		}
		z := &e.world.Guards[-boss.id].Raid.Zone
		if p.Stage == "fight" && z.Clan == 0 {
			p.Stage = "gather"
		}
		if p.Stage == "waiting" && z.Clan == 0 {
			p.Stage = "gather"
		}
		if z.Clan != 0 && z.Clan != clan && p.Stage != "withdraw" {
			if p.Stage != "waiting" {
				e.events = append(e.events, CombatEvent{"raid_contested", clan, boss.id, z.Clan})
			}
			p.Stage = "waiting"
			p.PrepareUntil = 0
			continue
		}
		if (p.Stage == "supply" || p.Stage == "gather") && !e.supply(p) {
			continue
		}
		before := p.Stage
		if p.Channel.Order == "withdraw" {
			p.Stage = "withdraw"
		}
		dead := 0
		gathered := true
		for i, id := range p.Members {
			c := e.byID[id]
			if c == nil || c.raid != p || !c.present() {
				if i >= raidPartySize {
					continue
				}
				if i < 3 {
					p.Stage = "withdraw"
				} else {
					dead++
				}
				continue
			}
			if distance(c.Actor.Position, boss.Actor.Position) > 900 {
				gathered = false
			}
		}
		if dead > 1 && boss.HP*2 > boss.MaxHP {
			p.Stage = "withdraw"
		}
		if p.Stage == "withdraw" && before != "withdraw" {
			p.Next = e.at + 15000
			if p.Calendar != nil && before == "fight" && p.Channel.Order != "withdraw" {
				f := p.Calendar.defeat(p.Boss, boss, e.at)
				e.events = append(e.events, CombatEvent{f.Reason, clan, boss.id, int64(f.Count)})
			}
		}
		if p.Stage == "gather" && gathered {
			z.Clan = clan
			z.Until = e.at + 15000
			p.Stage = "fight"
			e.events = append(e.events, CombatEvent{"raid_engage", p.Members[0], boss.id, 0})
		}
		for _, id := range p.Members {
			c := e.byID[id]
			if c == nil || c.raid != p || !c.present() || e.used[id] || c.disabled() || c.Actor.Busy {
				continue
			}
			switch p.Stage {
			case "withdraw":
				e.used[id] = true
				e.move(c, e.world.Squads[clan].Camp, "raid_retreat")
			case "gather":
				e.used[id] = true
				pos := boss.Actor.Position
				if distance(c.Actor.Position, pos) > 700 {
					if p.Admitted {
						e.questWalk(c, pos, 480, "raid_march")
					} else if !e.travel(c, pos, 0) {
						e.move(c, pos, "raid_march")
					}
				}
			case "fight":
				if id == p.Members[0] && c.ReadyAt <= e.at && p.Next <= e.at && !boss.recent(e.at, 3000) {
					for _, s := range c.Skills {
						if s.Kind == "taunt" && e.reaches(c, boss, s) && c.ready(s, e.at, .08) && e.begin(c, boss, s) {
							p.Next = e.at + 5000
							break
						}
					}
				}
			}
		}
		if p.Stage == "withdraw" && e.at >= p.Next {
			p.Stage = "failed"
			if s := p.Calendar; s != nil {
				result := "withdraw"
				if f := s.Failures[p.Boss]; f.Count > 0 && f.At == p.Next-15000 {
					result = f.Reason
				}
				p.reschedule(result, p.Next+30*60000)
			}
		}
	}
	e.epicOrders(clans)
	for _, a := range e.all {
		if a.raid != nil && a.raid.Stage == "waiting" && !a.patrol {
			e.used[a.id] = true
		}
	}
}
func (e *encounter) raidTarget(c *combatant) *combatant {
	p := c.raid
	if c.access != nil {
		return c.questTarget
	}
	if c.patrol {
		return c.intercept
	}
	if p.Stage != "fight" {
		return nil
	}
	slot := bossSlot(p.Boss)
	boss := e.byID[-slot]
	if boss == nil || !boss.present() {
		return nil
	}
	if p.Channel.Order == "focus" {
		id := p.Channel.Target
		if t := e.byID[id]; t != nil && t.present() && (t == boss || slices.Contains(e.world.Guards[slot].Roam.Children, -id)) && !t.protected() && !t.has("paralyze") && e.world.Guards[-id].Post.Template != 12002 {
			return t
		}
		p.Channel.Order = "auto"
		p.Channel.Target = 0
		p.Channel.Revision++
	}
	var target *combatant
	heal := false
	best := math.Inf(1)
	for _, id := range e.world.Guards[slot].Roam.Children {
		o := e.byID[-id]
		if o == nil || !o.present() || o.protected() || o.has("paralyze") || o.NPCType == "" {
			continue
		}
		g := e.world.Guards[id]
		if g.Post.Template == 12002 {
			continue
		}
		d := distance(o.Actor.Position, boss.Actor.Position)
		if d > 1200 {
			continue
		}
		h := e.regions.boss.healer(g)
		if target == nil || h && !heal || h == heal && d < best {
			target, heal, best = o, h, d
		}
	}
	if target != nil {
		return target
	}
	return boss
}
