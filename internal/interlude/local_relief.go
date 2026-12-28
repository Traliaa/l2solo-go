//go:build localdev && botworldtest

package interlude

import (
	"math"
	"time"

	pop "l2solo/internal/bots/population"
)

// Only parties owned by this local world cooperate. A request expires as
// soon as the NPC switches sides, the rescue party comes under attack or
// the parties lose contact. Assign before any party makes a normal pull.
type relief struct {
	party             *botParty
	ally, tank, medic *play
	enemy             *npc
}

func (w *localWorld) available(p *botParty) bool {
	if p.escape != nil || p.resting || p.camp != nil {
		return false
	}
	for _, s := range p.members {
		if s == nil || !s.inside || s.actor == nil || s.health <= 0 || len(w.sight.threats[s.actor]) > 0 {
			return false
		}
	}
	return true
}

func (w *localWorld) assignRelief() {
	if len(w.sight.threats) == 0 {
		clear(w.aid)
		return
	}
	if w.aid == nil {
		w.aid = make(map[*botParty]relief)
	}
	covered := map[*botParty]bool{}
	for p, r := range w.aid {
		if !w.available(p) || !r.ally.inside || r.ally.actor == nil || r.party.members[int64(r.ally.actor.id)] != r.ally || r.ally.health <= 0 || w.sight.states[r.enemy].enemy != r.ally.actor || r.tank.visible[r.enemy.id] != r.enemy || distance3(position(r.ally.selected), position(r.tank.selected)) > 600 {
			delete(w.aid, p)
			continue
		}
		covered[r.party] = true
	}
	var requests []relief
	for i := range w.parties {
		p := &w.parties[i]
		if covered[p] || p.escape != nil {
			continue
		}
		var ally *play
		var enemy *npc
		count := 0
		for _, b := range p.roster {
			s := p.members[b.ID]
			if s == nil || !s.inside || s.actor == nil || s.health <= 0 {
				continue
			}
			mobs := w.sight.threats[s.actor]
			count += len(mobs)
			if len(mobs) == 0 || s.health > .30*s.base().hp || ally != nil {
				continue
			}
			ally = s
			for _, n := range mobs {
				if enemy == nil || n.id < enemy.id {
					enemy = n
				}
			}
		}
		if count >= 3 && ally != nil {
			requests = append(requests, relief{party: p, ally: ally, enemy: enemy})
		}
	}
	if len(requests) == 0 {
		return
	}
	w.prepareExits(requests)
	// Bound the search to nearby tanks. Do not pull a busy or depleted
	// party out of its own encounter.
	byTile := map[point][]*botParty{}
	for i := range w.parties {
		p := &w.parties[i]
		if _, busy := w.aid[p]; busy || p.focus != nil || !w.available(p) {
			continue
		}
		ready := true
		var tank *play
		for _, b := range p.roster {
			s := p.members[b.ID]
			if s.auto != nil || len(s.pending) > 0 || len(s.move.path) > 0 || s.health < .70*s.base().hp {
				ready = false
				break
			}
			if b.Role == "tank" {
				tank = s
			}
		}
		if ready && tank != nil {
			k := aggroTile(position(tank.selected))
			byTile[k] = append(byTile[k], p)
		}
	}
	for _, r := range requests {
		at := position(r.ally.selected)
		k := aggroTile(at)
		var best *botParty
		bestCost := math.Inf(1)
		for dx := int32(-2); dx <= 2; dx++ {
			for dy := int32(-2); dy <= 2; dy++ {
				for _, p := range byTile[point{x: k.x + dx, y: k.y + dy}] {
					if _, busy := w.aid[p]; busy {
						continue
					}
					var tank, medic *play
					for _, b := range p.roster {
						switch b.Role {
						case "tank":
							tank = p.members[b.ID]
						case "healer":
							medic = p.members[b.ID]
						}
					}
					pos := position(tank.selected)
					d := distance3(pos, at)
					// Rotate when another tank is within 64 units of the previous
					// responder's distance. Never extend the hard rescue radius.
					cost := d
					if tank.actor.id == r.party.lastRescuer {
						cost += 64
					}
					if d > 400 || cost > bestCost || cost == bestCost && best != nil && tank.actor.id >= r.tank.actor.id || tank.visible[r.enemy.id] != r.enemy || !w.game.geo.canSeeTarget(pos, r.enemy.location()) {
						continue
					}
					best, bestCost, r.tank, r.medic = p, cost, tank, medic
				}
			}
		}
		if best != nil {
			w.aid[best] = r
			r.party.lastRescuer = r.tank.actor.id
		}
	}
}

func (p *botParty) protect(now time.Time, r relief) error {
	if h := r.medic; h != nil && len(h.pending) == 0 && r.ally.health <= .30*r.ally.base().hp {
		caster, target := int64(h.actor.id), int64(r.ally.actor.id)
		v := p.view(now)
		if v != nil {
			// A temporary decision view only. Only friendly single-target
			// spells are exposed; neither party's membership changes.
			at := position(r.ally.selected)
			v[target] = pop.PartyFighter{HP: r.ally.health, MaxHP: r.ally.base().hp, X: float64(at.x), Y: float64(at.y), Z: float64(at.z)}
			roster := pop.Party{{Hunter: pop.Hunter{ID: caster}}, {Hunter: pop.Hunter{ID: target}}}
			cast := roster.Heal(v, caster, 0, now.UnixMilli())
			delete(v, target)
			if cast.Target == target && cast.Skill == 1011 {
				if err := p.supportMember(now, cast, 0, r.party.members); err != nil {
					return err
				}
			}
		}
	}
	s := r.tank
	if s.auto == r.enemy || s.closingOn == r.enemy || len(s.pending) > 0 || now.Before(s.ready) {
		return nil
	}
	return s.engage(now, r.enemy, true)
}

// Score the whole segment, including hazards between clear endpoints.
// Ignore attackers already following this party and allow leaving an
// existing danger circle when the segment moves strictly away.
func (p *botParty) routeRisk(a, b point, nearby []huntTarget) float64 {
	return p.routeRiskExcept(a, b, nearby, nil)
}
func (p *botParty) routeRiskExcept(a, b point, nearby []huntTarget, ignore *npc) float64 {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	var risk float64
	for _, st := range nearby {
		if st.n == ignore || !st.n.data.AI.Aggressive || st.n.data.AI.AggroRange <= 0 || st.enemy != nil && p.members[int64(st.enemy.id)] != nil {
			continue
		}
		radius := float64(st.n.data.AI.AggroRange) + 48
		x, y := float64(st.at.x-a.x), float64(st.at.y-a.y)
		t := min(1., (x*dx+y*dy)/max(1., dx*dx+dy*dy))
		if t <= 0 {
			continue
		}
		z := float64(st.at.z-a.z) - t*float64(b.z-a.z)
		d := math.Sqrt((x-t*dx)*(x-t*dx) + (y-t*dy)*(y-t*dy) + z*z)
		if d < radius {
			risk += 1 + (radius-d)/radius
		}
	}
	return risk
}

// Check the unfinished leg and subsequent waypoints of every survivor.
func (p *botParty) routeBlocked(nearby []huntTarget) bool {
	for _, s := range p.members {
		if s == nil || !s.inside || s.health <= 0 {
			continue
		}
		prev := position(s.selected)
		if path := s.move.path; len(path) > 0 {
			end := path[len(path)-1]
			if p.routeRisk(prev, end, nearby) > 0 {
				return true
			}
			prev = end
		}
		for _, next := range s.move.remaining {
			if p.routeRisk(prev, next, nearby) > 0 {
				return true
			}
			prev = next
		}
		if prev != *p.escape && p.routeRisk(prev, *p.escape, nearby) > 0 {
			return true
		}
	}
	return false
}

func (p *botParty) safeExit(leader *play, threat *npc, nearby []huntTarget) (point, bool) {
	origin, source := position(leader.selected), threat.location()
	heading := math.Atan2(float64(origin.y-source.y), float64(origin.x-source.x))
	length := min(9000, max(1100, 2*float64(threat.data.AI.AggroRange)+250))
	var best point
	score := math.Inf(1)
	// Check cheap straight-line exposure before tracing terrain. Defer
	// exposed candidates, but retain them for detours and least-risk exits.
	var candidates [16]point
	end := 8
	for index := 0; index < end; index++ {
		var dest point
		if index < 8 {
			offset := [8]float64{0, 1, -1, 2, -2, 3, -3, 4}[index]
			angle := heading + offset*math.Pi/4
			dest = point{origin.x + int32(math.Round(length*math.Cos(angle))), origin.y + int32(math.Round(length*math.Sin(angle))), origin.z}
			if p.routeRisk(origin, dest, nearby) > 0 {
				candidates[end] = dest
				end++
				continue
			}
		} else {
			dest = candidates[index]
		}
		risk := 0.
		var last point
		var lastRisk float64
		haveLast := false
		for _, b := range p.roster {
			s := p.members[b.ID]
			if s == nil || !s.inside || s.actor == nil || s.health <= 0 {
				continue
			}
			prev := position(s.selected)
			if haveLast && prev == last {
				risk += lastRisk
				continue
			}
			last, haveLast, lastRisk = prev, true, 0
			path := s.game.geo.destinations(prev, dest)
			if len(path) == 0 || distance2(path[len(path)-1], dest) >= 32 {
				risk = math.Inf(1)
				break
			}
			for _, next := range path {
				lastRisk += p.routeRisk(prev, next, nearby)
				prev = next
			}
			risk += lastRisk
			if risk >= score {
				break
			}
		}
		if risk < score {
			best, score = dest, risk
		}
		if score == 0 {
			break
		}
	}
	return best, !math.IsInf(score, 1)
}
