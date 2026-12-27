package siegepreview

func (b bossData) healer(g *Guard) bool {
	if g.Raid == nil || g.Roam.Leader == 0 {
		return false
	}
	if b.packs[g.Raid.Boss][g.Raid.Pack].Healer {
		return true
	}
	for _, s := range b.skills[int(g.Post.Template)] {
		if s.Kind == "heal" {
			return true
		}
	}
	return false
}
func (e *encounter) bossTarget(c *combatant, g *Guard) *combatant {
	if c.disabled() || g.Post.Template == 12002 || !c.present() {
		return nil
	}
	leader := e.world.Guards[bossSlot(g.Raid.Boss)]
	if leader == nil || !leader.Unit.Actor.Alive {
		return nil
	}
	if c.recent(e.at, 5000) {
		if a := e.byID[c.Aggressor]; a != nil && a.present() && a.id > 0 && distance(c.Actor.Position, a.Actor.Position) <= 1600 && e.visible(c, a) {
			return a
		}
	}
	if !leader.Raid.Engaged {
		return nil
	}
	var best *combatant
	d := 1600.
	for _, o := range e.all {
		if o.id < 0 {
			break
		}
		if !o.present() || o.raid == nil || o.raid.Boss != g.Raid.Boss || o.raid.Stage != "fight" {
			continue
		}
		if v := distance(o.Actor.Position, c.Actor.Position); v < d && e.visible(c, o) {
			best, d = o, v
		}
	}
	return best
}
func (e *encounter) raidHeal(c, o *combatant, power int64, skill int) {
	if c == nil || !c.present() || !o.present() || c.disabled() || c.has("silence") || e.used[c.id] || c.ReadyAt > e.at {
		return
	}
	e.applyRaidHeal(c, o, power, skill)
}
func (e *encounter) applyRaidHeal(c, o *combatant, power int64, skill int) {
	n := min(power, o.MaxHP-o.HP)
	if n <= 0 {
		return
	}
	o.HP += n
	c.ReadyAt = e.at + 2000
	e.log("raid_heal", c, o, int64(skill))
}
func (e *encounter) raidHit(o, c *combatant, dealt int64) {
	g := e.world.Guards[-o.id]
	boss := e.world.Guards[bossSlot(g.Raid.Boss)]
	if boss == nil || !boss.Unit.Actor.Alive {
		return
	}
	boss.Raid.Engaged = true
	if g == boss && c.id > 0 {
		if g.Raid.Damage == nil {
			g.Raid.Damage = map[int64]int64{}
		}
		g.Raid.Damage[c.id] += dealt
	}
	for _, id := range boss.Roam.Children {
		if m := e.byID[-id]; m != nil && m.present() && !m.recent(e.at, 5000) {
			m.Aggressor = c.id
			m.HitAt = e.at
		}
	}
	if o.HP <= 0 {
		return
	}
	switch g.Post.Template {
	case 12001, 12002:
		if e.world.wildRoll() >= .05 {
			return
		}
		var nurses []*combatant
		for _, id := range boss.Roam.Children {
			if m := e.byID[-id]; m != nil && m.present() && e.world.Guards[id].Post.Template == 12003 && !m.disabled() {
				nurses = append(nurses, m)
			}
		}
		if len(nurses) > 0 {
			skill := 4020
			if g.Post.Template == 12002 {
				skill = 4024
			}
			e.raidHeal(nurses[int(e.world.wildRoll()*float64(len(nurses)))], o, 10845, skill)
		}
	case 12169:
		if o.HP*2 < o.MaxHP && !g.Raid.Lair {
			if pos, ok := e.regionalFloor(e.regions.boss.lair); ok {
				e.relocate(o, pos, "orfen_lair", 0)
				g.Raid.Lair = true
			}
		} else if d := distance(o.Actor.Position, c.Actor.Position); d > 300 && d <= 1000 && e.world.wildRoll() < .1 && c.Wyvern == nil {
			e.relocate(c, o.Actor.Position, "orfen_pull", 4064)
			e.raidControl(o, c, Skill{ID: 4064, Effect: "paralyze", Power: 30})
		}
	case 12173:
		if o.HP*2 < o.MaxHP {
			e.raidHeal(o, o, 5600, 4516)
		}
	}
}
func (e *encounter) raidControl(c, o *combatant, s Skill) {
	if o.has(s.Effect) || e.world.wildRoll()*100 >= float64(s.Power) {
		return
	}
	o.Effects = append(o.Effects, Status{Source: c.id, Skill: s, Until: e.at + max(3000, s.Duration)})
	if s.Effect == "paralyze" {
		o.Casting = nil
		e.used[o.id] = true
	}
	e.log("raid_control", c, o, int64(s.ID))
}
func (e *encounter) epicHome(c *combatant, g *Guard) {
	b := e.regions.boss
	r := g.Raid
	switch r.Boss {
	case 12001:
		if e.at < r.Check {
			return
		}
		r.Check = e.at + 120000
		if distance(c.Actor.Position, g.Post.Spawn) > 10000 {
			e.relocate(c, g.Post.Spawn, "queen_home", 0)
		}
	case 12169:
		v := c.Actor.Position
		outside := b.zone != nil && (!b.zone.inside(v) || v.Z < -5796 || v.Z > -3796)
		if r.Lair && float64(c.HP) > .95*float64(c.MaxHP) || !r.Lair && outside {
			places := b.sites[r.Boss]
			if pos, ok := e.regionalFloor(places[int(e.world.wildRoll()*float64(len(places)))]); ok {
				e.relocate(c, pos, "orfen_return", 0)
				r.Lair = false
			}
		} else if r.Lair && outside && distance(v, b.lair) > 64 {
			if pos, ok := e.regionalFloor(b.lair); ok {
				e.relocate(c, pos, "orfen_lair", 0)
			}
		}
	default:
		return
	}
	for _, id := range g.Roam.Children {
		m := e.byID[-id]
		if m == nil || !m.present() {
			continue
		}
		x := e.world.Guards[id]
		d := distance(m.Actor.Position, c.Actor.Position)
		if x.Post.Template == 12005 && d > 10000 || x.Post.Template == 12171 && d > 3000 && !b.packs[r.Boss][x.Raid.Pack].Ambient {
			e.relocate(m, c.Actor.Position, "escort_return", 0)
		}
	}
}

func (e *encounter) raidActions() {
	for _, c := range e.all {
		if c.id >= 0 || !c.present() {
			continue
		}
		g := e.world.Guards[-c.id]
		if g.Raid == nil {
			continue
		}
		if g.Roam.Leader == 0 {
			e.epicHome(c, g)
		}
		if e.used[c.id] || c.disabled() || c.has("silence") || c.ReadyAt > e.at || c.Casting != nil || g.Raid.Next > e.at {
			continue
		}
		boss := e.byID[-bossSlot(g.Raid.Boss)]
		if boss == nil || !boss.present() {
			continue
		}
		if g.Post.Template == 12173 && boss.HP*2 < boss.MaxHP && distance(c.Actor.Position, boss.Actor.Position) <= 1000 && e.world.wildRoll() < .9 {
			e.raidHeal(c, boss, 5600, 4516)
			continue
		}
		o := e.bossTarget(c, g)
		if o == nil {
			continue
		}
		for _, s := range e.regions.boss.skills[int(g.Post.Template)] {
			target := o
			switch s.Kind {
			case "heal":
				if g.Raid.Boss == 12001 || g.Raid.Boss == 12169 || boss.HP*4 >= boss.MaxHP*3 {
					continue
				}
				s.Kind = "raid_heal"
				target = boss
			case "control":
				s.Kind = "raid_control"
			}
			if s.Range <= 0 {
				s.Range = max(100, c.Reach)
			}
			if s.Power > 0 && e.begin(c, target, s) {
				g.Raid.Next = e.at + max(5000, s.ReuseMS+s.CastMS)
				break
			}
		}
	}
}

// Raid curse is tied to ordinary bosses only. Grand bosses use their own cap.
func (e *encounter) raidBlocked(c, o *combatant, spell bool) bool {
	if c.id <= 0 || o.id >= 0 || e.regions == nil {
		return false
	}
	g := e.world.Guards[-o.id]
	if g == nil || g.Raid == nil || g.Roam.Leader != 0 || c.member.Level <= o.NPCLevel+8 {
		return false
	}
	if _, grand := e.regions.boss.hours[g.Raid.Boss]; grand {
		return false
	}
	s := Skill{ID: 4515, Effect: "paralyze", Duration: 120000}
	if spell {
		s = Skill{ID: 4215, Effect: "silence", Duration: 3600000}
	}
	if !c.has(s.Effect) {
		c.Effects = append(c.Effects, Status{Skill: s, Until: e.at + s.Duration, Source: o.id})
	}
	e.events = append(e.events, CombatEvent{"raid_curse", o.id, c.id, int64(s.ID)})
	e.used[c.id] = true
	return true
}
