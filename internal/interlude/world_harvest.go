package interlude

import "time"

func (s *play) harvestSkill(id int32) *attackSkill {
	for _, d := range s.base().skills {
		if d.ID == id && !d.disabled && d.Attack != nil && d.Attack.id == id && d.Attack.rank > 0 && d.Attack.rank == d.DisplayLevel {
			return d.Attack
		}
	}
	return nil
}

func (s *play) markSpoil(now time.Time, n *npc) (bool, error) {
	if s.game.server.ID != 1 || len(n.data.Spoil) == 0 || !huntSpawn(n) {
		return false, nil
	}
	w, sweep := s.harvestSkill(254), s.harvestSkill(42)
	if w == nil || sweep == nil || s.mp < w.cost+sweep.cost || now.Before(s.skillReuse[254]) {
		return false, nil
	}
	n.mu.Lock()
	free := n.spoil == nil && n.hp > 0 && !n.resolving
	n.mu.Unlock()
	if !free {
		return false, nil
	}
	if err := s.partySkill(now, n.id, 254); err != nil {
		return false, err
	}
	if len(s.pending) == 0 && s.closingOn == nil {
		return false, nil
	}
	s.botQuarry = n
	s.sweepUntil = time.Time{}
	return true, nil
}

func (s *play) harvest(now time.Time) (bool, error) {
	n := s.botQuarry
	if n == nil {
		return false, nil
	}
	if s.visible[n.id] != n || !s.ownsCharacter() {
		s.botQuarry = nil
		return false, nil
	}
	n.mu.Lock()
	dead := n.hp == 0 && !n.resolving
	mine := n.spoil != nil && n.spoil.owner == s.actor.id && now.Before(n.revive)
	n.mu.Unlock()
	if !dead {
		return false, nil
	}
	if s.sweepUntil.IsZero() {
		s.sweepUntil = now.Add(5 * time.Second)
	}
	if !mine || !now.Before(s.sweepUntil) {
		s.botQuarry = nil
		return false, nil
	}
	w := s.harvestSkill(42)
	if w == nil || s.mp < w.cost {
		s.botQuarry = nil
		return false, nil
	}
	if !s.partyReady(now) || now.Before(s.skillReuse[42]) || len(s.move.path) > 0 {
		return true, nil
	}
	if distance2(position(s.selected), n.location()) > s.attackLimit(s.base(), n, w) {
		from, to := position(s.selected), n.location()
		return true, s.process(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1))
	}
	return true, s.partySkill(now, n.id, 42)
}
