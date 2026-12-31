package interlude

import "time"

// A selected target is not an attack. Issue the second click on the same
// decision tick, unless a spell or a movement command already took over.
func (s *play) engageMob(n *npc, now time.Time) error {
	if !s.partyReady(now) || s.controlled(now, false) || s.auto != nil || s.closingOn != nil || len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.visible[n.id] != n {
		return nil
	}
	click := packet{4}.ints(n.id, 0, 0, 0).bytes(0)
	if s.target != n.id {
		if err := s.processAt(s.ctx, click, now); err != nil || s.target != n.id {
			return err
		}
	}
	if err := s.enableHuntShots(now); err != nil {
		return err
	}
	if cast, err := s.attackWithSkill(now, n); cast || err != nil {
		return err
	}
	if s.bartzSpellFlow(now, n) {
		return nil
	}
	return s.processAt(s.ctx, click, now)
}

type missedMob struct {
	mob   *npc
	at    point
	until time.Time
}
type huntResponse struct {
	lessons    *huntLessons
	pullRadius float64 // retain the selected approach across survey resets
	last       *npc
	since      time.Time
	missed     [8]missedMob
	cursor     int
}

func (r *huntResponse) avoid(n *npc, now time.Time) bool {
	for _, v := range r.missed {
		if v.mob == n && now.Before(v.until) && distance3(v.at, n.location()) < 80 {
			return true
		}
	}
	return false
}

// A cooldown, cast or pursuit is progress. Only abandon repeated refusals
// when nobody in the party has started doing anything about this target.
func (r *huntResponse) stalled(n *npc, members []*play, now time.Time) bool {
	if n == nil {
		return false
	}
	if n != r.last || r.since.IsZero() {
		r.begin(n, members, now)
		return false
	}
	if huntBusy(n, members, now) {
		r.since = time.Time{}
		return false
	}
	if now.Sub(r.since) < time.Second {
		return false
	}
	r.missed[r.cursor] = missedMob{n, n.location(), now.Add(10 * time.Second)}
	r.cursor = (r.cursor + 1) % len(r.missed)
	r.last = nil
	return true
}

// The first available tick after movement or reuse gets an attack attempt,
// even when the previous tick was more than one second ago.
func (r *huntResponse) begin(n *npc, members []*play, now time.Time) {
	r.last = n
	r.since = time.Time{}
	if n != nil && !huntBusy(n, members, now) {
		r.since = now
	}
}

func huntBusy(n *npc, members []*play, now time.Time) bool {
	for _, s := range members {
		if s.auto == n || s.closingOn == n || len(s.pending) > 0 || len(s.move.path) > 0 || len(s.move.remaining) > 0 || now.Before(s.ready) || now.Before(s.bowReady) || s.controlled(now, false) {
			return true
		}
	}
	return false
}

// Clear an abandoned selection even if no replacement is in sight.
func clearMissedMob(members []*play, n *npc) error {
	for _, s := range members {
		if s.target == n.id && len(s.pending) == 0 && s.auto == nil && s.closingOn == nil && s.shieldWalk == nil && s.picking == 0 {
			if err := s.process(s.ctx, packet{0x37}.short(0)); err != nil {
				return err
			}
		}
	}
	return nil
}

// While one member runs an errand the others can still hunt nearby.
// Never divert the quest actor or claim its monster.
func (t *huntingParty) guardCamp(now time.Time) error {
	if t.trip == nil || len(t.members) < 2 {
		return nil
	}
	var team [3]*play
	idle := team[:0]
	for _, s := range t.members {
		if s != t.trip.actor && s.health >= .4*s.base().hp && !s.arenaRecovery() && distance3(position(s.selected), t.home) <= 900 {
			idle = append(idle, s)
		}
	}
	if len(idle) == 0 {
		return nil
	}
	p := huntingParty{members: idle, home: t.home, fieldFound: t.fieldFound, fieldLevel: t.fieldLevel}
	n := t.campMob
	if n == t.trip.target || !p.allowed(n, now) {
		n = nil
	} else if t.campResponse.stalled(n, idle, now) {
		if err := clearMissedMob(idle, n); err != nil {
			return err
		}
		n = nil
	}
	if n == nil {
		n = nil
		best := float64(601)
		rank := 0
		assist := p.playerPull()
		for _, candidate := range idle[0].visible {
			if candidate == t.trip.target || !huntSpawn(candidate) || t.campResponse.avoid(candidate, now) {
				continue
			}
			priority := p.priority(candidate, now)
			if priority == 0 || priority == 1 && t.claims[candidate] != nil && t.claims[candidate] != t {
				continue
			}
			priority = assistRank(priority, candidate, assist)
			d := distance3(position(idle[0].selected), candidate.location())
			if d <= 600 && (priority > rank || priority == rank && (d < best || d == best && candidate.id < n.id)) {
				n, best, rank = candidate, d, priority
			}
		}
		t.campMob = n
		t.campResponse.begin(n, idle, now)
	}
	if n == nil {
		return nil
	}
	for _, s := range idle {
		if err := s.engageMob(n, now); err != nil {
			return err
		}
		if huntBusy(n, []*play{s}, now) {
			t.campResponse.since = time.Time{}
		}
	}
	return nil
}
