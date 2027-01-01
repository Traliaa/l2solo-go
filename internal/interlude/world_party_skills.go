package interlude

import (
	"math"
	"time"
)

// All members belong to the same loop. Guests are observed only through
// immutable peer views and receive spells via their normal session inbox.
func (s *play) partyReady(now time.Time) bool {
	return s.partyIdle() && !now.Before(s.ready)
}

// Planning can start during the recovery portion of the last swing.
// Actual commands still wait for ready in coursePulse and partyReady.
func (s *play) partyIdle() bool {
	return s.worldBot && s.inside && s.health > 0 && !s.sitting && len(s.pending) == 0 && s.picking == 0 && s.shieldWalk == nil && s.game.geo != nil
}

func (s *play) raising() bool {
	return s.worldBot && len(s.pending) == 1 && s.pending[0].support != nil && s.pending[0].heal != nil && s.pending[0].heal.ID == 1016
}

// Wait for an accepted cast, never indefinitely for an absent healer.
func (t *huntingParty) recoverMember(now time.Time, dead *play) error {
	for _, s := range t.members {
		if s.raising() && s.target == dead.actor.id {
			return nil
		}
	}
	for _, s := range t.members {
		if !s.partyReady(now) || s.controlled(now, false) || !dead.worldBot || dead.actor == nil || dead.actor.match.Load() != nil || dead.game != s.game || s.peers[dead.actor.id].actor != dead.actor {
			continue
		}
		hp := math.Max(1, math.Round(dead.base().hp*.7))
		err := s.castPartySupport(now, dead, 1016, hp, true, func() bool {
			return s.peers[dead.actor.id].actor == dead.actor && s.actor.match.Load() == nil && dead.actor.match.Load() == nil
		})
		if err != nil || s.raising() {
			return err
		}
	}
	// Give a busy healer one bounded recovery window. Do not lose the
	// leader to a town restart just because a swing or heal was in flight.
	if dead.actor != nil {
		if caster := t.waitForRevival(now, dead); caster != nil {
			return caster.stopAttack()
		}
	}
	err := dead.process(dead.ctx, packet{0x6d}.ints(0))
	if err != nil || !dead.qaPilot || len(t.members) != 1 || dead.health <= 0 {
		return err
	}
	return t.qaAfterRestart(dead)
}

func (t *huntingParty) aid(now time.Time) error {
	if err := t.emergency(now); err != nil {
		return err
	}
	// A song in progress blocks duplicate buffs, but a different bot
	// can still intervene if an ally needs help during the performance.
	chanting := false
	for _, s := range t.members {
		if s.raising() {
			return nil
		}
		for _, h := range s.pending {
			if h.spell != nil && (h.spell.peerShield() || partyHeal(h.spell.id)) {
				return nil
			}
			if h.spell != nil && (song(h.spell.id) || h.spell.id == 1363) {
				chanting = true
			}
		}
	}
	if bartzGroupHealEnabled() {
		if used, err := t.bartzGroupHeal(now); used || err != nil {
			return err
		}
	}
	for _, heal := range []bool{true, false} {
		if heal && bartzAidEnabled() {
			if used, err := t.bartzHeal(now); used || err != nil {
				return err
			}
			continue
		}
		if !heal {
			for _, s := range t.members {
				if s.partyReady(now) && len(s.move.path) == 0 && s.closingOn == nil {
					if err := s.raiseGuest(now); err != nil || s.raising() {
						return err
					}
				}
			}
			if used, err := t.bartzCleanse(now); used || err != nil {
				return err
			}
			// Recharge may keep a healer casting during a fight. Routine
			// buffs wait until the party has no target or guest pull.
			if used, err := t.bartzRecharge(now); used || err != nil {
				return err
			}
			if chanting || t.focus != nil || t.playerPull() != nil {
				break
			}
			if used, err := t.bartzChant(now); used || err != nil {
				return err
			}
			if bartzBuffsEnabled() {
				_, err := t.bartzBuff(now)
				return err
			}
		}
		for _, s := range t.members {
			if !s.partyReady(now) || s.controlled(now, false) || len(s.move.path) != 0 || s.closingOn != nil {
				continue
			}
			r := s.actor.roster()
			if r == nil {
				continue
			}
			base := s.base()
			for _, d := range base.skills {
				if d.disabled || d.Attack == nil {
					continue
				}
				w := d.Attack
				if !w.peerShield() || w.id != d.ID || w.rank != d.DisplayLevel || w.reach <= 0 || w.escape <= 0 || w.cost <= 0 || w.initial < 0 || w.hit <= 0 || w.reuse <= 0 || now.Before(s.skillReuse[w.id]) {
					continue
				}
				if heal {
					if w.id == 1013 || !finitePositive(w.heal) {
						continue
					}
				} else if (w.id != 1040 && w.id != 1010 && w.id != 1068) || w.modifier == nil {
					continue
				}
				if s.mp < w.initial || s.mp-w.initial < w.cost || !heal && float64(s.mp-w.initial-w.cost) < base.mp*.35 {
					continue
				}
				from := position(s.selected)
				best := .70
				var target *participant
				for _, a := range r.members {
					v := a.view.Load()
					if a.roster() != r || !v.selectable(from) || v.maxHP <= 0 {
						continue
					}
					if a != s.actor {
						p := s.peers[a.id]
						if p.actor != a || p.view == nil || p.view.generation != v.generation || distance3(from, v.point) >= float64(w.reach) || !s.game.geo.canSeeTarget(from, v.point) {
							continue
						}
					}
					if heal {
						ratio := float64(v.hp) / float64(v.maxHP)
						if ratio < best && !a.awaitingHeal() {
							best, target = ratio, a
						}
					} else if w.id == 1068 && !v.partyAttackUp || w.id != 1068 && !v.partyDefenceUp {
						if target == nil || !a.mapBot {
							target = a
						}
						if !a.mapBot {
							break
						}
					}
				}
				if target == nil || target != s.actor && supportDanger(s, base.hp) {
					continue
				}
				if err := s.partySkill(now, target.id, d.ID); err != nil || len(s.pending) > 0 {
					return err
				}
			}
		}
	}
	return nil
}

// Selection and execution both pass through the ordinary CT0 action handler.
func (s *play) partySkill(now time.Time, id, skill int32) error {
	if s.target != id {
		if err := s.action(packet{4}.ints(id, 0, 0, 0).bytes(0), now); err != nil {
			return err
		}
	}
	if s.target != id {
		return nil
	}
	return s.action(packet{0x2f}.ints(skill, 0).bytes(0), now)
}

func (s *play) attackWithSkill(now time.Time, n *npc) (bool, error) {
	if !s.partyReady(now) {
		return false, nil
	}
	if !s.bartzSpoilEnabled() {
		if busy, err := s.markSpoil(now, n); busy || err != nil {
			return busy, err
		}
	}
	base := s.base()
	if s.qaPilot {
		id := s.qaSelfSkill(now, base)
		if id == 262 {
			// ONE requires an explicit self target. Restore only the visible
			// hunt target after the cast has captured its recipient.
			old := s.target
			err := s.partySkill(now, s.selected.ObjectID, id)
			if err == nil && n != nil && old == n.id && s.visible[old] == n && s.target != old {
				err = s.action(packet{4}.ints(old, 0, 0, 0).bytes(0), now)
			}
			return len(s.pending) > 0, err
		}
		if id == 0 {
			id = s.qaOrcSpirit(now, n, base)
		}
		if id == 0 && s.qaArrowReady(now, n, base) {
			id = 112
		}
		if id != 0 {
			err := s.action(packet{0x2f}.ints(id, 0).bytes(0), now)
			return len(s.pending) > 0, err
		}
	}
	if s.bartzCombatEnabled(n) {
		return s.bartzAttack(now, n)
	}
	if id := s.qaSecondStrike(now, n, base); id != 0 {
		err := s.partySkill(now, n.id, id)
		return len(s.pending) > 0 || s.closingOn != nil, err
	}
	for _, d := range base.skills {
		switch d.ID {
		case 3, 16, 29, 56, 70, 1177, 1090, 1147:
		case 100:
			if !s.qaPilot || !qaFirstLesson(base.class, d.ID) {
				continue
			}
		default:
			continue
		}
		w := d.Attack
		if d.disabled || w == nil || w.id != d.ID || w.rank <= 0 || w.rank != d.DisplayLevel || w.initial < 0 || w.cost <= 0 || w.hit <= 0 || now.Before(s.skillReuse[w.id]) || s.mp < w.initial || float64(s.mp-w.initial-w.cost) < base.mp*.25 {
			continue
		}
		if w.physical() && !s.canUsePhysical(now, w) {
			continue
		}
		if err := s.partySkill(now, n.id, d.ID); err != nil {
			return false, err
		}
		if len(s.pending) > 0 || s.closingOn != nil {
			return true, nil
		}
	}
	return false, nil
}

// The guest's own session encrypts and writes its frames.
func (s *play) partyMagic(msg packet) packet {
	if !s.worldBot || s.actor == nil || !s.inside {
		return msg
	}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if r := s.actor.roster(); r != nil {
		for _, a := range r.members {
			if !a.mapBot && s.peers[a.id].actor == a && a.view.Load().selectable(position(s.selected)) {
				g.partySend(a, msg)
			}
		}
	}
	return msg
}
