// Adapted from CT0 0.1.27 ItemSkills, ConditionPlayerCanEscape and skill 2214. See NOTICE.
package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

var homeDestinations = [...]point{
	{-84200, 244566, -3728},
	{46915, 51441, -2976},
	{9723, 15576, -4568},
	{-45208, -112502, -240},
	{115158, -178170, -880},
}

func (s *play) canUseHomeScroll(now time.Time) bool {
	if !s.ownsCharacter() || s.mount == 12621 || s.actor.match.Load() != nil || s.seat != nil || s.spectator.group != nil || s.controlled(now, false) {
		return false
	}
	for _, h := range s.boosts {
		if now.Before(h.until) && (h.group == "TURN_FLEE" || h.group == "FEAR") {
			return false
		}
	}
	at := position(s.selected)
	for _, z := range homeBlocked {
		if z.includes(at) {
			return false
		}
	}
	for _, z := range homeBoss {
		if z.includes(at) {
			return s.gmAllowed()
		}
	}
	return true
}

func (s *play) useHomeScroll(item *held, now time.Time) error {
	level := item.ItemID - 7553
	if level < 1 || level > int32(len(homeDestinations)) || item.def.handler != "ItemSkills" || item.def.shotSkill != 2214 || item.def.shotLevel != level || item.Quantity != 1 || item.EquippedSlot != -1 || s.sitting || len(s.pending) != 0 || !s.canUseHomeScroll(now) {
		return s.send(packet{37})
	}
	dest := homeDestinations[level-1]
	if s.game.geo == nil {
		return s.send(packet{37})
	}
	if _, ok := s.game.geo.entrySurface(dest); !ok {
		return s.send(packet{37})
	}
	return s.startEscapeScroll(item, now, 2214, level, func(at time.Time) (point, bool) {
		return dest, s.canUseHomeScroll(at)
	})
}

func (s *play) startEscapeScroll(item *held, now time.Time, skill, level int32, destination func(time.Time) (point, bool)) error {
	if err := s.stopAttack(); err != nil {
		return err
	}
	if len(s.move.path) != 0 || len(s.move.remaining) != 0 {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	// Creature consumes the item at cast start. Cancelling never refunds it.
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, item, 1) }); err != nil {
		return s.exchangeResult(err)
	}
	s.approaching, s.picking = 0, 0
	s.closingOn, s.closingSpell, s.shieldWalk = nil, nil, nil
	c := s.selected
	from := position(c)
	s.ready = now.Add(20 * time.Second)
	s.pending = []impact{{at: s.ready, spell: &attackSkill{id: skill, rank: level}, support: func(at time.Time) error {
		dest, ok := destination(at)
		if !ok || position(s.selected) != from {
			return s.send(packet{0x49}.ints(c.ObjectID))
		}
		return s.travelNear(dest, 0)
	}}}
	return s.send(s.bag().list(0), packet{0x48}.ints(c.ObjectID, c.ObjectID, skill, level, 20000, 0, from.x, from.y, from.z, 0, from.x, from.y, from.z), packet{0x76}.ints(c.ObjectID, skill, level, 1, c.ObjectID))
}
