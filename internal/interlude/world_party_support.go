package interlude

import (
	"strconv"
	"time"
)

// Accept only a fully resolved, learned rank. Do not guess missing values
// from the skill ID or interpret a table reference as the first rank.
func supportRank(d skillDefinition) (int, bool) {
	r, err := strconv.ParseInt(d.RawRange, 10, 32)
	if err != nil || r <= 0 || d.DisplayLevel <= 0 || d.Cost <= 0 || d.Initial < 0 || d.Initial != 0 && d.ID != 1016 || d.Hit <= 0 || d.Delay <= 0 || d.Attack != nil || d.Modifier != nil {
		return 0, false
	}
	if d.Ranks != "" {
		count, e := strconv.ParseInt(d.Ranks, 10, 32)
		if e != nil || count < int64(d.DisplayLevel) {
			return 0, false
		}
	}
	switch d.ID {
	case 1011:
		return int(r), finitePositive(d.Bonus)
	case 1016:
		return int(r), d.Bonus >= 0 && d.Bonus <= 100
	default:
		return 0, false
	}
}
func supportDanger(s *play, maxHP float64) bool {
	if s.health > maxHP*.35 {
		return false
	}
	for _, n := range s.visible {
		if !n.monster() {
			continue
		}
		n.mu.Lock()
		danger := n.hp > 0 && (n.victim == s.actor || n.enemy() == s.actor)
		n.mu.Unlock()
		if danger {
			return true
		}
	}
	return false
}

// Single owner only. A network player must receive effects via the shield inbox.
func (s *play) castPartySupport(now time.Time, to *play, skill int, hp float64, live bool, owned func() bool) error {
	actor, recipient := s.actor, to.actor
	t, _, _ := s.attributes()
	for _, d := range t.skills {
		if d.disabled || int(d.ID) != skill || (d.ID != 1011 && d.ID != 1016) {
			continue
		}
		reach, ok := supportRank(d)
		if !ok || (d.ID == 1016 && !finitePositive(hp)) {
			return nil
		}
		if s.mp < d.Initial || s.mp-d.Initial < d.Cost {
			return nil
		}
		valid := func() bool {
			if live && (actor.roster() == nil || actor.roster() != recipient.roster()) {
				return false
			}
			if !owned() || !s.inside || !to.inside || s.actor != actor || to.actor != recipient {
				return false
			}
			if s.health <= 0 || s.mp < d.Cost || (d.ID == 1016) != (to.health == 0) || (s != to && supportDanger(s, t.hp)) {
				return false
			}
			from, dest := position(s.selected), position(to.selected)
			return distance3(from, dest) <= float64(reach) && s.game.geo.canSeeTarget(from, dest)
		}
		if !valid() || len(s.pending) > 0 || now.Before(s.ready) || now.Before(s.skillReuse[d.ID]) {
			return nil
		}
		return s.launchSupport(now, recipient, position(to.selected), d, valid, func(_ time.Time) (bool, error) {
			target, _, _ := to.attributes()
			if d.ID == 1016 {
				s.mp -= d.Cost
				to.restoreLife(min(hp, target.hp), target.level)
				if to.worldBot {
					to.publishPeer()
				}
				if err := to.send(packet{7}.ints(recipient.id), to.info()); err != nil {
					return false, err
				}
			} else {
				if err := s.applyHeal(to, t, target.hp, &d, false); err != nil {
					return false, err
				}
			}
			return true, to.send(to.vitals())
		})
	}
	return nil
}

func (s *play) launchSupport(now time.Time, recipient *participant, c point, d skillDefinition, valid func() bool, apply func(time.Time) (bool, error)) error {
	actor := s.actor
	if err := s.stopAttack(); err != nil {
		return err
	}
	if len(s.move.path) > 0 {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
		s.closingOn, s.closingSpell = nil, nil
	}

	s.mp -= d.Initial
	s.target = recipient.id
	s.ready = now.Add(time.Duration(d.Hit) * time.Millisecond)
	s.pending = []impact{{heal: &d, at: s.ready, support: func(at time.Time) error {
		if !valid() || s.target != recipient.id {
			return nil
		}
		if applied, err := apply(at); !applied || err != nil {
			return err
		}
		s.startReuse(d.ID, d.DisplayLevel, at, d.Delay)
		return s.send(packet{0x76}.ints(actor.id, d.ID, d.DisplayLevel, 1, recipient.id), s.mana())
	}}}
	return s.send(packet{0x29}.ints(actor.id, recipient.id, c.x, c.y, c.z, 0), s.partyMagic(packet{0x48}.ints(actor.id, recipient.id, d.ID, d.DisplayLevel, d.Hit, d.Delay, s.selected.PosX, s.selected.PosY, s.selected.PosZ, 0, c.x, c.y, c.z)))
}
