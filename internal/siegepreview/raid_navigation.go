package siegepreview

import "math"

// QuestNavigator is implemented by the multilayer CT0 terrain.
type QuestNavigator interface {
	QuestRoute(from, to Point, radius float64) []Point
}

type questLeg struct {
	From, To Point
	Radius   float64
}

// Keep the next turns in the world snapshot. Paths are immutable and can
// share storage between members leaving the same point on the same tick.
type QuestPath struct {
	Goal       Point
	Radius     float64
	Via, Steps []Point
	Retry      int64
	Town       bool  `json:",omitempty"`
	Leading    bool  `json:",omitempty"`
	WaitSince  int64 `json:",omitempty"`
}

var (
	towerLower  = Point{X: 110828, Y: 15934, Z: -4376}
	towerMiddle = Point{X: 114048, Y: 20048, Z: 928}
	towerUpper  = Point{X: 118600, Y: 16724, Z: 5984}
	forgeMouth  = Point{X: 169178, Y: -116244, Z: -2421}
	ketra       = Point{X: 146954, Y: -67390, Z: -3660}
)

func tower(p Point) bool { return p.X > 107000 && p.X < 121500 && p.Y > 9000 && p.Y < 23000 }

func questVia(a, b Point) []Point {
	var via []Point
	if tower(b) && b.Z > 2000 {
		if !tower(a) || a.Z < -3800 && planar(a, towerLower) > 3000 {
			via = append(via, towerLower)
		}
		if !tower(a) || a.Z < 800 {
			via = append(via, towerMiddle)
		}
		if b.Z > 9000 && (!tower(a) || a.Z < 5500) {
			via = append(via, towerUpper)
		}
	}
	if b == highEpics[12899].gate && a.X < 168000 {
		via = append(via, forgeMouth)
	}
	if b == accessStops[8271] && a.Y < -105000 {
		if a.X > 172000 {
			via = append(via, forgeMouth)
		}
		via = append(via, ketra)
	}
	return via
}

func (e *encounter) questNear(c *combatant, pos Point, radius float64) bool {
	a := c.Actor.Position
	if distance(a, pos) > radius || math.Abs(a.Z-pos.Z) > 64 || !e.geo.Sight(a, pos, 0) {
		return false
	}
	if c.Bag != nil {
		c.Bag.Route = nil
	}
	return true
}

func (e *encounter) questWalk(c *combatant, to Point, radius float64, action string) bool {
	nav, ok := e.geo.(QuestNavigator)
	if !ok {
		return e.move(c, to, action)
	}
	if c.rooted() {
		return false
	}
	if c.Wyvern != nil {
		return e.move(c, to, action)
	}
	if c.Bag == nil {
		c.Bag = &RaidBag{}
	}
	a := c.Actor.Position
	p := c.Bag.Route
	if p == nil || p.Goal != to || p.Radius != radius {
		p = &QuestPath{Goal: to, Radius: radius, Via: questVia(a, to)}
		c.Bag.Route = p
	}
	p.Town = action == "gatekeeper_walk" || action == "ivory_gate"
	if p.Retry > e.at {
		return false
	}

	for len(p.Via) > 0 {
		goal, r := p.Via[0], 96.
		if distance(a, goal) > r || math.Abs(a.Z-goal.Z) > 64 || !e.geo.Sight(a, goal, 0) {
			break
		}
		p.Via = p.Via[1:]
		p.Steps = nil
		p.WaitSince = 0
	}
	if len(p.Steps) == 0 {
		if !e.planMarch(nav, p.leg(a), p) {
			return p.WaitSince != 0
		}
	}
	_, speed := c.rideStats(c.member.Level)
	speed = e.marchSpeed(c, p, speed*c.factor("slow"))
	if speed <= 0 {
		return true
	}
	budget := speed * float64(e.elapsed) / 1000
	pos := a
	for len(p.Steps) > 0 && budget > 0 {
		end := p.Steps[0]
		d := planar(pos, end)
		next, valid := e.geo.Floor(pos, end)
		if !valid {
			p.Steps = nil
			break
		}
		if d > budget {
			if pos != a {
				break
			}
			// Recheck both halves after rounding to the movement grid.
			for length := budget; length >= 1; length -= 8 {
				k := length / d
				q, ok := e.geo.Floor(pos, Point{X: pos.X + k*(end.X-pos.X), Y: pos.Y + k*(end.Y-pos.Y), Z: pos.Z + k*(end.Z-pos.Z)})
				if ok && q != pos && e.geo.Straight(q, end) {
					pos = q
					break
				}
			}
			break
		}
		pos = next
		budget -= d
		p.Steps = p.Steps[1:]
	}
	if pos == a {
		p.Steps = nil
		p.Retry = e.at + 1000
		return false
	}
	e.march.stats.Moving++
	c.face(pos)
	c.Actor.Position = pos
	if c.riding() {
		c.Companion.Position = pos
	}
	c.Actor.Last = nil
	e.log(action, c, c, 0)
	return true
}

// C4 gatekeepers 8275 and 7080 offer direct dungeon landings in addition
// to the town network. Reserve the fare before walking to the gate.
func (e *encounter) questTravel(c *combatant, to Point, keep int64, radius float64, action string) bool {
	if _, ok := e.geo.(QuestNavigator); !ok {
		return e.travel(c, to, keep) || e.move(c, to, action)
	}
	a := c.Actor.Position
	ivory := Point{X: 85336, Y: 16194, Z: -3672}
	if planar(a, ivory) < 1200 && !c.rooted() && !c.riding() {
		upstairs := planar(to, accessStops[7720]) < 500 && math.Abs(to.Z+1776) < 64
		if upstairs && a.Z < -3500 || !upstairs && math.Abs(a.Z+1776) < 64 {
			dest := Point{X: 85399, Y: 16197, Z: -1776}
			if !upstairs {
				ivory.Z = -1768
				dest.Z = -3679
			}
			if !e.questNear(c, ivory, 120) {
				return e.questWalk(c, ivory, 96, "ivory_gate")
			}
			pos, valid := e.regionalFloor(dest)
			if !valid {
				return false
			}
			e.relocate(c, pos, "ivory_floor", 0)
			return true
		}
	}
	if tower(to) && tower(a) {
		if e.towerTransfer(c, to) {
			return true
		}
		return e.questWalk(c, to, radius, action)
	}
	if q := c.PetPlan; q != nil && q.Karma <= 0 && q.Reserve >= 0 && q.Adena >= q.Reserve && !c.rooted() && !c.riding() {
		for _, v := range []struct {
			fee           int64
			gate, landing Point
		}{
			{840, Point{X: 146737, Y: 25807, Z: -2008}, Point{X: 167285, Y: 37109, Z: -4008}},
			{4400, Point{X: 82992, Y: 53171, Z: -1496}, Point{X: 85348, Y: 16142, Z: -3699}},
			{2300, Point{X: 147966, Y: -55228, Z: -2728}, forgeMouth},
			{6400, Point{X: 83396, Y: 147904, Z: -3400}, Point{X: 122881, Y: 110792, Z: -3722}},
		} {
			if q.Adena-q.Reserve-keep < v.fee || planar(a, v.gate) > 10000 || planar(to, v.landing) > 26000 || planar(a, to) <= planar(v.landing, to) {
				continue
			}
			pos, valid := e.regionalFloor(v.landing)
			if !valid {
				continue
			}
			if !e.questNear(c, v.gate, 120) {
				return e.questWalk(c, v.gate, 96, "gatekeeper_walk")
			}
			q.Adena -= v.fee
			e.relocate(c, pos, "quest_gate", v.fee)
			return true
		}
	}
	if planar(a, to) > 35000 && to != highEpics[12899].gate && !(to == accessStops[8271] && a.Y < -105000) && e.travel(c, to, keep) {
		return true
	}
	return e.questWalk(c, to, radius, action)
}

func (e *encounter) towerTransfer(c *combatant, to Point) bool {
	if c.Bag == nil || c.rooted() || c.riding() {
		return false
	}
	a := c.Actor.Position
	for _, src := range []Point{towerLower, towerMiddle, towerUpper} {
		if distance(a, src) > 120 || math.Abs(a.Z-src.Z) > 64 || !e.geo.Sight(a, src, 0) {
			continue
		}
		for _, v := range []struct {
			item int
			pos  Point
		}{
			{4403, Point{X: 118558, Y: 16659, Z: 5987}},
			{4402, Point{X: 114097, Y: 19935, Z: 935}},
			{4401, Point{X: 110930, Y: 15963, Z: -4378}},
		} {
			if c.Bag.Items[v.item] <= 0 || math.Abs(v.pos.Z-to.Z) >= math.Abs(a.Z-to.Z) {
				continue
			}
			if pos, ok := e.regionalFloor(v.pos); ok {
				c.Bag.Route = nil
				c.Bag.Items[v.item]--
				e.relocate(c, pos, "tower_vortex", int64(v.item))
				return true
			}
		}
	}
	return false
}

// A Floating Stone pays for the Hall of Flames only. The channel waits at
// each fire gate and enters the arena together at the Heart of Volcano.
func (e *encounter) forgePassage(clan int64, p *RaidPlan, boss *combatant, h highEpic) bool {
	if boss == nil || !boss.present() || e.at >= p.PassageUntil || p.Passage < 0 || p.Passage > 2 {
		p.Stage = "failed"
		p.Review.Reason = "forge_passage_failed"
		return true
	}
	zone := &e.world.Guards[-boss.id].Raid.Zone
	if zone.Clan != clan {
		p.Stage = "failed"
		p.Review.Reason = "raid_taken"
		return true
	}
	stops := []struct {
		id  int
		pos Point
	}{
		{8384, Point{X: 191296, Y: -115472, Z: -1584}},
		{8686, Point{X: 189584, Y: -108768, Z: -1008}},
		{8385, Point{X: 189862, Y: -105154, Z: -768}},
	}
	if p.Passage == 1 && p.ForgeGate == 0 {
		nav, ok := e.geo.(QuestNavigator)
		leader := e.byID[p.Channel.Leader]
		if !ok || leader == nil {
			return true
		}
		best := 0
		shortest := math.Inf(1)
		for _, gate := range []struct {
			id  int
			pos Point
		}{stops[1], {8687, Point{X: 191456, Y: -108448, Z: -1016}}} {
			from := leader.Actor.Position
			length := 0.
			for _, to := range []Point{gate.pos, stops[2].pos} {
				r := float64(32)
				if to == stops[2].pos {
					r = 120
				}
				// Only the zone owner compares the two corridors, once per
				// admission. Keep these four probes separate from the march queue.
				var path []Point
				if async, yes := nav.(asyncNavigator); yes {
					var state RouteState
					path, state = async.PollRoute(from, to, r, ForgeRoute)
					if state == RouteSubmitted {
						e.march.stats.ForgeSearches++
					}
					if state != RouteReady && state != RouteClosed {
						for _, id := range p.Members {
							e.used[id] = true
						}
						return true
					}
				} else {
					e.march.stats.ForgeSearches++
					path = nav.QuestRoute(from, to, r)
				}
				if len(path) > 0 {
					e.march.remember(questLeg{from, to, r}, path)
				}
				if len(path) == 0 {
					length = math.Inf(1)
					break
				}
				for _, point := range path {
					length += distance(from, point)
					from = point
				}
			}
			if length < shortest {
				shortest = length
				best = gate.id
			}
		}
		p.ForgeGate = best
		if p.ForgeGate == 0 {
			p.Review.Reason = "forge_path"
			p.Stage = "failed"
			return true
		}
	}
	if p.Passage == 1 && p.ForgeGate == 8687 {
		stops[1].id = 8687
		stops[1].pos = Point{X: 191456, Y: -108448, Z: -1016}
	}
	stop := stops[p.Passage]
	ready := true
	for _, id := range p.Members {
		c := e.byID[id]
		if c == nil || c.raid != p || !c.present() || c.disabled() || c.Actor.Busy || e.used[id] {
			ready = false
			continue
		}
		e.used[id] = true
		reach := float64(32)
		if stop.id == 8385 {
			reach = 120
		}
		if !e.questNear(c, stop.pos, reach) {
			ready = false
			if !e.questWalk(c, stop.pos, reach, "forge_march") {
				p.Review.Reason = "forge_path"
			}
		}
	}
	if !ready {
		return true
	}
	p.Review.Reason = ""
	if p.Passage < 2 {
		p.Passage++
		e.events = append(e.events, CombatEvent{"forge_gate", clan, int64(stop.id), int64(p.Passage)})
		return true
	}
	dest, ok := e.regionalFloor(Point{X: 204328, Y: -111874, Z: 70})
	if !ok {
		p.Review.Reason = "forge_landing"
		return true
	}
	for _, id := range p.Members {
		e.relocate(e.byID[id], dest, "heart_of_volcano", 8385)
	}
	p.Stage = "awakening"
	p.Next = e.at + h.wait
	zone.Until = p.Next + 15000
	return true
}
