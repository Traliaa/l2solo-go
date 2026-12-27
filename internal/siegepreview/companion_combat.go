package siegepreview

func ownerWaits(canTake, onOwner bool, ownerHate, petHate, nextHit, petHit int64) bool {
	if !canTake {
		return false
	}
	if onOwner {
		return ownerHate-petHate < petHit
	}
	return ownerHate+nextHit >= petHate
}

func (e *encounter) companions() {
	for _, c := range e.all {
		if c.landed || c.id < 0 || !c.present() || c.Actor.GolemSkill != 0 || c.Actor.Summoning != 0 {
			continue
		}
		if c.raid == nil && (e.petJobs(c) || e.managePet(c)) {
			continue
		}
		if !c.Escape.Fleeing {
			e.maintain(c)
		}
		p := c.Companion
		if p == nil || e.baby(c, p) {
			continue
		}
		var o *combatant
		if !c.Escape.Fleeing && !c.Actor.Busy && !c.disabled() {
			o = e.target(c)
		}
		dest, reach, id := c.Actor.Position, 80., int64(0)
		if o != nil {
			dest, reach, id = o.Actor.Position, max(40, p.Stats.AtkRadius), o.id
		}
		if p.Target != id {
			p.Target, p.OwnerHate, p.PetHate = id, 0, 0
			e.events = append(e.events, CombatEvent{"pet_order", c.id, id, 0})
		}
		if e.special(c, o, p) {
			continue
		}
		if distance(p.Position, dest) > reach {
			speed := p.Stats.Run
			if p.Feed*2 < p.Stats.MaxFeed {
				speed *= .5
			}
			q, ok := advance(e.geo, p.Position, dest, speed*float64(e.elapsed)/1000)
			m := e.world.Layout
			blocked := c.side == "attacker" && m.Inside(q) && !m.Inside(p.Position) && !e.world.breached()
			if ok && e.inBounds(q, c.PetPlan != nil || c.raid != nil) && !blocked {
				p.Position = q
				e.events = append(e.events, CombatEvent{"pet_move", c.id, id, 0})
			}
			continue
		}
		if o == nil || p.Ready > e.at || p.Stats.PAtk <= 0 || !e.geo.Sight(p.Position, dest, 0) {
			continue
		}
		n := max(1, e.geo.Damage(p.Stats.PAtk, 0, o.pDef()))
		p.Ready = e.at + max(1, int64(500000/max(1, p.Stats.AtkSpd)))
		p.PetHate += n
		// Credit the owner without consuming its independent turn or weapon cooldown.
		used := e.used[c.id]
		before := o.HP
		e.damage(blow{c, o, n}, "pet_hit")
		for _, s := range p.Actions {
			if s.ID == 4233 {
				p.HP = min(p.Stats.MaxHP, p.HP+(before-o.HP)*15/100)
				break
			}
		}
		e.used[c.id] = used
	}
}

func (e *encounter) holdStrike(c, o *combatant, next int64) bool {
	p := c.Companion
	if p == nil || o.id >= 0 || p.Target != o.id {
		return false
	}
	for _, ally := range e.all {
		if ally != c && c.party(ally) && ally.present() {
			return false
		}
	}
	if c.BaseClass != 13 && c.BaseClass != 14 && c.BaseClass != 28 && c.BaseClass != 41 {
		return false
	}
	canTake := p.Stats.PAtk > 0 && distance(p.Position, o.Actor.Position) <= max(40, p.Stats.AtkRadius) && e.geo.Sight(p.Position, o.Actor.Position, 0)
	return ownerWaits(canTake, p.OwnerHate >= p.PetHate, p.OwnerHate, p.PetHate, next, e.geo.Damage(p.Stats.PAtk, 0, o.pDef()))
}

func (e *encounter) guardAgainstPet(g, c *combatant) bool {
	p := c.Companion
	if p == nil || p.Target != g.id || p.PetHate <= p.OwnerHate || !e.geo.Visible(g.Actor.Position, p.Position) {
		return false
	}
	g.Focus, g.FocusUntil = c.id, e.at+4000
	if distance(g.Actor.Position, p.Position) > g.Reach {
		if distance(e.world.Guards[-g.id].Post.Spawn, p.Position) <= 1200 {
			e.move(g, p.Position, "pursue_pet")
		}
		return true
	}
	if !e.geo.Sight(g.Actor.Position, p.Position, 0) {
		return true
	}
	n := min(p.HP, max(1, e.geo.Damage(g.Attack, 0, max(1, p.Stats.PDef))))
	if p.ShieldUntil > e.at {
		var reflected int64
		n, reflected = reflectHit(n, 20, p.Stats.MaxHP)
		if reflected > 0 {
			used := e.used[c.id]
			e.damage(blow{c, g, reflected}, "reflect")
			e.used[c.id] = used
		}
	}
	p.HP -= n
	g.ReadyAt = e.at + g.Cooldown
	e.log("guard_pet", g, c, n)
	if p.HP == 0 {
		if p.Progress != nil && e.academy != nil {
			e.academy.petDeath(p, e.at)
		} else {
			c.Companion = nil
		}
		e.events = append(e.events, CombatEvent{"pet_dead", g.id, c.id, 0})
	}
	return true
}
