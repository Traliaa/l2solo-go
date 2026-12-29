package siegepreview

import (
	"errors"
	p "l2solo/internal/bots/population"
	"maps"
	"math"
	"slices"
)

// Vitals belong to the isolated world. Support values are resolved learned
// skills, in HP, MP, world units and milliseconds, not class defaults.
type Vitals struct {
	EpicHP                                                        int64 `json:",omitempty"`
	HP, MaxHP, CP, MP                                             int64
	Defence                                                       float64
	Heal, EmergencyHeal, HealCost, ReviveHP, ReviveCost, ReviveMS int64
	SupportRange                                                  float64
	Focus, FocusUntil, Aggressor, HitAt, LastVictim, LastStrike   int64
	Raising, RaiseDue                                             int64
}
type CombatEvent struct {
	Action                string
	Actor, Target, Amount int64
}

func (e *encounter) log(action string, c, o *combatant, n int64) {
	e.events = append(e.events, CombatEvent{action, c.id, o.id, n})
	e.used[c.id] = true
}

func (m CastleMap) onField(v Point) bool {
	a := m.Field
	if len(a) == 0 {
		return true
	}
	return len(a) == 6 && v.X >= a[0] && v.X <= a[3] && v.Y >= a[1] && v.Y <= a[4] && v.Z >= a[2] && v.Z <= a[5]
}

func (w *World) encounter(at int64, terrain Terrain) (*encounter, error) {
	size := len(w.Guards)
	for _, s := range w.Squads {
		if s != nil {
			size += len(s.Units)
		}
	}
	e := &encounter{all: make([]*combatant, 0, size), world: w, at: at, elapsed: min(1000, at-max(w.At, w.Battle.Start)), geo: terrain.Bind(w.Layout, &w.Battle), byID: make(map[int64]*combatant, size), used: make(map[int64]bool, size)}
	if t, ok := terrain.(interface{ petAcademy() *Academy }); ok {
		e.academy = t.petAcademy()
	}
	if r, ok := terrain.(interface{ regions() *RegionIndex }); ok && e.academy != nil {
		e.regions = r.regions()
	}
	for _, id := range slices.Sorted(maps.Keys(w.Squads)) {
		s := w.Squads[id]
		if s == nil || id <= 0 || s.Clan.ID != id {
			return nil, errors.New("invalid squad")
		}
		order, ok := w.Battle.OrderFor(s.Clan, at)
		if !ok {
			continue
		}
		if s.LastTick >= at {
			return nil, ErrConflict
		}
		members := make(map[int64]*p.SiegeMember, len(s.Clan.Members))
		for i := range s.Clan.Members {
			m := &s.Clan.Members[i]
			members[m.ID] = m
		}
		for i, group := range order.Parties {
			for _, actor := range group {
				u := s.Units[actor]
				if u == nil {
					continue
				}
				if u.Actor.OnField && !e.inBounds(u.Actor.Position, u.PetPlan != nil || w.Raids[id] != nil) {
					return nil, errors.New("actor outside siege field")
				}
				if v := u.Wyvern; v != nil && (!u.riding() || v.Next <= 0 || v.Stats.FeedNormal <= 0 || v.Feed <= 0 || v.Feed > v.Stats.MaxFeed) {
					return nil, errors.New("invalid wyvern")
				}
				if p := u.Companion; p != nil && (!e.inBounds(p.Position, u.PetPlan != nil || w.Raids[id] != nil) || p.HP < 0 || p.HP > p.Stats.MaxHP || p.MP < 0 || p.MP > p.Stats.MaxMP || p.Life < 0 || p.Next <= 0 || p.Feed < 0 || p.Feed > p.Stats.MaxFeed || p.Life == 0 && p.Stats.FeedNormal <= 0) {
					return nil, errors.New("invalid companion position or vitals")
				}
				member := members[actor]
				if member == nil {
					return nil, errors.New("invalid combat roster or vitals")
				}
				if trainer, ok := terrain.(interface{ prepare(*Fighter, int) error }); ok && u.Training != nil {
					if err := trainer.prepare(u, member.Level); err != nil {
						return nil, err
					}
				}
				u.syncEpicHP()
				if u.MP < 0 || u.MaxMP < 0 || u.MaxMP > 0 && u.MP > u.MaxMP || actor <= 0 || e.byID[actor] != nil || u.MaxHP <= 0 || u.HP < 0 || u.HP > u.MaxHP || u.CP < 0 || u.Defence <= 0 || u.Actor.Alive != (u.HP > 0) || u.Cooldown <= 0 || u.HealCost < 0 || u.ReviveCost < 0 {
					return nil, errors.New("invalid combat roster or vitals")
				}
				c := &combatant{Fighter: u, id: actor, clan: id, group: i, groups: len(order.Parties), member: *member, side: w.Battle.Side(id)}
				e.all = append(e.all, c)
				e.byID[actor] = c
			}
		}
	}
	if e.regions != nil {
		e.stream()
	}
	w.recoverGuards(at)
	for _, id := range slices.Sorted(maps.Keys(w.Guards)) {
		g := w.Guards[id]
		c := &combatant{Fighter: &g.Unit, id: -id, side: "defender"}
		if g.Wild {
			c.side = "wild"
		}
		e.all = append(e.all, c)
		e.byID[c.id] = c
	}
	return e, nil
}

type combatNavigator interface {
	PollCombat(Point, Point) ([]Point, RouteState)
}
type combatSurface struct {
	Surface
	nav   combatNavigator
	stats *NavigationStats
}

func (g combatSurface) Next(a, b Point, _ int) (Point, bool) {
	path, state := g.nav.PollCombat(a, b)
	if state == RouteSubmitted {
		g.stats.CombatSearches++
	}
	if state != RouteReady && state != RouteClosed {
		g.stats.CombatDeferred++
	}
	if len(path) == 0 {
		return a, false
	}
	return path[0], true
}
func (e *encounter) movementSurface(action string) Surface {
	switch action {
	case "approach_heal", "pursue", "defend", "pursue_pet", "seek_corpse", "kite", "flank", "raid_intercept", "raid_guard", "raid_retreat", "escape":
		if nav, ok := e.geo.(combatNavigator); ok {
			return combatSurface{e.geo, nav, &e.march.stats}
		}
	}
	return e.geo
}

func (e *encounter) move(c *combatant, to Point, action string) bool {
	if c.rooted() {
		return false
	}
	_, speed := c.rideStats(c.member.Level)
	speed *= c.factor("slow")
	q, ok := advance(e.movementSurface(action), c.Actor.Position, to, speed*float64(e.elapsed)/1000)
	if !ok || !e.inBounds(q, c.PetPlan != nil || c.raid != nil || c.side == "wild") || c.side == "attacker" && e.world.Layout.Inside(q) && !e.world.Layout.Inside(c.Actor.Position) && !e.world.breached() {
		return false
	}
	c.face(q)
	e.place(c, q)
	if c.riding() {
		c.Companion.Position = q
	}
	c.Actor.Last = nil
	e.log(action, c, c, 0)
	return true
}

func (e *encounter) danger(o *combatant) bool {
	for _, n := range e.nearby(o.Actor.Position, 1400) {
		if n.id < 0 && n.present() && n.Focus == o.id && n.FocusUntil >= e.at && distance(n.Actor.Position, o.Actor.Position) <= 1400 {
			return true
		}
	}
	return false
}

func (e *encounter) raises() {
	for _, o := range e.all {
		o.Actor.BeingRaised = false
	}
	for _, c := range e.all {
		if c.Raising == 0 {
			continue
		}
		o := e.byID[c.Raising]
		if o == nil || c.ReviveHP <= 0 || c.disabled() || c.has("silence") || !c.present() || c.Actor.Busy || !c.party(o) || o.Actor.Alive || !o.Actor.OnField || o.Actor.BeingRaised || e.danger(o) || distance(c.Actor.Position, o.Actor.Position) > c.SupportRange || !e.geo.Visible(c.Actor.Position, o.Actor.Position) {
			c.Raising = 0
			c.RaiseDue = 0
			continue
		}
		e.used[c.id] = true
		if e.at < c.RaiseDue {
			o.Actor.BeingRaised = true
			continue
		}
		o.HP = min(o.MaxHP, c.ReviveHP)
		o.Actor.Alive = true
		o.Actor.DeadAt = 0
		o.Aggressor = 0
		o.ReadyAt = e.at + o.Cooldown
		e.used[o.id] = true
		c.Raising = 0
		c.RaiseDue = 0
		c.ReadyAt = e.at + c.Cooldown
		e.log("revived", c, o, o.HP)
	}
}
func (e *encounter) support(c *combatant) bool {
	if c.SupportRange <= 0 {
		return false
	}
	healCost := c.jewels().cost(c.HealCost)
	if c.Heal > 0 && c.MP >= healCost {
		var target *combatant
		ratio := .72
		for _, o := range e.nearby(c.Actor.Position, 1200) {
			canHeal := c.party(o) || c.patrol && c.epicAlly(o) && c.clan != o.clan
			if !o.present() || !canHeal || distance(c.Actor.Position, o.Actor.Position) > 1200 {
				continue
			}
			r := float64(o.HP) / float64(o.MaxHP)
			if r < ratio {
				target = o
				ratio = r
			}
		}
		if target != nil {
			if distance(c.Actor.Position, target.Actor.Position) > c.SupportRange || !e.geo.Visible(c.Actor.Position, target.Actor.Position) {
				return e.move(c, target.Actor.Position, "approach_heal")
			}
			amount := c.Heal
			if ratio < .35 {
				amount = max(amount, c.EmergencyHeal)
			}
			q := c.charge(true)
			e.spend(c, q)
			amount = min(target.jewels().heal(q.heal(amount)), target.MaxHP-target.HP)
			target.HP += amount
			c.MP -= healCost
			c.ReadyAt = e.at + c.Cooldown
			e.log("heal", c, target, amount)
			return true
		}
	}
	if c.ReviveHP <= 0 || c.ReviveMS <= 0 || c.MP < c.ReviveCost || c.recent(e.at, 4000) {
		return false
	}
	for _, o := range e.nearby(c.Actor.Position, c.SupportRange) {
		if !c.party(o) || o.Actor.Alive || !o.Actor.OnField || o.Actor.BeingRaised || distance(c.Actor.Position, o.Actor.Position) > c.SupportRange || e.danger(o) || !e.geo.Visible(c.Actor.Position, o.Actor.Position) {
			continue
		}
		o.Actor.BeingRaised = true
		c.Raising = o.id
		c.RaiseDue = e.at + c.ReviveMS
		e.spend(c, c.charge(true))
		c.MP -= c.ReviveCost
		e.log("raise", c, o, 0)
		return true
	}
	return false
}

func (e *encounter) restart(c *combatant) {
	if c.Actor.Alive || c.Actor.BeingRaised || !c.Actor.OnField || e.at-c.Actor.DeadAt < 12000 {
		return
	}
	w := e.world
	pos := w.Layout.Restart
	action := "restart_castle"
	if c.side == "attacker" {
		flag := w.Battle.Flags[c.clan]
		if flag.HP <= 0 {
			c.Actor.OnField = false
			e.log("restart_town", c, c, 0)
			return
		}
		pos = flag.Position
		action = "restart_camp"
	}
	if !w.Layout.onField(pos) || !e.geo.Straight(pos, pos) {
		return
	}
	c.Actor = p.AssaultActor{Position: pos, Alive: true, OnField: true, ReadySummon: c.Actor.ReadySummon, RangedReach: c.Actor.RangedReach, StructureSkill: c.Actor.StructureSkill}
	c.HP = c.MaxHP
	if p := c.Companion; p != nil && p.Progress != nil && p.HP > 0 {
		p.Position = pos
	}
	c.ReadyAt = e.at + c.Cooldown
	c.Aggressor = 0
	e.log(action, c, c, c.HP)
}

type blow struct {
	from, to *combatant
	damage   int64
}

func (e *encounter) attacks() {
	var hits []blow
	for _, c := range e.all {
		if !c.present() || e.used[c.id] || c.Actor.Busy || c.ReadyAt > e.at || c.Actor.CastingSeal != 0 || c.attackPower() <= 0 {
			continue
		}
		var o *combatant
		if c.id < 0 {
			o = e.guardTarget(c)
		} else {
			o = e.target(c)
		}
		if o == nil {
			continue
		}
		if c.id < 0 && e.guardAgainstPet(c, o) {
			continue
		}
		c.Focus = o.id
		c.FocusUntil = e.at + 4000
		d := distance(c.Actor.Position, o.Actor.Position)
		if d > c.Reach {
			if o.Wyvern != nil {
				continue
			}
			if c.id > 0 || e.world.Guards[-c.id].Raid != nil || distance(e.world.Guards[-c.id].Post.Spawn, o.Actor.Position) <= 1200 {
				e.move(c, o.Actor.Position, "pursue")
			}
			continue
		}
		if o.Wyvern != nil && !e.visible(c, o) || o.Wyvern == nil && !e.geo.Sight(c.Actor.Position, o.Actor.Position, 0) {
			continue
		}
		if c.id > 0 && o.id < 0 && e.holdStrike(c, o, e.geo.Damage(c.Attack, 0, o.pDef())) {
			e.used[c.id] = true
			continue
		}
		c.face(o.Actor.Position)
		if e.raidBlocked(c, o, false) {
			continue
		}
		if hits == nil {
			hits = make([]blow, 0, len(e.all))
		}
		hits = e.swing(c, o, hits)
		e.used[c.id] = true
		c.ReadyAt = e.at + max(1, int64(float64(c.Cooldown)/c.jewels().speed()/c.factor("dance_of_fury", "haste", "decrease_atk_spd")))
	}
	// Resolve all swings selected on the same snapshot, even mutual kills.
	e.events = slices.Grow(e.events, len(hits))
	for _, h := range hits {
		e.melee(h)
	}
}
func (e *encounter) damage(h blow, action string) {
	c, o := h.from, h.to
	if c.id > 0 && o.id > 0 && c != o && (c.epic != nil || o.epic != nil) && !c.epicEnemy(o) {
		return
	}
	if !o.Actor.Alive || action != "baium_gift" && !e.zoneAccess(c, o) {
		return
	}
	if action != "reflect" {
		e.interrupt(c, o, h.damage)
	}
	c.remember(o, e.at)
	damage := h.damage
	if n := o.Companion.transfer(o.Actor.Position, damage); n > 0 {
		damage -= n
		e.events = append(e.events, CombatEvent{"transfer_pain", o.id, o.id, n})
	}
	if c.id > 0 && o.id > 0 {
		cp := min(o.CP, damage)
		damage -= cp
		o.CP -= cp
	}
	if p := c.Companion; p != nil && o.id < 0 && p.Target == o.id && action != "pet_hit" {
		p.OwnerHate += damage
	}
	if action == "pet_hit" {
		e.petDamage(c, o, damage)
	}
	dealt := min(o.HP, damage)
	o.HP = max(0, o.HP-damage)
	if dealt > 0 {
		e.accessHit(c, o)
	}
	o.Aggressor = c.id
	o.HitAt = e.at
	if o.side == "wild" && e.regions != nil && e.world.Guards[-o.id].Raid != nil && damage > 0 {
		e.raidHit(o, c, dealt)
	} else if o.side == "wild" && e.regions != nil && damage > 0 {
		e.alert(o, c)
	}
	if action == "reflect" {
		e.events = append(e.events, CombatEvent{action, c.id, o.id, h.damage})
	} else {
		c.LastVictim = o.id
		c.LastStrike = e.at
		e.log(action, c, o, h.damage)
	}
	if o.HP != 0 {
		return
	}
	e.questKill(c, o)
	e.petRewards(c, o)
	if o.Wyvern != nil {
		e.place(o, o.Wyvern.LastGround)
		o.stopFlight(e.at)
	}
	o.Cubics = nil
	o.Remembered, o.RememberedAt = 0, 0
	if p := o.Companion; p != nil && p.Progress != nil {
		p.Progress.Mounted = false
		p.Target = 0
		p.HealDue = 0
	} else {
		o.Companion = nil
	}
	o.Effects = nil
	o.Combo = Combo{}
	o.Footwork = Footwork{}
	o.Escape = Escape{}
	o.Casting = nil
	clear(o.ControlClaims)
	o.Actor.Alive = false
	o.Actor.DeadAt = e.at
	o.Actor.CastingSeal = 0
	o.Actor.GolemSkill = 0
	o.Actor.Summoning = 0
	o.Raising = 0
	o.Focus = 0
	if o.id < 0 {
		g := e.world.Guards[-o.id]
		if g.Raid != nil && e.regions != nil {
			e.raidDeath(g)
		} else if g.Post.RespawnMS > 0 {
			g.ReturnAt = e.at + g.Post.RespawnMS
			if g.Wild && e.regions != nil {
				g.ReturnAt += int64(math.Round((2*e.world.wildRoll() - 1) * e.regions.rules[g.Post.Slot].bias * 1000))
			}
		}
	} else if cast, ok := e.world.Battle.PendingSeals[o.clan]; ok && cast.Leader == o.id {
		delete(e.world.Battle.PendingSeals, o.clan)
	}
	e.events = append(e.events, CombatEvent{"death", c.id, o.id, 0})
}
func (w *World) round(at int64, terrain Terrain) (Report, error) {
	var out Report
	if at <= w.At {
		return out, ErrConflict
	}
	e, err := w.encounter(at, terrain)
	if err != nil {
		return out, err
	}
	w.Combined = true
	w.At = at
	e.upkeep()
	e.periodic()
	e.magic()
	e.grid = nil // Flights and raid teleports can change cell membership.
	e.flights()
	e.cubicActions()
	e.raises()
	e.survive()
	if e.regions != nil {
		e.raidOrders()
		e.raidActions()
	}
	if len(e.all) >= 64 {
		e.indexCombat()
	}
	e.companions()
	for _, c := range e.all {
		if c.id > 0 && c.present() && !e.used[c.id] && !c.Actor.Busy && c.Actor.CastingSeal == 0 && at >= c.ReadyAt {
			if !c.has("silence") {
				e.support(c)
			}
		}
	}
	e.reposition()
	e.planMagic()
	e.attacks()
	if e.regions != nil {
		e.wander()
	}
	for _, c := range e.all {
		if c.id < 0 {
			continue
		}
		if !c.Actor.Alive {
			e.restart(c)
			e.used[c.id] = true
			continue
		}
		if c.raid != nil {
			e.used[c.id] = true
		}
		if c.side == "defender" && c.present() && !e.used[c.id] && !c.Actor.Busy && c.ReadyAt <= at {
			goal := w.post(c)
			if distance(c.Actor.Position, goal) > 90 {
				e.move(c, goal, "defend")
			}
		}
	}
	out.Phase = "battle"
	out.Combat = e.events
	out.AI = e.ai
	out.Navigation = e.march.stats
	for _, id := range slices.Sorted(maps.Keys(w.Squads)) {
		s := w.Squads[id]
		order, ok := w.Battle.OrderFor(s.Clan, at)
		if !ok {
			continue
		}
		if order.Defense {
			s.LastTick = at
			continue
		}
		report, err := w.assault(id, at, terrain, e.used)
		if err != nil {
			return Report{}, err
		}
		out.Applied = append(out.Applied, report.Applied...)
		out.Deferred = append(out.Deferred, report.Deferred...)
		out.Effects = append(out.Effects, report.Effects...)
		if report.Phase == "captured" {
			out.Phase = "captured"
			break
		}
	}
	return out, nil
}
