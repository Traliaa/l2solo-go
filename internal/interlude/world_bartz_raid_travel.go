package interlude

import (
	"errors"
	"math"
	"os"
	"slices"
	"time"
)

// RaidTransit.watch, restricted to existing open-world CT0 spawns. No
// command channel is created until everyone has actually walked into range.
type bartzTransit struct {
	progress  map[*play]raidWalkProgress
	trace     map[*play][]point
	rerouted  bool
	coalition *raidCoalition
	boss      *npc
	teams     []bartzSeat
	goal      point
	paths     map[*play][]point
	leg       map[*play]point
	until     time.Time
}

func (s bartzSeat) transitTarget(b *npc, claims huntClaims) bool {
	if b.raid.down.Load() || claims[b] != nil {
		return false
	}
	for _, peer := range s.raid.tank.peers {
		if v := peer.view; v != nil && !v.dead && v.assistTarget != nil && v.assistTarget.raid == b.raid {
			return false
		}
	}
	if live, free, _ := s.raid.status(b); !live || !free || s.low+1 < b.data.Level || s.high > b.data.Level+8 {
		return false
	}
	for _, guard := range b.raid.guards {
		if live, free, _ := s.raid.status(guard); live && (!free || claims[guard] != nil || s.high > guard.data.Level+8) {
			return false
		}
	}
	return true
}

// Check the actual rounded coordinates that advance() will visit, and
// split long legs so a slower healer cannot fall a whole route behind.
func (g *Game) raidPath(from, to point) []point {
	geo := g.geo
	path := []point{to}
	if !geo.canMoveToTarget(from, to, geoPolicy{}) {
		if distance2(from, to) > 2400 {
			return nil
		}
		path = geo.huntPath(from, to)
		if !geo.validHuntRoute(from, to, path, 32) {
			return nil
		}
		if g.server.ID == 1 && len(path) > 1 && os.Getenv("L2SOLO_BARTZ_TRAIL") == "1" {
			original := g.raidSteps(from, path)
			if len(original) == 0 {
				return nil
			}
			short := g.bartzTrail(from, path)
			if len(short) < len(path) {
				if steps := g.raidSteps(from, short); len(steps) > 0 && len(steps) < len(original) {
					return steps
				}
			}
			return original
		}
	}
	return g.raidSteps(from, path)
}

func (g *Game) raidSteps(from point, path []point) []point {
	geo := g.geo
	var legs []point
	for _, end := range path {
		if from == end {
			continue
		}
		line := geo.segment(from, end)
		if len(line) == 0 || !geo.huntSegmentOK(line) {
			return nil
		}
		for i, at := range line {
			if g.bartzDamageAt(at) {
				return nil
			}
			if i > 0 && (i%320 == 0 || i == len(line)-1) {
				if !geo.canMoveToTarget(from, at, geoPolicy{}) {
					return nil
				}
				legs = append(legs, at)
				from = at
			}
		}
	}
	return legs
}

func (g *Game) raidApproach(b *npc, goal point) bool {
	visible := func(n *npc) bool {
		to := n.location()
		return distance3(goal, to) <= 900 && absDelta(goal.z, to.z) <= 150 && g.geo.huntSight(goal, to) &&
			g.geo.canMoveToTarget(goal, to, geoPolicy{})
	}
	if g.bartzDamageAt(goal) || !visible(b) {
		return false
	}
	for _, n := range b.raid.guards {
		n.mu.Lock()
		alive := n.hp > 0
		n.mu.Unlock()
		if alive && !visible(n) {
			return false
		}
	}
	return true
}

func (w *worldTrio) planTransit(b *npc, teams []bartzSeat, now time.Time) *bartzTransit {
	return w.planTransitFrom(b, teams, now, nil)
}

// Before buying a teleport, scout from its advertised destination. Once
// there, plan again from the actual CT0 landing of each party member.
func (w *worldTrio) planTransitFrom(b *npc, teams []bartzSeat, now time.Time, landing *point) *bartzTransit {
	start, at := position(teams[0].raid.tank.selected), b.location()
	if landing != nil {
		start = *landing
	}
	angle := math.Atan2(float64(start.y-at.y), float64(start.x-at.x))
	// Scout several approaches around the boss, including side entrances.
options:
	for _, turn := range []float64{0, 30, -30, 60, -60} {
		a := angle + turn*math.Pi/180
		goal := point{at.x + int32(math.Round(420*math.Cos(a))), at.y + int32(math.Round(420*math.Sin(a))), at.z}
		floor, ok := w.g.geo.entrySurface(goal)
		if !ok || absDelta(floor.z, at.z) > 150 {
			continue
		}
		goal.z = floor.z
		if !w.g.raidApproach(b, goal) {
			continue
		}
		paths := map[*play][]point{}
		cache := map[point][]point{}
		for _, team := range teams {
			for _, s := range team.party.members {
				from := position(s.selected)
				if landing != nil {
					from = *landing
				}
				if distance3(from, goal) <= 32 {
					continue
				}
				if cache[from] == nil {
					cache[from] = w.g.raidPath(from, goal)
				}
				if len(cache[from]) == 0 {
					continue options
				}
				paths[s] = cache[from]
			}
		}
		return &bartzTransit{boss: b, teams: teams, goal: goal, paths: paths, leg: map[*play]point{}, until: now.Add(90 * time.Second)}
	}
	return nil
}

func (v *bartzTransit) release(now time.Time, arrived bool) error {
	var err error
	for _, seat := range v.teams {
		p := seat.party
		if p.raid.travel != v {
			continue
		}
		p.raid.travel = nil
		if arrived {
			p.raid.assigned = os.Getenv("L2SOLO_BARTZ_RAID_MODEL") == "1"
			p.raid.travelCheck = now.Add(5 * time.Second)
			continue
		}
		p.raid.travelCheck = now.Add(time.Minute)
		p.raid.retry = p.raid.travelCheck
		for _, s := range p.members {
			to, ok := v.leg[s]
			if path := s.move.path; ok && len(path) > 0 && path[len(path)-1] == to && v.ownsRaidMove(s) && s.worldBot && s.ownsSessionCharacter() &&
				s.closingOn == nil && s.shieldWalk == nil && s.picking == 0 {
				err = errors.Join(err, s.send(s.stopMoving()))
			}
		}
	}
	if !arrived && v.coalition != nil {
		v.coalition.rememberLoss(now)
	}
	return err
}

func (v *bartzTransit) step(w *worldTrio, now time.Time) error {
	if c := v.coalition; c != nil {
		if !c.travelReady(w, now) {
			return v.release(now, false)
		}
		if w.claims[v.boss] == c.seats[0].party && c.seats[0].party.focus == nil {
			delete(w.claims, v.boss)
		}
	}
	if !now.Before(v.until) || distance3(v.goal, v.boss.location()) > 650 {
		return v.release(now, false)
	}
	waiting, arrived := false, true
	var interrupted []*play
	for _, team := range v.teams {
		p, r := team.party, &team.raid
		if p.raid.travel != v || !slices.Contains(w.parties, p) || len(p.members) != 3 || w.massBusy(p) ||
			p.trip != nil || p.focus != nil || p.underAttack() || !team.transitTarget(v.boss, w.claims) {
			return v.release(now, false)
		}
		for _, s := range p.members {
			if s != r.tank && s != r.medic && s != r.damage || !r.member(s) || s.actor.pendingInvite.Load() ||
				s.auto != nil || s.closingOn != nil || s.sitting || s.picking != 0 || s.health < .65*s.base().hp {
				return v.release(now, false)
			}
			if !v.ownsRaidMove(s) {
				return v.release(now, false)
			}
			if len(s.move.path) != 0 || len(s.move.remaining) != 0 || !s.partyReady(now) || s.controlled(now, true) {
				waiting = true
			} else if end, ok := v.leg[s]; ok && position(s.selected) != end {
				if v.rerouted || v.trace == nil || !w.navigatorEnabled() || !slices.Contains(v.trace[s], position(s.selected)) {
					return v.release(now, false)
				}
				interrupted = append(interrupted, s)
			}
			if len(v.paths[s]) > 0 {
				arrived = false
			}
		}
	}
	if v.progress != nil && v.raidWalkExpired(now) {
		return v.release(now, false)
	}
	if waiting {
		return nil
	}
	if len(interrupted) != 0 {
		if !v.replanRaid(w, now, interrupted) {
			return v.release(now, false)
		}
		arrived = false
	}
	if arrived {
		for _, team := range v.teams {
			r, ready := team.party.bartzRaidReady(now)
			if !ready {
				return nil
			}
			r.boss = v.boss
			if distance3(position(r.tank.selected), v.boss.location()) > 700 || r.pick(w.claims, team.party) == nil {
				return v.release(now, false)
			}
		}
		if err := v.release(now, true); err != nil {
			return err
		}
		if v.coalition != nil {
			_, err := w.scheduleCoalition(v.coalition, now)
			return err
		}
		return nil
	}
	if len(v.leg) == 0 {
		if v.checkRaidWalk(w) {
			v.progress = make(map[*play]raidWalkProgress)
		}
		if v.progress != nil || w.navigatorEnabled() {
			v.trace = make(map[*play][]point)
		}
	}
	for _, team := range v.teams {
		for _, s := range []*play{team.raid.tank, team.raid.damage, team.raid.medic} {
			path := v.paths[s]
			if len(path) == 0 {
				continue
			}
			from, to := position(s.selected), path[0]
			if !w.g.geo.canMoveToTarget(from, to, geoPolicy{}) {
				return v.release(now, false)
			}
			if err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now); err != nil {
				return errors.Join(err, v.release(now, false))
			}
			if len(s.move.path) == 0 {
				return v.release(now, false)
			}
			v.leg[s], v.paths[s] = to, path[1:]
			if v.trace != nil {
				v.trace[s] = s.move.path
			}
			if v.progress != nil {
				v.progress[s] = raidWalkProgress{from, len(s.move.path), now, slices.Contains(interrupted, s)}
			}
		}
	}
	return nil
}

func (w *worldTrio) bartzRaidTravel(now time.Time) error {
	enabled := w.g != nil && !w.qa && w.g.server.ID == 1 && w.g.geo != nil && os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") == "1"
	mass := enabled && os.Getenv("L2SOLO_BARTZ_MASS") == "1"
	solo := enabled && os.Getenv("L2SOLO_BARTZ_RAID") == "1"
	route := solo && os.Getenv("L2SOLO_BARTZ_RAID_ROUTE") == "1"
	coalitions := mass && os.Getenv("L2SOLO_BARTZ_COALITION") == "1" && os.Getenv("L2SOLO_BARTZ_COALITION_TRAVEL") == "1"
	reserved := map[*npc]bool{}
	for _, p := range w.parties {
		if b := p.raid.routeBoss; b != nil && b.raid.down.Load() {
			p.raid.routeBoss = nil
		}
		v := p.raid.travel
		if v == nil || reserved[v.boss] {
			continue
		}
		reserved[v.boss] = true
		if len(v.teams) > 1 && !mass || len(v.teams) == 1 && !solo || v.coalition != nil && !coalitions {
			if err := v.release(now, false); err != nil {
				return err
			}
		} else if err := v.advance(w, now); err != nil {
			return err
		}
	}
	if err := w.advanceRegroups(now, coalitions, reserved); err != nil {
		return err
	}
	if !solo && !mass {
		return nil
	}
	var bosses []*npc
	for _, n := range w.g.mobiles {
		if n.raid != nil && n.raid.boss == n && n.data.Type == "RaidBoss" && !n.raid.down.Load() && !reserved[n] && w.claims[n] == nil {
			bosses = append(bosses, n)
		}
	}
	if len(bosses) == 0 {
		return nil
	}
	candidates := map[*npc][]bartzSeat{}
	paid := map[*npc]*raidGate{}
	local := map[*npc]bool{}
	for _, p := range w.parties {
		if p.raid.travel != nil || now.Before(p.raid.travelCheck) || w.massBusy(p) {
			continue
		}
		seat, ok := w.massSeat(p, now)
		if !ok {
			continue
		}
		p.raid.travelCheck = now.Add(5 * time.Second)
		var best *npc
		from := position(seat.raid.tank.selected)
		for _, b := range bosses {
			d := distance3(from, b.location())
			if d > 2400 || !seat.transitTarget(b, w.claims) || best != nil && (d > seat.distance || d == seat.distance && b.id >= best.id) {
				continue
			}
			best, seat.distance = b, d
		}
		if best != nil && seat.distance <= 700 {
			local[best] = true
		} else if best != nil {
			seat.raid.boss = best
			candidates[best] = append(candidates[best], seat)
		} else if route && (!coalitions || !clanSeat(seat)) {
			// A nearby hunt always wins over a fare. Only take an
			// unclaimed route when no party can already reach it on foot.
			if offer := w.raidRoute(seat, bosses, now); offer != nil && paid[offer.boss] == nil {
				paid[offer.boss] = offer
			}
		}
	}
	for _, b := range bosses {
		seats := candidates[b]
		if len(seats) == 0 {
			if offer := paid[b]; offer != nil && !local[b] {
				if err := w.takeRaidRoute(offer, now); err != nil {
					return err
				}
			}
			continue
		}
		if coalitions {
			if c := selectCoalition(seats); c != nil {
				if err := w.departCoalition(c, now); err != nil {
					return err
				}
				continue
			}
			seats = slices.DeleteFunc(seats, clanSeat)
			if len(seats) == 0 {
				continue
			}
		}
		var teams []bartzSeat
		if mass && len(seats) > 1 {
			teams = massSeats(seats)
		}
		if len(teams) == 0 && solo {
			teams = seats[:1]
		}
		if len(teams) == 0 {
			continue
		}
		if v := w.planTransit(b, teams, now); v != nil {
			for _, team := range teams {
				team.party.raid.travel = v
				team.party.focus = nil
			}
			if err := v.step(w, now); err != nil {
				return err
			}
		}
	}
	return nil
}
