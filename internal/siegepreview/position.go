package siegepreview

import "math"

type Footwork struct {
	KiteAfter              int64
	Retreat                *Point
	Threat                 int64
	FlankUntil, FlankAfter int64
	FlankTarget            int64
}

func planar(a, b Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
func segmentDistance(a, b, p Point) float64 {
	x, y := b.X-a.X, b.Y-a.Y
	if x == 0 && y == 0 {
		return planar(a, p)
	}
	t := min(1, max(0, ((p.X-a.X)*x+(p.Y-a.Y)*y)/(x*x+y*y)))
	return math.Hypot(a.X+t*x-p.X, a.Y+t*y-p.Y)
}
func offset(p Point, r, theta float64) Point {
	p.X += r * math.Cos(theta)
	p.Y += r * math.Sin(theta)
	return p
}
func (e *encounter) waypoint(c *combatant, p Point) (Point, bool) {
	from := c.Actor.Position
	q, ok := e.geo.Floor(from, p)
	return q, ok && e.world.Layout.onField(q) && e.geo.Straight(from, q) && (c.side != "attacker" || !e.world.Layout.Inside(q) || e.world.breached())
}
func (e *encounter) kite(c *combatant) bool {
	if c.role() != "archer" || c.Weapon.Kind != "Weapon.Bow" {
		return false
	}
	from := c.Actor.Position
	if c.Retreat != nil {
		o := e.byID[c.Threat]
		dest := *c.Retreat
		c.Retreat = nil
		if o != nil && o.present() && c.enemy(o) && planar(from, dest) > 2 && planar(dest, o.Actor.Position) > planar(from, o.Actor.Position) {
			if _, ok := e.waypoint(c, dest); ok && e.move(c, dest, "kite") {
				c.Retreat = &dest
				return true
			}
		}
	}
	if e.at < c.KiteAfter {
		return false
	}
	var pressure *combatant
	anchor := e.byID[e.world.Squads[c.clan].Clan.Leader]
	if anchor == c || anchor != nil && !anchor.present() {
		anchor = nil
	}
	nearest := math.Inf(1)
	for _, o := range e.nearby(from, 450) {
		if !o.present() {
			continue
		}

		if !c.enemy(o) || o.protected() || o.caster() || o.role() == "archer" || o.id > 0 && (o.Focus != c.id || o.FocusUntil < e.at) {
			continue
		}
		d := planar(from, o.Actor.Position)
		if d <= 450 && d < nearest && e.geo.Visible(from, o.Actor.Position) {
			pressure = o
			nearest = d
		}
	}
	if pressure == nil {
		return false
	}
	c.KiteAfter = e.at + 3500
	best, ok := e.retreatPoint(c, pressure, anchor, 500)
	if !ok || !e.move(c, best, "kite") {
		return false
	}
	c.Threat = pressure.id
	c.Retreat = &best
	return true
}
func (e *encounter) retreatPoint(c, pressure, anchor *combatant, length float64) (Point, bool) {
	from, p := c.Actor.Position, pressure.Actor.Position
	nearest := planar(from, p)
	dir := math.Atan2(from.Y-p.Y, from.X-p.X)
	var best Point
	least := math.MaxInt
	for _, degrees := range []float64{0, -30, 30, -60, 60, -90, 90, -120, 120} {
		to, ok := e.waypoint(c, offset(from, length, dir+degrees*math.Pi/180))
		if !ok || anchor != nil && planar(to, anchor.Actor.Position) > 900 || planar(to, p) <= nearest || segmentDistance(from, to, p) < nearest-64 {
			continue
		}
		approaches := 0
		for _, o := range e.all {
			if o == pressure || !o.present() || !c.enemy(o) || math.Abs(o.Actor.Position.Z-from.Z) > 512 {
				continue
			}
			hazard := o.Actor.Position
			radius := max(40, min(450, o.Reach))
			start, end := planar(from, hazard), planar(to, hazard)
			gap := segmentDistance(from, to, hazard)
			if end <= radius || start > radius && gap <= radius || start > radius+120 && gap <= radius+120 {
				approaches = math.MaxInt
				break
			}
			if end+120 < start {
				approaches++
			}
		}
		if approaches < least {
			least = approaches
			best = to
		}
		if least == 0 {
			break
		}
	}
	return best, least != math.MaxInt
}

// Follow the flank_assist intent around an occupied foe. Step along the
// shorter arc first. Bound the chase when the opponent keeps turning.
func (e *encounter) flank(c *combatant) bool {
	if c.role() != "dagger" || c.Weapon.Kind != "Weapon.Knife" || c.FlankAfter > e.at {
		return false
	}
	var back Skill
	for _, s := range c.Skills {
		if s.ID == 30 {
			back = s
			break
		}
	}
	if back.ID == 0 || !c.ready(back, e.at, 0) {
		return false
	}
	o := e.target(c)
	if o == nil || !o.Oriented || o.Focus == 0 || o.FocusUntil < e.at || o.Focus == c.id || o.protected() || !c.ready(back, e.at, reserve(c.role(), o.id > 0)) {
		return false
	}
	from, p := c.Actor.Position, o.Actor.Position
	d := planar(from, p)
	if d > 250 || angle(c, o) > 120 {
		return false
	}
	if c.FlankTarget != o.id || c.FlankUntil == 0 {
		c.FlankTarget = o.id
		c.FlankUntil = e.at + 3000
	}
	if e.at >= c.FlankUntil {
		c.FlankAfter = e.at + 3500
		c.FlankUntil = 0
		return false
	}
	dir := math.Atan2(from.Y-p.Y, from.X-p.X)
	delta := math.Remainder(o.Heading+math.Pi-dir, 2*math.Pi)
	for _, side := range []float64{1, -1} {
		step := math.Copysign(min(math.Abs(delta), math.Pi/3), delta) * side
		dest, ok := e.waypoint(c, offset(p, min(back.Range*.9, 36), dir+step))
		if ok && e.geo.Visible(dest, p) && e.move(c, dest, "flank") {
			return true
		}
	}
	return false
}
func (e *encounter) reposition() {
	for _, c := range e.all {
		if c.id <= 0 || !c.present() || e.used[c.id] || c.Actor.Busy || c.Actor.CastingSeal != 0 || c.rooted() || c.disabled() || c.Casting != nil || c.Raising != 0 {
			continue
		}
		if !e.kite(c) {
			e.flank(c)
		}
	}
}
