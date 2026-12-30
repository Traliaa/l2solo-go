package interlude

// GiranNext.move runs only on the last walking leg of an admitted solo
// journey. The caller has already checked world, owner, town and deadline.
// Mutate the existing reservation so the cargo, mode and deadline stay pinned.
func (t *worldTrio) giranSite(s *play, j *giranJourney, from point) bool {
	at := j.spot
	floor, ok := t.g.geo.entrySurface(at)
	if ok && floor.z == at.z && floor.mask == 15 && t.giranVacant(s, at) && t.g.geo.canMoveToTarget(from, at, geoPolicy{}) {
		if distance3(from, at) > 30 {
			return true
		}
		// Walking may stop short of the marker, across a no-store boundary.
		if surface, found := t.g.geo.entrySurface(from); found && surface.mask == 15 && s.shopSite() {
			return true
		}
	}
	if j.replacements >= 4 {
		return false
	}
	next, ok := t.giranSpotExcept(s, from, at)
	if !ok {
		return false
	}
	j.spot = next
	j.replacements++
	s.huntWalk = huntWalk{}
	return true
}
