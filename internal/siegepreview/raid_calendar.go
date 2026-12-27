package siegepreview

import (
	"maps"
	"slices"
)

// EpicCalendar is opt-in. The world owns respawn rolls. Clans only read them.
type EpicCalendar struct {
	Targets                               []int
	LeadMS                                int64
	SpawnAt, MobilizeAt, ResumeAt         int64
	Scout, SeenAt, NextCheck, SearchUntil int64
	Site                                  int
	LastBoss                              int
	Result                                string
	Failures                              map[int]EpicFailure
}

type EpicFailure struct {
	At        int64
	Remaining float64
	Count     int
	Reason    string
}

func (s *EpicCalendar) defeat(id int, b *combatant, at int64) EpicFailure {
	if s.Failures == nil {
		s.Failures = map[int]EpicFailure{}
	}
	f := s.Failures[id]
	if f.Count > 0 && f.At >= at {
		return f
	}
	f.Count++
	f.At = at
	f.Remaining = float64(max(0, b.HP)) / float64(max(1, b.MaxHP))
	switch {
	case f.Remaining > .30:
		f.Reason = "raid_failure_high_hp"
	case f.Count >= 2:
		f.Reason = "raid_failure_limit"
	default:
		f.Reason = "raid_failure_retry"
	}
	s.Failures[id] = f
	return f
}

func (p *RaidPlan) reschedule(result string, resume int64) {
	s := p.Calendar
	s.LastBoss, s.Result, s.ResumeAt = p.Boss, result, resume
	s.Scout, s.SeenAt, s.NextCheck, s.Site = 0, 0, 0, 0
	s.SpawnAt, s.MobilizeAt, s.SearchUntil = 0, 0, 0
	*p = RaidPlan{Calendar: s, Stage: "scheduled", Drops: p.Drops}
}

// Choose a viable epic by its next availability. A successful lookup freezes
// the roster only when the lead window opens, not throughout the respawn.
func (e *encounter) schedule(clan int64, p *RaidPlan, sites map[int]bool) bool {
	s := p.Calendar
	if len(s.Targets) == 0 {
		if p.Boss != 0 {
			s.Targets = []int{p.Boss}
		} else {
			s.Targets = slices.Sorted(maps.Keys(e.regions.boss.hours))
		}
	}
	for _, id := range s.Targets {
		if _, ok := e.regions.boss.hours[id]; ok {
			sites[id] = true
		}
	}
	if p.Stage == "failed" || p.Stage == "won" {
		result := p.Stage
		if p.Stage == "failed" && p.Next > e.at && p.Review.Reason == "" {
			result = "raid_taken"
		}
		resume := e.at
		if p.Stage == "failed" && p.Review.Reason != "" {
			result = p.Review.Reason
			resume += 60000
		}
		p.reschedule(result, resume)
	}
	if len(p.Members) > 0 {
		return true
	}
	p.Stage = "scheduled"
	if e.at < s.ResumeAt {
		return false
	}
	var chosen int
	var earliest int64
	reason := "raid_no_epic"
	for _, id := range s.Targets {
		if _, ok := e.regions.boss.hours[id]; !ok || len(e.regions.boss.sites[id]) == 0 {
			continue
		}
		if f := s.Failures[id]; f.Count > 0 && f.Reason != "raid_failure_retry" {
			reason = f.Reason
			continue
		}
		var due int64
		if g := e.world.Guards[bossSlot(id)]; g != nil && !g.Unit.Actor.Alive {
			due = g.ReturnAt
		}
		if id == 12374 {
			now := max(e.at, due)
			if offset := now % gameDayMS; offset >= 300000 {
				due = now + gameDayMS - offset
			}
		}
		if chosen != 0 && (due > earliest || due == earliest && id >= chosen) {
			continue
		}
		roster := e.roster(clan, id)
		if len(roster) != raidPartySize {
			reason = e.rosterFailure(clan, id)
			continue
		}
		_, review := e.reinforce(clan, id, roster, e.review(roster, id))
		if review.Reason != "" {
			reason = review.Reason
			continue
		}
		chosen, earliest = id, due
	}
	if chosen == 0 {
		p.Boss = 0
		p.Review = RaidReview{Reason: reason}
		s.SpawnAt, s.MobilizeAt = 0, 0
		return false
	}
	lead := s.LeadMS
	if lead <= 0 {
		lead = 15 * 60000
	}
	if p.Boss != chosen || s.SpawnAt != earliest || s.MobilizeAt != max(0, earliest-lead) {
		e.events = append(e.events, CombatEvent{"epic_schedule", clan, -bossSlot(chosen), earliest})
	}
	p.Boss = chosen
	s.SpawnAt, s.MobilizeAt = earliest, max(0, earliest-lead)
	p.Review = RaidReview{}
	if e.at < s.MobilizeAt {
		return false
	}
	e.events = append(e.events, CombatEvent{"epic_mobilize", clan, -bossSlot(chosen), earliest})
	return true
}

// Preparation can precede the spawn. A scout must actually see the live NPC
// before the expedition can leave the rally point and claim the zone.
func (e *encounter) survey(p *RaidPlan, boss *combatant) bool {
	s := p.Calendar
	if s.SeenAt != 0 || p.Stage == "withdraw" || p.Stage == "fight" || p.Stage == "waiting" {
		return false
	}
	if s.SearchUntil == 0 {
		s.SearchUntil = max(s.SpawnAt, e.at) + 15*60000
	}
	if e.at >= s.SearchUntil {
		p.Stage = "failed"
		p.Review.Reason = "epic_search_timeout"
		return true
	}
	if !e.supply(p) {
		return true
	}
	p.Stage = "scout"
	sites := e.regions.boss.sites[p.Boss]
	if len(sites) == 0 {
		return true
	}
	if s.Site < 0 || s.Site >= len(sites) {
		s.Site = 0
	}
	scout := e.byID[s.Scout]
	if scout == nil || !scout.present() || scout.raid != p || scout.disabled() || scout.Actor.Busy {
		scout = nil
		for _, key := range p.Members[3:] {
			if a := e.byID[key]; a != nil && a.present() && !a.disabled() && !a.Actor.Busy && a.raid == p {
				scout = a
				break
			}
		}
		if scout == nil {
			return true
		}
		s.Scout = scout.id
		e.events = append(e.events, CombatEvent{"epic_scout", scout.id, -bossSlot(p.Boss), s.SpawnAt})
	}
	if e.at >= s.SpawnAt && e.at >= s.NextCheck {
		if boss != nil && boss.present() && boss.HP > 0 && distance(scout.Actor.Position, boss.Actor.Position) <= epicSight && e.geo.Visible(scout.Actor.Position, boss.Actor.Position) {
			s.SeenAt = e.at
			p.Stage = "gather"
			e.events = append(e.events, CombatEvent{"epic_sighted", scout.id, boss.id, boss.HP})
			return false
		}
		if distance(scout.Actor.Position, sites[s.Site]) <= 120 || s.NextCheck > 0 && e.at >= s.NextCheck+60000 {
			s.Site = (s.Site + 1) % len(sites)
			s.NextCheck = e.at + 5000
		} else if s.NextCheck == 0 {
			s.NextCheck = e.at
		}
	}
	rally := sites[0]
	if entries := e.world.EpicEntrances[p.Boss]; len(entries) > 0 && validAir(entries[0]) {
		if point, ok := e.regionalFloor(entries[0]); ok {
			rally = point
		}
	}
	for _, id := range p.Members {
		a := e.byID[id]
		if a == nil || !a.present() || a.disabled() || a.Actor.Busy || e.used[id] {
			continue
		}
		dest, action := rally, "epic_rally"
		if a == scout {
			dest, action = sites[s.Site], "epic_search"
		}
		e.used[id] = true
		if distance(a.Actor.Position, dest) > 120 && !e.travel(a, dest, 0) {
			e.move(a, dest, action)
		}
	}
	return true
}
