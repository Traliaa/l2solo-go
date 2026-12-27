package siegepreview

import (
	"math"
	"slices"
)

// Durations from ClanWarConfig, in simulation milliseconds.
const (
	epicOperationMS = 15 * 60000
	epicCooldownMS  = 10 * 60000
	epicSight       = 1800
)

type RaidContact struct {
	Scout, Enemy, At int64
	Position         Point
}

type RaidPatrol struct {
	Owner, Until, Retry int64
	Post                Point
	Members             []int64
	Intel               RaidContact
}

func (c *combatant) epicAlly(o *combatant) bool {
	return o != nil && c.epic != nil && o.epic != nil && c.raid.Boss == o.raid.Boss && c.epic.Alliance > 0 && c.epic.Alliance == o.epic.Alliance
}
func (c *combatant) epicEnemy(o *combatant) bool {
	return o != nil && c.epic != nil && o.epic != nil && c.raid.Boss == o.raid.Boss && c.clan != o.clan && !c.epicAlly(o) && c.epic.Enemies[o.clan] && o.epic.Enemies[c.clan]
}

func (e *encounter) patrolLeader(p *RaidPlan) *combatant {
	if p == nil || len(p.Members) < raidPartySize || (p.Stage != "fight" && p.Stage != "waiting") {
		return nil
	}
	c := e.byID[p.Members[0]]
	if c == nil || c.epic == nil || c.raid != p || !c.present() {
		return nil
	}
	return c
}

// Waiting clans can fight for access but never acquire the owner's PvE rights.
func (e *encounter) epicOrders(clans []int64) {
	var active []*combatant
	posts := map[[2]int64]int{}
	for _, id := range clans {
		p := e.world.Raids[id]
		if p == nil {
			continue
		}
		leader := e.patrolLeader(p)
		if leader == nil {
			p.Patrol = nil
			continue
		}
		boss := e.world.Guards[bossSlot(p.Boss)]
		if boss == nil || !boss.Unit.Actor.Alive {
			continue
		}
		owner := e.patrolLeader(e.world.Raids[boss.Raid.Zone.Clan])
		if owner == nil {
			p.Patrol = nil
			continue
		}
		defending := leader == owner || leader.epicAlly(owner)
		war := leader.epicEnemy(owner)
		if defending {
			for _, other := range clans {
				a := e.patrolLeader(e.world.Raids[other])
				if a != nil && owner.epicEnemy(a) && leader.epicEnemy(a) {
					war = true
					break
				}
			}
		}
		if !war {
			p.Patrol = nil
			continue
		}
		side := [2]int64{int64(p.Boss), leader.clan}
		if defending {
			side[1] = owner.clan
		}
		op := p.Patrol
		if op == nil || op.Owner != owner.clan || e.at >= op.Retry {
			// Keep the core tank and both healers on the boss. Prefer helpers.
			members := p.Members
			if leader == owner {
				members = members[3:6]
				if len(p.Members) >= 12 {
					members = p.Members[9:]
				}
			}
			op = &RaidPatrol{Owner: owner.clan, Until: e.at + epicOperationMS, Retry: e.at + epicOperationMS + epicCooldownMS, Members: slices.Clone(members[:min(9, len(members))]), Post: boss.Post.Spawn}
			if entrances := e.world.EpicEntrances[p.Boss]; len(entrances) > 0 {
				point := entrances[posts[side]%len(entrances)]
				if validAir(point) {
					if floor, ok := e.regionalFloor(point); ok {
						op.Post = floor
					}
				}
			}
			p.Patrol = op
			e.events = append(e.events, CombatEvent{"raid_patrol", op.Members[0], owner.clan, int64(len(op.Members))})
		}
		posts[side]++
		if e.at >= op.Until {
			op.Intel = RaidContact{}
			for _, key := range op.Members {
				a := e.byID[key]
				if a == nil || !a.present() || e.used[key] || a.Actor.Busy || a.disabled() {
					continue
				}
				dest := e.world.Squads[id].Camp
				if leader == owner {
					dest = boss.Unit.Actor.Position
				}
				if !atPost(a.Actor.Position, dest) {
					e.move(a, dest, "raid_regroup")
				}
			}
			continue
		}
		active = append(active, leader)
		for _, key := range op.Members {
			if a := e.byID[key]; a != nil && a.raid == p && a.present() {
				a.patrol = true
			}
		}
	}
	// Collect reports before moving any unit, so allies see the same snapshot.
	for _, leader := range active {
		e.scout(leader)
	}
	for _, leader := range active {
		op := leader.raid.Patrol
		report := op.Intel
		for _, ally := range active {
			if !leader.epicAlly(ally) {
				continue
			}
			r := ally.raid.Patrol.Intel
			if r.At > report.At && leader.epicEnemy(e.byID[r.Enemy]) {
				report = r
			}
		}
		if report.At > op.Intel.At {
			e.events = append(e.events, CombatEvent{"raid_intel", report.Scout, leader.id, report.Enemy})
			op.Intel = report
		}
		e.intercept(leader)
	}
}

func atPost(a, b Point) bool { return planar(a, b) <= 600 && math.Abs(a.Z-b.Z) <= 200 }

func (e *encounter) scout(leader *combatant) {
	op := leader.raid.Patrol
	prev := op.Intel
	op.Intel = RaidContact{}
	if old := e.byID[prev.Enemy]; old != nil && old.present() && leader.epicEnemy(old) && prev.At <= e.at && e.at-prev.At < epicOperationMS {
		op.Intel = prev
	}
	var best candidate
	for _, id := range op.Members {
		a := e.byID[id]
		if a == nil || !a.present() || !a.patrol || a.disabled() || a.Actor.Busy {
			continue
		}
		for _, o := range e.all {
			if !a.epicEnemy(o) || !o.present() || o.protected() || o.raid.Stage == "withdraw" {
				continue
			}
			d := distance(a.Actor.Position, o.Actor.Position)
			if d > epicSight || distance(op.Post, o.Actor.Position) > epicSight || !e.visible(a, o) {
				continue
			}
			v := candidate{id: o.id, priority: o.priority(), distance: d, health: o.HP + o.CP, threat: a.recent(e.at, 4000) && a.Aggressor == o.id}
			if best.id == 0 || rankRival(v, best) < 0 {
				best = v
				op.Intel = RaidContact{a.id, o.id, e.at, o.Actor.Position}
			}
		}
	}
	if best.id != 0 && prev.Enemy != best.id {
		e.events = append(e.events, CombatEvent{"raid_scout", op.Intel.Scout, best.id, leader.clan})
	}
}

func (e *encounter) intercept(leader *combatant) {
	op := leader.raid.Patrol
	r := op.Intel
	for i, id := range op.Members {
		a := e.byID[id]
		if a == nil || !a.present() || !a.patrol || e.used[id] || a.disabled() || a.Actor.Busy || a.Casting != nil {
			continue
		}
		goal := op.Post
		action := "raid_guard"
		if i == 0 {
			action = "raid_recon"
		}
		if r.Enemy != 0 && distance(op.Post, r.Position) <= epicSight {
			goal = r.Position
			action = "raid_intercept"
			if o := e.byID[r.Enemy]; o != nil && a.epicEnemy(o) && o.present() && !o.protected() && distance(a.Actor.Position, o.Actor.Position) <= epicSight && distance(op.Post, o.Actor.Position) <= epicSight && e.visible(a, o) {
				a.intercept = o
				if a.Focus != o.id || a.FocusUntil < e.at {
					e.events = append(e.events, CombatEvent{action, id, o.id, op.Owner})
				}
				continue
			}
		}
		if !atPost(a.Actor.Position, goal) || i == 0 && distance(a.Actor.Position, goal) > 120 {
			e.move(a, goal, action)
		}
	}
}
