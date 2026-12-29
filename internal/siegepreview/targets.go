// Target priorities from L2Solo a09aef1 BotSiegeTargets and BotAssault.
package siegepreview

import (
	"cmp"
	p "l2solo/internal/bots/population"
	"math"
)

type combatant struct {
	ordinal     int
	access      *AccessQuest
	epic        *p.SiegeClan
	patrol      bool
	intercept   *combatant
	raid        *RaidPlan
	raidGroup   int
	landed      bool
	questTarget *combatant
	dangers     map[string]bool
	*Fighter
	id, clan      int64
	group, groups int
	side          string
	member        p.SiegeMember
}
type encounter struct {
	// Reused by sequential target scans. Never store e.all in the scratch slice.
	targetScratch    []*combatant
	recentAttackers  map[int64]bool
	elementalSources []elementalSource
	foes             []*combatant // scratch for one sequential skill decision
	grid             *combatGrid
	ai               AIStats
	march            marchPlanner
	regions          *RegionIndex
	academy          *Academy
	world            *World
	at, elapsed      int64
	geo              Surface
	all              []*combatant
	byID             map[int64]*combatant
	used             map[int64]bool
	events           []CombatEvent
}

func (c *combatant) present() bool { return c.Actor.Alive && c.Actor.OnField }
func (c *combatant) party(o *combatant) bool {
	if c.raid != nil || o.raid != nil {
		return c.raid != nil && c.raid == o.raid && c.raidGroup == o.raidGroup
	}
	return c.clan != 0 && c.clan == o.clan && c.group == o.group
}
func (c *combatant) enemy(o *combatant) bool {
	if c.side == "wild" || o.side == "wild" {
		return c.id > 0 || o.id > 0
	}
	if c.epic != nil || o.epic != nil {
		return c.epicEnemy(o)
	}
	return c.clan != o.clan && (c.side == "attacker" || o.side == "attacker")
}
func (c *combatant) priority() int {
	switch {
	case c.member.Healer || c.member.Role == "healer":
		return 3
	case c.member.Role == "buffer":
		return 2
	case c.member.Role == "mage":
		return 1
	}
	return 0
}
func (c *combatant) recent(at, window int64) bool { return c.Aggressor != 0 && at-c.HitAt <= window }

type candidate struct {
	id, health                                    int64
	distance                                      float64
	count, priority                               int
	sealing, summoning, threat, attacked, focused bool
}

func prefer(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return -1
	}
	return 1
}
func rankGuard(a, b candidate) int {
	busy := a.count >= 2 && b.count >= 2
	n := 0
	if busy {
		n = cmp.Compare(a.count, b.count)
	}
	return cmp.Or(prefer(a.count < 2, b.count < 2), prefer(a.threat, b.threat), n, prefer(a.focused, b.focused), cmp.Compare(a.distance, b.distance), cmp.Compare(-a.id, -b.id))
}
func rivalPriority(a, b candidate) int {
	if a.sealing != b.sealing {
		return prefer(a.sealing, b.sealing)
	}
	if a.summoning != b.summoning {
		return prefer(a.summoning, b.summoning)
	}
	if a.threat != b.threat {
		return prefer(a.threat, b.threat)
	}
	if a.priority != b.priority {
		return cmp.Compare(b.priority, a.priority)
	}
	if (a.count < 4) != (b.count < 4) {
		return prefer(a.count < 4, b.count < 4)
	}
	if a.attacked != b.attacked {
		return prefer(a.attacked, b.attacked)
	}
	if a.focused != b.focused {
		return prefer(a.focused, b.focused)
	}
	return cmp.Compare(a.health, b.health)
}
func rankRival(a, b candidate) int {
	return cmp.Or(rivalPriority(a, b), cmp.Compare(a.distance, b.distance), cmp.Compare(a.id, b.id))
}

func (e *encounter) target(c *combatant) *combatant {
	if c.raid != nil {
		return e.raidTarget(c)
	}
	if c.questTarget != nil && c.questTarget.present() {
		return c.questTarget
	}
	if e.deferScan(c) {
		return nil
	}
	e.ai.Scans++
	return e.pickTarget(c, false)
}

// Test the best rival first. If geometry rejects it, use the full visible
// ranking once, bounding the cost even behind a wall.
func (e *encounter) pickTarget(c *combatant, checkAll bool) *combatant {
	counts := map[int64]int{}
	if e.recentAttackers == nil {
		e.recentAttackers = make(map[int64]bool)
	}
	recent := e.recentAttackers
	clear(recent)
	for _, a := range e.clanRoster(c) {
		if a.clan != c.clan || !a.present() {
			continue
		}
		nearby := distance(c.Actor.Position, a.Actor.Position) <= 950
		if a != c && a.FocusUntil >= e.at && (a.Focus < 0 || nearby) {
			counts[a.Focus]++
		}
		if a.recent(e.at, 15000) && nearby {
			recent[a.Aggressor] = true
		}
	}
	var guard, rival candidate
	var leader *combatant
	if s := e.world.Squads[c.clan]; s != nil {
		leader = e.byID[s.Clan.Leader]
	}
	near := e.nearbyInto(e.targetScratch, c.Actor.Position, 950)
	if len(near) < len(e.all) {
		e.targetScratch = near
	}
	for _, o := range near {
		if o.id < 0 && e.world.Guards[-o.id] != nil && e.world.Guards[-o.id].Raid != nil && c.Aggressor != o.id {
			continue
		}
		if !o.present() || !c.enemy(o) || o.protected() {
			continue
		}
		v := candidate{id: o.id, health: o.HP + o.CP, count: counts[o.id], priority: o.priority(), focused: c.Focus == o.id, attacked: recent[o.id],
			sealing: o.Actor.CastingSeal != 0 && c.side == "defender", summoning: o.Actor.Summoning == 13 || o.Actor.Summoning == 299}
		if o.id < 0 {
			if victim := e.byID[o.Focus]; victim != nil && victim.clan == c.clan && o.FocusUntil >= e.at {
				v.threat = true
			}
			if hit := e.byID[o.LastVictim]; hit != nil && hit.clan == c.clan && e.at-o.LastStrike <= 10000 {
				v.threat = true
			}
			v.distance = distance(c.Actor.Position, o.Actor.Position)
			if v.distance <= 950 && (guard.id == 0 || rankGuard(v, guard) < 0) && e.visible(c, o) {
				guard = v
			}
		} else {
			if leader != nil {
				v.threat = o.Focus == leader.id && o.FocusUntil >= e.at || leader.Aggressor == o.id && leader.recent(e.at, 4000)
			}
			rank := -1
			if rival.id != 0 {
				rank = rivalPriority(v, rival)
			}
			if rank > 0 {
				continue
			}
			v.distance = distance(c.Actor.Position, o.Actor.Position)
			if rank == 0 && (v.distance > rival.distance || v.distance == rival.distance && v.id >= rival.id) {
				continue
			}
			if v.distance <= 950 && (!checkAll || e.visible(c, o)) {
				rival = v
			}
		}
	}
	c.NextScan = 0
	if rival.id != 0 {
		best := e.byID[rival.id]
		if !checkAll && !e.visible(c, best) {
			return e.pickTarget(c, true)
		}
		return best
	}
	if guard.id != 0 {
		return e.byID[guard.id]
	}
	e.emptyScan(c)
	return nil
}

func (e *encounter) guardTarget(c *combatant) *combatant {
	if c.side == "wild" && e.regions != nil {
		return e.wildTarget(c)
	}
	var best *combatant
	nearest := math.Inf(1)
	for _, o := range e.nearby(c.Actor.Position, max(950, c.Reach)) {
		if !o.present() || !c.enemy(o) {
			continue
		}
		d := distance(c.Actor.Position, o.Actor.Position)
		if d > max(950, c.Reach) || !e.visible(c, o) {
			continue
		}
		if c.Aggressor == o.id && c.recent(e.at, 10000) {
			return o
		}
		if d < nearest {
			nearest = d
			best = o
		}
	}
	return best
}
