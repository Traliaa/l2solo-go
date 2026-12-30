package interlude

import (
	"os"
	"time"
)

func (s *play) bartzSpoilEnabled() bool {
	return s.game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_SPOIL") == "1"
}

type bartzSpoiler struct {
	caster *play
	spell  *attackSkill
	rooted bool
}
type bartzSpoilers []bartzSpoiler

// Activities.attack uses Spoil before ordinary strikes. Elect one caster
// for the party, leaving enough mana for Sweeper after the kill.
func (t *huntingParty) bartzSpoilers(now time.Time) bartzSpoilers {
	if t.coverTank != nil {
		return nil
	}
	var candidates bartzSpoilers
	for _, s := range t.members {
		if s.closingSpell != nil && s.closingSpell.id == 254 {
			return nil
		}
		for _, h := range s.pending {
			if h.spell != nil && h.spell.id == 254 {
				return nil
			}
		}
		if t.trip != nil && t.trip.actor != s || !s.partyReady(now) || !s.ownsCharacter() ||
			s.auto != nil || s.closingOn != nil || s.controlled(now, false) || s.health < .32*s.base().hp {
			continue
		}
		w, sweep := s.harvestSkill(254), s.harvestSkill(42)
		if w == nil || sweep == nil || !s.canUsePhysical(now, w) || now.Before(s.skillReuse[42]) ||
			s.mp < w.initial+w.cost+sweep.initial+sweep.cost {
			continue
		}
		candidates = append(candidates, bartzSpoiler{s, w, s.controlled(now, true)})
	}
	return candidates
}

func (list bartzSpoilers) pick(n *npc) *play {
	if len(list) == 0 || !huntSpawn(n) || len(n.data.Spoil) == 0 {
		return nil
	}
	n.mu.Lock()
	free := n.hp > 0 && !n.resolving && n.spoil == nil && n.enemy() == nil
	n.mu.Unlock()
	if !free {
		return nil
	}
	to := n.location()
	var best *play
	var rank int32
	var nearest float64
	for _, c := range list {
		s := c.caster
		from := position(s.selected)
		d := distance3(from, to)
		if s.visible[n.id] != n || d > 900 || !s.game.geo.huntSight(from, to) ||
			distance2(from, to) > s.attackLimit(s.base(), n, c.spell) &&
				(c.rooted || !s.game.geo.canMoveToTarget(from, to, geoPolicy{})) {
			continue
		}
		if best == nil || c.spell.rank > rank || c.spell.rank == rank && d < nearest {
			best, rank, nearest = s, c.spell.rank, d
		}
	}
	return best
}

type bartzSweepState struct {
	bartzSweepAttempt
	expired map[*spoilClaim]time.Time
}

type bartzSweepAttempt struct {
	actor   *play
	body    *npc
	claim   *spoilClaim
	until   time.Time
	walking bool
}

// Remember timeouts until respawn, even if several corpses are visible.
// The claim pointer identifies a single life of a spawn.
func (state *bartzSweepState) expire(now time.Time) {
	for claim, revive := range state.expired {
		if !now.Before(revive) {
			delete(state.expired, claim)
		}
	}
	if state.claim == nil || now.Before(state.until) {
		return
	}
	n := state.body
	n.mu.Lock()
	if n.spoil == state.claim && now.Before(n.revive) {
		if state.expired == nil {
			state.expired = make(map[*spoilClaim]time.Time)
		}
		state.expired[state.claim] = n.revive
	}
	n.mu.Unlock()
	state.claim = nil
}

func (a *bartzSweepAttempt) stop() error {
	if !a.walking {
		return nil
	}
	a.walking = false
	s := a.actor
	if path := s.move.path; len(path) > 0 && path[len(path)-1] == a.body.location() &&
		s.shieldWalk == nil && s.closingOn == nil && s.picking == 0 {
		return s.send(s.stopMoving())
	}
	return nil
}

// SpoilPickup.collect searches personal claims only. The CT0 action
// handler rechecks the claim, inventory and party distribution at impact.
func (t *huntingParty) bartzHarvest(now time.Time) (bool, error) {
	t.spoil.expire(now)
	a := &t.spoil.bartzSweepAttempt
	for _, s := range t.members {
		// In this mode a scan replaces the legacy single-quarry tracker.
		s.botQuarry = nil
	}
	if t.focus != nil && t.allowed(t.focus, now) || t.playerPull() != nil || t.bartzOrderedAssist(now) != nil ||
		t.coverTank != nil {
		return false, a.stop()
	}
	if r := t.members[0].actor.roster(); r != nil && bartzBuffEmergency(r) {
		return false, a.stop()
	}
	camp := t.bartzStay()
	var next bartzSweepAttempt
	best := 620.
	for _, s := range t.members {
		if !s.worldBot || !s.ownsCharacter() || s.game.geo == nil || s.sitting || s.picking != 0 ||
			s.shieldWalk != nil || s.closingOn != nil || s.controlled(now, false) || s.health < .32*s.base().hp ||
			t.trip != nil && t.trip.actor != s {
			continue
		}
		if len(s.pending) > 0 {
			if s.pending[0].sweepClaim != nil {
				return true, nil
			}
			continue
		}
		w := s.harvestSkill(42)
		if w == nil || s.mp < w.initial+w.cost || s.auto != nil && s.auto.health(now, 0) > 0 {
			continue
		}
		from := position(s.selected)
		for _, n := range s.visible {
			if n == nil || !n.monster() || t.trip != nil && t.trip.target != n {
				continue
			}
			to := n.location()
			d := distance3(from, to)
			if d >= 620 || d > best || d == best && next.body != nil && n.id >= next.body.id ||
				absDelta(from.z, to.z) > 130 || camp != nil && distance3(camp.anchor, to) > 900 {
				continue
			}
			claim := s.sweepCandidate(n, now)
			if claim == nil || claim.owner != s.actor.id || len(claim.loot) == 0 ||
				now.Before(t.spoil.expired[claim]) || !s.game.geo.huntSight(from, to) {
				continue
			}
			if distance2(from, to) >= s.attackLimit(s.base(), n, w) &&
				(s.controlled(now, true) || !s.game.geo.canMoveToTarget(from, to, geoPolicy{})) {
				continue
			}
			best, next = d, bartzSweepAttempt{actor: s, body: n, claim: claim, until: now.Add(10 * time.Second)}
		}
	}
	if next.body == nil || t.underAttack() {
		return false, a.stop()
	}
	if a.claim != next.claim {
		if err := a.stop(); err != nil {
			return false, err
		}
		*a = next
	}
	s, n := a.actor, a.body
	if !s.partyReady(now) || now.Before(s.skillReuse[42]) {
		return true, nil
	}
	from, to := position(s.selected), n.location()
	if distance2(from, to) >= s.attackLimit(s.base(), n, s.harvestSkill(42)) {
		if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			return a.walking, nil
		}
		err := s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now)
		a.walking = len(s.move.path) > 0
		return a.walking, err
	}
	if err := a.stop(); err != nil {
		return false, err
	}
	if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
		return false, nil
	}
	err := s.partySkill(now, n.id, 42)
	return len(s.pending) > 0, err
}
