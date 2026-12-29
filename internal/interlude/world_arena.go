package interlude

import "time"

// Select a learned, single-opponent attack. The ordinary action handler
// rechecks target, reuse, resources, movement, geometry and weapon.
func (s *play) arenaSkill(now time.Time, t template, v *peerView, dist float64) *attackSkill {
	var best *attackSkill
	var score int64
	for _, d := range t.skills {
		w := d.Attack
		if d.disabled || d.BlockedOlympiad == "true" || w == nil || w.id != d.ID || w.rank != d.DisplayLevel || w.rank <= 0 || w.hit <= 0 || w.power <= 0 || w.modifier != nil || w.heal > 0 || w.cure > 0 || w.curse != nil && !fighterStrike(w.id) || w.area > 0 && !energySkill(w.id) || w.id == 42 || w.id == 254 {
			continue
		}
		if dist > float64(w.reach) || now.Before(s.skillReuse[w.id]) || w.initial+w.cost > s.mp || w.physical() && !s.canUsePhysical(now, w) || w.consumeCount > s.count(w.consumeID) {
			continue
		}
		value := int64(w.power) * 1000 / int64(max(1, w.hit))
		switch s.selected.ClassID {
		case 90, 91, 99, 106:
			if w.curse != nil {
				value += 5000
			}
		case 94, 95, 96, 103, 104, 110, 111:
			if !w.physical() {
				value *= 3
			}
		case 97, 98:
			value = value * 100 / int64(max(1, w.initial+w.cost))
		default:
			if w.physical() {
				value *= 2
			}
		}
		if v.hp*4 < v.maxHP {
			value += int64(w.power)
		}
		if best == nil || value > score || value == score && w.id < best.id {
			best, score = w, value
		}
	}
	return best
}
func (s *play) arenaTurn(now time.Time) error {
	if !s.worldBot || !s.partyReady(now) || s.seat == nil || !s.seat.olympiad || s.seat != s.actor.match.Load() || len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.controlled(now, false) {
		return nil
	}
	peer := s.peers[s.seat.opponent.id]
	if peer.actor != s.seat.opponent || peer.view == nil {
		return nil
	}
	if s.target != peer.actor.id {
		if err := s.selectPeer(peer); err != nil {
			return err
		}
	}
	v := s.matchTarget(peer)
	if v == nil {
		return nil
	}
	from := position(s.selected)
	t := s.base()
	dist := distance2(from, v.point) - t.radius[s.selected.Sex] - v.radius
	if s.game.geo.canSeeTarget(from, v.point) {
		if w := s.arenaSkill(now, t, v, dist); w != nil {
			return s.partySkill(now, peer.actor.id, w.id)
		}
		if dist <= float64(t.reach) {
			return s.action(packet{10}.ints(peer.actor.id, 0, 0, 0).bytes(0), now)
		}
	}
	if distance3(from, v.point) > 1200 {
		return nil
	}
	return s.process(s.ctx, packet{1}.ints(v.x, v.y, v.z, from.x, from.y, from.z, 1))
}
