package population

import (
	"math"
	"slices"
)

// AssaultActor contains live observations, not inferred inventory or cooldowns.
// ReadySummon is skill 13 or 299 after costs, pet and cooldown checks.
type AssaultActor struct {
	Position                                                   SiegePoint
	Alive, OnField, Inside, Moving, Pending, BeingRaised, Busy bool
	DeadAt, RetryAt                                            int64
	Last                                                       *SiegePoint
	ReadySummon, Summoning, GolemSkill                         int
	Golem                                                      SiegePoint
	GolemBusy                                                  bool
	CastingSeal                                                int64
	RangedReach                                                float64
	StructureSkill                                             int
	HealTarget, Threat                                         int64
}

type AssaultCommand struct {
	RetryAt       int64
	Actor, Target int64
	Action        string
	Skill         int
	To            SiegePoint
	Radius        float64
}

type AssaultFrame struct {
	At       int64
	Camp     SiegePoint
	CanPlace bool
	Actors   map[int64]AssaultActor
	Guards   []SiegePoint
	Terrain  SiegeTerrain
}

// AssaultProgress belongs to one clan and one takeover. Keep across ticks.
type AssaultProgress struct {
	SealWaitSince                   int64
	WaitingHealer                   bool
	Castle, Start, Clan, Takeover   int64
	Door, HP, Since, LostAt         int64
	Golem, StartedCast, Overwhelmed bool
}
type AssaultPlan struct {
	Phase    string
	Dismiss  bool
	Commands []AssaultCommand
}

func (a AssaultActor) move(to SiegePoint, radius float64, at int64) AssaultCommand {
	if a.Position.distance(to) <= radius {
		return AssaultCommand{}
	}
	same := a.Last != nil && a.Last.distance(to) <= 12
	if a.Pending || same && (a.Moving || at < a.RetryAt) {
		return AssaultCommand{Action: "wait"}
	}
	return AssaultCommand{Action: "move", To: to, Radius: min(radius, 72), RetryAt: at + 1200}
}
func engineSkill(id int) bool { return id == 13 || id == 299 }
func (f AssaultFrame) controller(o SiegeOrder) int64 {
	for _, test := range []func(AssaultActor) bool{
		func(a AssaultActor) bool { return engineSkill(a.GolemSkill) },
		func(a AssaultActor) bool { return engineSkill(a.Summoning) },
		func(a AssaultActor) bool { return engineSkill(a.ReadySummon) },
	} {
		for _, id := range o.Engineers {
			if a := f.Actors[id]; a.Alive && test(a) {
				return id
			}
		}
	}
	return 0
}

func (f AssaultFrame) engine(a AssaultActor, r AssaultRoute, op AssaultStep) AssaultCommand {
	outer := op.Phase == "outer"
	anchor, radius := op.Anchor, 110.
	if outer && r.Deploy != nil {
		anchor = *r.Deploy
		radius = 24
	}
	if cmd := a.move(anchor, radius, f.At); cmd.Action != "" {
		return cmd
	}
	hold := AssaultCommand{Action: "wait"}
	if !engineSkill(a.GolemSkill) {
		if engineSkill(a.Summoning) || !engineSkill(a.ReadySummon) {
			return hold
		}
		return AssaultCommand{Action: "summon", Skill: a.ReadySummon}
	}
	if a.GolemBusy {
		return hold
	}
	dist := a.Golem.distance(op.Anchor)
	if outer && r.Deploy != nil && dist > 60 {
		to := op.Anchor
		if r.Bridge != nil {
			entry := *r.Bridge
			forward := (a.Golem.X-entry.X)*math.Cos(r.Heading) + (a.Golem.Y-entry.Y)*math.Sin(r.Heading)
			if forward < -1 || !f.Terrain.Straight(a.Golem, to) {
				to = entry
			}
		}
		if !f.Terrain.Straight(a.Golem, to) {
			next, ok := f.Terrain.Next(a.Golem, to, 18000)
			if !ok || !f.Terrain.Straight(a.Golem, next) {
				return hold
			}
			to = next
		}
		return AssaultCommand{Action: "march_golem", To: to}
	}
	if dist > 160 {
		return hold
	}
	action := 0x29
	if a.GolemSkill == 13 {
		action = 1000
	}
	return AssaultCommand{Action: "golem_hit", Target: op.Target, Skill: action}
}

func (p *AssaultProgress) selectRoute(b *SiegeBattle, f AssaultFrame, melee int, controller int64) (AssaultRoute, bool, bool) {
	if r := b.opened(); r != nil {
		p.Door = 0
		return *r, true, false
	}
	var route AssaultRoute
	for _, r := range b.Approaches {
		if r.Door == p.Door {
			route = r
			route.Golem = p.Golem
			break
		}
	}
	if route.Door == 0 || !route.Golem && melee == 0 {
		var ok bool
		route, ok = b.ChooseApproach(f.Camp, f.Guards, f.Terrain, melee, controller != 0)
		if !ok {
			return AssaultRoute{}, false, false
		}
		p.Door = route.Door
		p.Golem = route.Golem
		p.Since = f.At
		p.StartedCast = false
	}
	if route.Golem {
		hp := b.Doors[route.Door].HP
		casting := engineSkill(f.Actors[controller].Summoning)
		if hp < p.HP || casting && !p.StartedCast {
			p.Since = f.At
		}
		p.StartedCast = p.StartedCast || casting
		p.HP = hp
		if !casting && f.At-p.Since >= 8*siegeMinute {
			alt, ok := b.ChooseApproach(f.Camp, f.Guards, f.Terrain, melee, false)
			p.Door = alt.Door
			p.Golem = false
			return alt, ok, true
		}
	}
	return route, true, false
}

// Only these flags are needed by the per-tick assault planner.
type assaultRole struct{ Ranged, Caster, Healer, Tank bool }
type assaultTick struct {
	escort      [2]int64
	awaitHealer bool
	AssaultFrame
	b          *SiegeBattle
	o          SiegeOrder
	clan       SiegeClan
	members    map[int64]assaultRole
	route      AssaultRoute
	op         AssaultStep
	controller int64
	melee      int
}

func (p *AssaultProgress) Plan(b *SiegeBattle, o SiegeOrder, s SiegeClan, f AssaultFrame) AssaultPlan {
	stop := AssaultPlan{Phase: "withdraw"}
	if f.Terrain == nil || !b.active(f.At) || o.Castle != b.Castle || o.Start != b.Start || o.End != b.End || o.Clan != s.ID || o.Leader != s.Leader || !s.valid() || s.Level < 4 || s.OwnsCastle || s.Dissolving || b.Side(s.ID) != "attacker" {
		return stop
	}
	if p.Castle != b.Castle || p.Start != b.Start || p.Clan != s.ID || p.Takeover != b.Takeover {
		*p = AssaultProgress{Castle: b.Castle, Start: b.Start, Clan: s.ID, Takeover: b.Takeover}
	}
	o.Defense = false
	o = o.Refresh(s)
	t := assaultTick{AssaultFrame: f, b: b, o: o, clan: s, members: make(map[int64]assaultRole, len(s.Members)), controller: f.controller(o)}
	for _, m := range s.Members {
		t.members[m.ID] = assaultRole{m.Ranged, m.Caster, m.Healer, m.Tank}
	}
	flag, placed := b.Flags[s.ID]
	outside, total, available := 0, 0, 0
	for _, group := range o.Parties {
		for _, id := range group {
			total++
			a := f.Actors[id]
			m := t.members[id]
			if !a.OnField {
				outside++
			}
			if a.Alive && !m.Ranged && !m.Caster {
				t.melee++
				if flag.HP <= 0 || !slices.Contains(o.Reserve, id) {
					available++
				}
			}
		}
	}
	if placed && flag.HP == 0 && outside*5 > total*4 {
		if !p.Overwhelmed {
			p.LostAt = f.At
			p.Overwhelmed = true
		} else if f.At-p.LostAt >= siegeMinute {
			return stop
		}
	} else {
		p.Overwhelmed = false
	}
	var plan AssaultPlan
	switch rival := b.rival(s.ID); {
	case !placed && f.CanPlace:
		t.op = AssaultStep{Phase: "camp", Anchor: f.Camp}
	case rival != 0:
		t.op = AssaultStep{Phase: "flag", Anchor: b.Flags[rival].Position, Target: rival}
		plan.Dismiss = true
		p.Door = 0
	default:
		var ok bool
		t.route, ok, plan.Dismiss = p.selectRoute(b, f, available, t.controller)
		if !ok {
			if plan.Dismiss {
				stop.Dismiss = true
				return stop
			}
			return AssaultPlan{Phase: "wait"}
		}
		t.op = b.objective(t.route, s.ID, f.Actors[o.Leader].CastingSeal)
	}
	plan.Phase = t.op.Phase
	if t.op.Phase == "outer" && t.op.Golem && t.controller != 0 && !engineSkill(f.Actors[t.controller].GolemSkill) {
		t.escort = t.cover(t.controller)
	}
	if t.op.Phase == "seal" && f.Actors[o.Leader].Alive && f.Actors[o.Leader].Position.distance(t.op.Anchor) <= 10 {
		healer := t.cover(o.Leader)[1]
		if healer != 0 && f.Actors[healer].Position.distance(f.Actors[o.Leader].Position) > 250 {
			if !p.WaitingHealer {
				p.SealWaitSince = f.At
			}
			t.awaitHealer = f.At-p.SealWaitSince < 12000
			p.WaitingHealer = true
		} else {
			p.WaitingHealer = false
		}
	} else {
		p.WaitingHealer = false
	}
	for _, group := range o.Parties {
		for index, id := range group {
			if _, ok := f.Actors[id]; !ok {
				continue
			}
			cmd := t.command(id, index, group)
			cmd.Actor = id
			if cmd.Action != "" {
				if plan.Commands == nil {
					plan.Commands = make([]AssaultCommand, 0, total)
				}
				plan.Commands = append(plan.Commands, cmd)
			}
		}
	}
	return plan
}

func (t assaultTick) command(id int64, index int, group []int64) AssaultCommand {
	a := t.Actors[id]
	op := t.op
	r := t.route
	hold := AssaultCommand{Action: "wait"}
	flag := t.b.Flags[t.o.Clan]
	if !a.Alive {
		if a.BeingRaised || t.At-a.DeadAt < 12000 {
			return hold
		}
		if flag.HP > 0 {
			return AssaultCommand{Action: "restart_camp"}
		}
		return AssaultCommand{Action: "restart_town"}
	}
	if a.Busy || a.CastingSeal != 0 {
		return hold
	}
	if !a.OnField {
		return AssaultCommand{Action: "return", To: t.Camp}
	}
	if a.HealTarget != 0 {
		return AssaultCommand{Action: "heal", Target: a.HealTarget}
	}
	if a.Threat != 0 {
		return AssaultCommand{Action: "fight", Target: a.Threat}
	}
	if op.Phase == "camp" {
		if id != t.o.Leader {
			return a.move(t.Camp, 180, t.At)
		}
		if cmd := a.move(t.Camp, 38, t.At); cmd.Action != "" {
			return cmd
		}
		return AssaultCommand{Action: "headquarters", Skill: 247}
	}
	if op.Phase == "flag" {
		return AssaultCommand{Action: "attack_flag", Target: op.Target, To: op.Anchor}
	}
	if op.Phase == "" {
		return hold
	}
	if id != 0 && (id == t.escort[0] || id == t.escort[1]) {
		point := op.Anchor
		if r.Deploy != nil {
			point = *r.Deploy
		}
		if engineSkill(t.Actors[t.controller].Summoning) {
			point = t.Actors[t.controller].Position
		}
		return AssaultCommand{Action: "cover", Target: t.controller, To: point}
	}
	if op.Phase == "outer" && flag.HP > 0 && slices.Contains(t.o.Reserve, id) {
		return AssaultCommand{Action: "guard", To: flag.Position}
	}
	if op.Phase != "outer" && !a.Inside {
		return a.move(r.crossing(t.Terrain, index, a), 32, t.At)
	}
	if op.Phase == "outer" || op.Phase == "inner" {
		d := t.b.Doors[op.Target]
		if id == t.controller && (engineSkill(a.GolemSkill) || op.Golem || op.Phase == "inner" && d.HP > int64(t.melee)*95*300) {
			return t.engine(a, r, op)
		}
		if a.RangedReach > 0 {
			canFire := func(p SiegePoint) bool {
				return math.Hypot(p.X-d.Position.X, p.Y-d.Position.Y) <= a.RangedReach && t.Terrain.Visible(p, d.Position)
			}
			if canFire(a.Position) {
				return AssaultCommand{Action: "hit_door", Target: op.Target, Skill: a.StructureSkill}
			}
			if op.Phase == "outer" {
				for _, pt := range r.Firing {
					if canFire(pt) {
						return a.move(pt, 10, t.At)
					}
				}
			}
		}
		if t.members[id].Ranged || t.members[id].Caster {
			return AssaultCommand{Action: "cover", To: op.Anchor}
		}
	}
	if op.Phase == "seal" {
		if id != t.o.Leader {
			return AssaultCommand{Action: "cover", Target: t.o.Leader, To: op.Anchor}
		}
		if cmd := a.move(op.Anchor, 10, t.At); cmd.Action != "" {
			return cmd
		}
		if t.awaitHealer {
			return hold
		}
		altar, ok := t.b.artifact(op.Artifact)
		if !ok || !t.b.canSeal(t.clan, id, altar, a.Position, t.Terrain.Visible(a.Position, altar.Position)) {
			return hold
		}
		return AssaultCommand{Action: "seal", Skill: 246, Target: op.Artifact}
	}
	if op.Phase == "crystal" && !slices.Contains(group, t.o.Leader) {
		if altar, ok := t.b.artifact(op.Artifact); ok {
			return AssaultCommand{Action: "cover", To: altar.Position}
		}
	}
	if cmd := a.move(lane(t.Terrain, op.Anchor, r.Heading, index, nil), 32, t.At); cmd.Action != "" {
		return cmd
	}
	action := "fight"
	switch op.Phase {
	case "outer", "inner":
		action = "hit_door"
	case "crystal", "tower", "outer_tower", "inner_tower":
		action = "hit_tower"
	}
	return AssaultCommand{Action: action, Target: op.Target}
}

// cover chooses the live healer and a tank (or another escort) from the same party.
func (t assaultTick) cover(actor int64) [2]int64 {
	var guard, healer int64
	for _, g := range t.o.Parties {
		if !slices.Contains(g, actor) {
			continue
		}
		for _, id := range g {
			if id == actor || !t.Actors[id].Alive {
				continue
			}
			if healer == 0 && t.members[id].Healer {
				healer = id
			}
			if guard == 0 && t.members[id].Tank {
				guard = id
			}
		}
		if guard == 0 {
			for _, id := range g {
				if id != actor && id != healer && t.Actors[id].Alive {
					guard = id
					break
				}
			}
		}
		break
	}
	return [2]int64{guard, healer}
}
