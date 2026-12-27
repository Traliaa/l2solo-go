package population

import "math"

type SiegePoint struct{ X, Y, Z float64 }

func (p SiegePoint) distance(q SiegePoint) float64 {
	return math.Hypot(math.Hypot(p.X-q.X, p.Y-q.Y), p.Z-q.Z)
}

// SiegeTerrain resolves walkable floor, barrier checks and pathfinding against
// the current map. A path is a request, never permission to teleport.
type SiegeTerrain interface {
	Floor(SiegePoint, SiegePoint) (SiegePoint, bool)
	Straight(SiegePoint, SiegePoint) bool
	Visible(SiegePoint, SiegePoint) bool
	Next(SiegePoint, SiegePoint, int) (SiegePoint, bool)
}
type AssaultRoute struct {
	Door            int64
	Outside, Inside SiegePoint
	Deploy, Bridge  *SiegePoint
	Heading         float64 // radians
	Golem           bool
	Towers          []int64
	Steps           []AssaultStep
	Firing          []SiegePoint
}
type AssaultStep struct {
	Phase            string // courtyard, tower, inner, seal_hall or seal
	Target, Artifact int64
	Anchor           SiegePoint
	Golem            bool
	Guards           []int64 // live threats in priority order
}

func (b *SiegeBattle) opened() *AssaultRoute {
	for i, r := range b.Approaches {
		if b.Doors[r.Door].Open {
			return &b.Approaches[i]
		}
	}
	if len(b.Approaches) > 0 && b.breached("outer") {
		return &b.Approaches[0]
	}
	return nil
}

// ChooseApproach compares travel, line-of-sight guard pressure and breach time.
// Ties keep profile order. The main entrance also has a golem variant.
func (b *SiegeBattle) ChooseApproach(camp SiegePoint, guards []SiegePoint, geo SiegeTerrain, melee int, engine bool) (AssaultRoute, bool) {
	if r := b.opened(); r != nil {
		return *r, true
	}
	var best AssaultRoute
	cost := math.Inf(1)
	for i := 0; i <= len(b.Approaches) && len(b.Approaches) > 0; i++ {
		r := b.Approaches[i%len(b.Approaches)]
		if i == len(b.Approaches) {
			r.Golem = true
		}
		d, ok := b.Doors[r.Door]
		if !ok || d.Invulnerable || d.HP <= 0 || r.Golem && !engine || !r.Golem && melee <= 0 {
			continue
		}
		seconds := camp.distance(r.Outside) / 120
		for _, g := range guards {
			if g.distance(r.Outside) < 900 && geo.Visible(g, r.Outside) {
				seconds += 3
			}
		}
		if r.Golem {
			seconds += 300 + float64(d.HP)/3000
		} else {
			seconds += float64(d.HP) / (65 * float64(melee))
		}
		if seconds < cost {
			best = r
			cost = seconds
		}
	}
	return best, cost < math.Inf(1)
}

func lane(geo SiegeTerrain, anchor SiegePoint, angle float64, index int, exit *SiegePoint) SiegePoint {
	if index <= 0 {
		return anchor
	}
	side := (index + 1) / 2
	if index%2 == 1 {
		side = -side
	}
	for _, w := range []int{36, 18} {
		p := anchor
		p.X -= float64(w*side) * math.Sin(angle)
		p.Y += float64(w*side) * math.Cos(angle)
		floor, ok := geo.Floor(anchor, p)
		if ok && math.Abs(floor.Z-anchor.Z) <= 32 && (exit == nil || geo.Straight(floor, *exit)) {
			return floor
		}
	}
	return anchor
}
func (r AssaultRoute) crossing(geo SiegeTerrain, index int, actor AssaultActor) SiegePoint {
	inside := lane(geo, r.Inside, r.Heading, index, nil)
	outside := lane(geo, r.Outside, r.Heading, index, &inside)
	if outside == r.Outside && inside != r.Inside && !geo.Straight(outside, inside) {
		inside = r.Inside
	}
	if actor.Position.distance(outside) <= 170 || actor.Last != nil && actor.Last.distance(inside) <= 12 {
		return inside
	}
	return outside
}

func (b *SiegeBattle) objective(r AssaultRoute, clan, casting int64) AssaultStep {
	if b.opened() == nil {
		return AssaultStep{Phase: "outer", Target: r.Door, Anchor: r.Outside, Golem: r.Golem}
	}
	if casting != 0 {
		for _, s := range r.Steps {
			if s.Phase == "seal" && s.Artifact == casting {
				return s
			}
		}
	}
	for _, s := range r.Steps {
		if s.Artifact != 0 && b.Seals[s.Artifact] == clan {
			continue
		}
		if s.Phase == "seal_hall" || s.Phase == "seal" {
			for _, id := range r.Towers {
				if t := b.Towers[id]; t.HP > 0 {
					return AssaultStep{Phase: "crystal", Target: id, Anchor: t.Position, Artifact: s.Artifact}
				}
			}
		}
		switch s.Phase {
		case "tower", "outer_tower", "inner_tower":
			if b.Towers[s.Target].HP > 0 {
				return s
			}
		case "inner":
			if d, ok := b.Doors[s.Target]; ok && d.HP > 0 && !d.Open {
				return s
			}
		case "seal":
			if len(s.Guards) > 0 {
				s.Phase = "clear_seal_room"
				s.Target = s.Guards[0]
			} else {
				s.Target = s.Artifact
			}
			return s
		default:
			if len(s.Guards) > 0 && (s.Phase != "seal_hall" || len(s.Guards) > 2) {
				s.Target = s.Guards[0]
				return s
			}
		}
	}
	return AssaultStep{}
}
