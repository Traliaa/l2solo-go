package siegepreview

import (
	"math"
	"slices"
)

// FlightSurface supplies terrain heights independently of walking connectivity.
type FlightSurface interface{ AirGround(Point) (Point, bool) }

func airGround(g Surface, p Point) (Point, bool) {
	if f, ok := g.(FlightSurface); ok {
		return f.AirGround(p)
	}
	return Point{}, false
}
func validAir(p Point) bool {
	return math.Abs(p.X) <= 655360 && math.Abs(p.Y) <= 655360 && math.Abs(p.Z) <= 32767
}

// FlyTo replaces the remaining route with absolute 3D waypoints. Hover at the
// final point unless a descent to the local ground was requested.
func (u *Fighter) FlyTo(path []Point, land bool) bool {
	if !u.Actor.Alive || u.Wyvern == nil || len(path) > 256 {
		return false
	}
	for _, p := range path {
		if !validAir(p) {
			return false
		}
	}
	u.Wyvern.Path = slices.Clone(path)
	u.Wyvern.Land = land
	return true
}
func (e *encounter) flights() {
	for _, c := range e.all {
		w := c.Wyvern
		if w == nil || !c.present() {
			continue
		}
		busy := e.used[c.id]
		e.used[c.id] = true
		if busy || c.Actor.Busy || c.disabled() || c.rooted() || c.Casting != nil || c.Actor.CastingSeal != 0 {
			continue
		}
		from := c.Actor.Position
		var dest Point
		if len(w.Path) > 0 {
			dest = w.Path[0]
		} else if w.Land {
			floor, ok := airGround(e.geo, from)
			if !ok {
				continue
			}
			dest = floor
		} else {
			e.airCombat(c)
			continue
		}
		if !validAir(dest) || !e.world.Layout.onField(dest) {
			continue
		}
		budget := w.Stats.Run * float64(e.elapsed) / 1000
		if budget <= 0 {
			continue
		}
		to := dest
		if d := distance(from, dest); d > budget {
			to = lerpAir(from, dest, budget/d)
		}
		floor, ok := e.airSegment(from, to)
		if !ok {
			e.events = append(e.events, CombatEvent{"flight_blocked", c.id, c.id, 0})
			continue
		}
		w.LastGround = floor
		c.Actor.Position, c.Companion.Position = to, to
		c.Actor.Last = nil
		e.events = append(e.events, CombatEvent{"fly", c.id, c.id, int64(math.Round(to.Z))})
		if to == dest && len(w.Path) > 0 {
			w.Path = w.Path[1:]
		}
		if len(w.Path) == 0 && w.Land && to == floor && c.LandWyvern(floor, e.at) {
			c.landed = true
			e.events = append(e.events, CombatEvent{"land", c.id, c.id, 0})
		}
	}
}
func lerpAir(a, b Point, t float64) Point {
	return Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t, Z: a.Z + (b.Z-a.Z)*t}
}
func (e *encounter) airSegment(from, to Point) (Point, bool) {
	if e.world.Layout.Blocks(&e.world.Battle, from, to, 0) {
		return Point{}, false
	}
	steps := max(1, int(math.Ceil(math.Hypot(from.X-to.X, from.Y-to.Y)/8)))
	var floor Point
	for i := 1; i <= steps; i++ {
		v := lerpAir(from, to, float64(i)/float64(steps))
		var ok bool
		floor, ok = airGround(e.geo, v)
		if !ok || !validAir(floor) || v.Z < floor.Z || !e.world.Layout.onField(floor) {
			return Point{}, false
		}
	}
	return floor, true
}
