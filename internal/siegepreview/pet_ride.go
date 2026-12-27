package siegepreview

func (t TrainingTerrain) petAcademy() *Academy { return t.Academy }
func (u *Fighter) riding() bool {
	p := u.Companion
	return p != nil && p.Progress != nil && p.Progress.Mounted && p.HP > 0
}
func (u *Fighter) rideStats(level int) (float64, float64) {
	if u.Wyvern != nil {
		return u.Attack, u.Wyvern.Stats.Run
	}
	if !u.riding() {
		return u.Attack, u.Speed
	}
	p := u.Companion
	gap := p.Stats.Level - level
	attack, speed := p.Stats.PAtk, p.Stats.Run
	if gap > 5 {
		attack *= max(.05, .5-float64(gap-6)*.05)
	}
	if gap >= 10 {
		speed *= .5
	}
	if 2*p.Feed < p.Stats.MaxFeed {
		speed *= .5
	}
	return attack, speed
}
func (c *combatant) attackPower() float64 {
	a, _ := c.rideStats(c.member.Level)
	if c.jewels().has(valakas) {
		a *= 1.04
	}
	return a
}
func (e *encounter) dismount(c *combatant) {
	p := c.Companion
	p.Position = c.Actor.Position
	p.Progress.Mounted = false
	e.events = append(e.events, CombatEvent{"dismount", c.id, c.id, int64(p.Stats.NPCID)})
}
func (e *encounter) managePet(c *combatant) bool {
	p := c.Companion
	if p == nil || p.Progress == nil {
		return false
	}
	if c.Wyvern != nil {
		return true
	}
	idle := !e.used[c.id] && !c.Actor.Busy && c.Actor.CastingSeal == 0 && c.Casting == nil && !c.disabled() && c.ReadyAt <= e.at && c.Raising == 0
	if p.HP == 0 {
		if idle && c.PetScrolls > 0 && e.academy != nil && p.Progress.DeadUntil > e.at+15000 && !c.Escape.Fleeing {
			if distance(c.Actor.Position, p.Position) > 400 {
				e.move(c, p.Position, "seek_pet")
			} else if e.geo.Sight(c.Actor.Position, p.Position, 0) {
				c.PetScrolls--
				c.Casting = &SpellCast{Skill: Skill{ID: 2179, Kind: "pet_revive", CastMS: 15000}, Target: c.id, Due: e.at + 15000, Takeover: e.world.Battle.Takeover}
				e.log("pet_revive", c, c, 6387)
			}
		}
		return true
	}
	if petCategory(p.Stats.NPCID) != "strider" {
		return false
	}
	if c.riding() {
		p.Position = c.Actor.Position
	}
	if !idle || p.Casting != nil || p.Ready > e.at || p.Feed*100 < p.Stats.MaxFeed*55 {
		return c.riding()
	}
	enemy := e.target(c)
	if c.riding() {
		if enemy != nil && !c.Escape.Fleeing {
			e.dismount(c)
			return false
		}
		return true
	}
	if c.LastStrike > 0 && e.at-c.LastStrike < 1000 || enemy != nil || c.Escape.Fleeing || p.Target != 0 || c.rooted() || distance(c.Actor.Position, p.Position) > 100 {
		return false
	}
	p.Progress.Mounted = true
	_, speed := c.rideStats(c.member.Level)
	if speed <= c.Speed {
		p.Progress.Mounted = false
		return false
	}
	p.Position = c.Actor.Position
	e.events = append(e.events, CombatEvent{"mount", c.id, c.id, int64(p.Stats.NPCID)})
	return true
}
