package siegepreview

import "math"

func (e *encounter) wildTarget(c *combatant) *combatant {
	g := e.world.Guards[-c.id]
	if g.Raid != nil {
		return e.bossTarget(c, g)
	}
	if g.Roam == nil || c.disabled() {
		return nil
	}
	b := e.regions.profiles[int(g.Post.Template)]
	var target *combatant
	nearest := math.Inf(1)
	radius := b.radius
	if c.recent(e.at, 10000) || c.Focus != 0 && c.FocusUntil >= e.at {
		radius = max(radius, c.Reach, planar(c.Actor.Position, g.Post.Spawn)+1200)
	}
	for _, o := range e.nearby(c.Actor.Position, radius) {
		// encounter appends the NPC roster after all players.
		if o.id < 0 {
			break
		}
		if !o.present() || o.protected() {
			continue
		}
		a, p := c.Actor.Position, o.Actor.Position
		d := planar(a, p)
		provoked := c.Aggressor == o.id && c.recent(e.at, 10000) || c.Focus == o.id && c.FocusUntil >= e.at
		if provoked {
			if distance(g.Post.Spawn, p) > 1200 && distance(a, p) > c.Reach {
				continue
			}
		} else if !b.hostile || e.at < g.Roam.Grace || d > b.radius || math.Abs(a.Z-p.Z) > 400 || o.has("silent_move") {
			continue
		}
		if !e.visible(c, o) {
			continue
		}
		if provoked {
			return o
		}
		if d < nearest {
			nearest, target = d, o
		}
	}
	return target
}

func (e *encounter) alert(victim, attacker *combatant) {
	if attacker.id <= 0 {
		return
	}
	g := e.world.Guards[-victim.id]
	b := e.regions.profiles[int(g.Post.Template)]
	if b.clan == "" || b.help <= 0 {
		return
	}
	for _, c := range e.nearby(victim.Actor.Position, b.help) {
		if c == victim || c.side != "wild" || !c.present() || c.recent(e.at, 10000) || c.Focus != 0 && c.FocusUntil >= e.at {
			continue
		}
		ally := e.world.Guards[-c.id]
		if e.regions.profiles[int(ally.Post.Template)].clan != b.clan {
			continue
		}
		a, p := victim.Actor.Position, c.Actor.Position
		if planar(a, p) > b.help || math.Abs(a.Z-p.Z) > 600 || !e.visible(victim, c) {
			continue
		}
		c.Focus, c.FocusUntil = attacker.id, e.at+10000
		e.events = append(e.events, CombatEvent{"clan_assist", c.id, attacker.id, victim.id})
	}
}

func cross2(a, b, c Point) float64 { return (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X) }
func (p *polygon) crosses(a, b Point) bool {
	for i, v := range p.vertices {
		u := p.vertices[(i+1)%len(p.vertices)]
		x, y := Point{X: v.LocX, Y: v.LocY}, Point{X: u.LocX, Y: u.LocY}
		if cross2(a, b, x)*cross2(a, b, y) < 0 && cross2(x, y, a)*cross2(x, y, b) < 0 {
			return true
		}
	}
	return false
}
func limitWalk(a, b Point, d float64) Point {
	if n := planar(a, b); n > d {
		return lerpAir(a, b, d/n)
	}
	return b
}

func (e *encounter) destination(g *Guard) (Point, bool) {
	p := e.regions.rules[g.Post.Slot].area
	a, home := g.Unit.Actor.Position, g.Post.Spawn
	away := p == nil && planar(a, home) > 400 || p != nil && !p.inside(a)
	if away {
		return limitWalk(a, home, 400), true
	}
	w := e.world

	if p == nil {
		home.X += math.Floor(w.wildRoll()*400) - 200
		home.Y += math.Floor(w.wildRoll()*400) - 200
		return limitWalk(a, home, 400), true
	}
	for range 8 {
		b := p.draw(w)
		if !p.inside(b) {
			continue
		}
		b.Z = a.Z
		to := limitWalk(a, b, 200)
		if p.inside(to) && !p.crosses(a, to) {
			return to, true
		}
	}
	return Point{}, false
}

// Reservoir sampling keeps the last sector as likely as the first under load.
func (e *encounter) wander() {
	var moving, requests []*combatant
	rolled := 0
	for _, c := range e.all {
		if c.side != "wild" || !c.present() {
			continue
		}
		g := e.world.Guards[-c.id]
		r := g.Roam
		if r == nil || r.Leader != 0 {
			continue
		}
		if e.used[c.id] || c.Focus != 0 && c.FocusUntil >= e.at || c.recent(e.at, 10000) || c.disabled() || c.rooted() {
			r.Destination = nil
			continue
		}
		if e.regions.profiles[int(g.Post.Template)].walk <= 0 {
			continue
		}
		if r.Destination != nil {
			moving = append(moving, c)
			continue
		}
		if e.at < r.Think {
			continue
		}
		r.Think = e.at + 1000
		area := e.regions.rules[g.Post.Slot].area
		a := c.Actor.Position
		away := area == nil && planar(a, g.Post.Spawn) > 400 || area != nil && !area.inside(a)
		if !away && e.world.wildRoll() >= 1./30 {
			continue
		}
		rolled++
		if len(requests) < 32 {
			requests = append(requests, c)
		} else if n := int(e.world.wildRoll() * float64(rolled)); n < 32 {
			requests[n] = c
		}
	}
	for _, c := range requests {
		if len(moving) >= 128 {
			break
		}
		g := e.world.Guards[-c.id]
		pos, ok := e.destination(g)
		if !ok {
			continue
		}
		if floor, ok := airGround(e.geo, pos); ok {
			pos = floor
		}
		dest, ok := e.geo.Floor(c.Actor.Position, pos)
		if !ok || !e.allowed(dest) {
			continue
		}
		g.Roam.Destination = &dest
		moving = append(moving, c)
	}
	for _, c := range moving {
		g := e.world.Guards[-c.id]
		r := g.Roam
		speed := e.regions.profiles[int(g.Post.Template)].walk
		p := c.Actor.Position
		to := *r.Destination
		q, ok := advance(e.geo, p, to, speed*float64(e.elapsed)/1000)
		if !ok || !e.allowed(q) {
			r.Destination = nil
			continue
		}
		c.face(q)
		c.Actor.Position = q
		e.log("wander", c, c, 0)
		if distance(q, to) <= 1 {
			r.Destination = nil
		}
	}
}
