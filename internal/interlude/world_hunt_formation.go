package interlude

import "time"

// One deadline per pull, even if a different neutral mob wins the next scan.
type huntFormation struct {
	offered                bool
	captainGroup           *partyRoster
	captainUntil           time.Time
	follow                 *deskFollow
	journey                *deskJourney
	spots                  [3]bartzSpot // one per world trio slot; reset with roster
	pullSince              time.Time
	pauseUntil, retryAfter time.Time
	anchor                 point
}

func (p *huntingParty) waitForPull(n *npc, rank int, now time.Time) bool {
	f := &p.formation
	if n == nil || rank != 1 || len(p.members) < 2 {
		f.pullSince = time.Time{}
		return false
	}
	at := n.location()
	near, far := 1e9, 0.
	ready := true
	travelling := false
	for _, s := range p.members {
		from := position(s.selected)
		d := distance3(from, at)
		if distance3(from, p.home) > 320 && (len(s.move.path) > 0 || len(s.move.remaining) > 0) {
			travelling = true
		}
		near, far = min(near, d), max(far, d)
		if !s.partyReady(now) || s.controlled(now, false) || now.Before(s.bowReady) || s.visible[n.id] != n {
			ready = false
		}
	}
	// A compact team can start its approach as soon as the last corner
	// is clear, without walking all the way to the field centre.
	if ready && far-near <= 100 && (!travelling || far <= 320 || p.clearApproach(at)) {
		f.pullSince = time.Time{}
		return false
	}
	if f.pullSince.IsZero() {
		f.pullSince = now
	}
	limit := 600 * time.Millisecond
	// Let the rear clear the approach before a long pull splits the group.
	// This longer grace applies only while a member is still travelling.
	if travelling && far > 320 {
		limit = 5 * time.Second
	}
	if now.Sub(f.pullSince) < limit {
		return true
	}
	f.pullSince = time.Time{}
	return false
}

// Pause only the front of a travelling party. The rear continues along
// its own geodata route. Bound the wait if someone cannot follow.
func (p *huntingParty) march(now time.Time) float64 {
	f := &p.formation
	if p.focus != nil || len(p.members) < 2 || p.trip != nil || p.resting || now.Before(p.regroupUntil) {
		f.pauseUntil = time.Time{}
		return 0
	}
	near, far := 1e9, 0.
	for i, s := range p.members {
		// Support roles can intentionally rest beyond the 130-unit march gap.
		if p.atSpacingSpot(i) {
			continue
		}
		d := distance3(position(s.selected), p.home)
		near, far = min(near, d), max(far, d)
	}
	if f.anchor != p.home {
		f.anchor = p.home
		f.pauseUntil, f.retryAfter = time.Time{}, time.Time{}
	}
	if far-near < 55 || far < 130 {
		f.pauseUntil = time.Time{}
		return 0
	}
	if far-near > 130 && !now.Before(f.retryAfter) {
		f.pauseUntil = now.Add(3 * time.Second)
		f.retryAfter = now.Add(5 * time.Second)
	}
	if now.Before(f.pauseUntil) {
		return far - 55
	}
	return 0
}

// Do not carry a missing member's wait or a previous leader's empty
// field survey into the new roster. Leave the active fight intact.
func (p *huntingParty) resetMarch() {
	p.formation = huntFormation{}
	p.regroupUntil = time.Time{}
	p.waitingParty = false
	p.survey = fieldSurvey{}
	p.nextField = time.Time{}
}
