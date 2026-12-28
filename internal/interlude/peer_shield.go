// CT0 One, PlayerAI.thinkCast, CreatureAI.maybeMoveToPawn and Creature cast timers.
package interlude

import (
	"math"
	"sync"
	"time"
)

// Both supported ranks share PD_UP and duration. Keep the winning effect until
// the recipient's next tick. No foreign session writes its boosts or stream.
type shieldDelivery struct {
	herbEffect
	from int32
}
type shieldInbox struct {
	mu      sync.Mutex
	pending *shieldDelivery
}

func (a *participant) publishView(v *peerView) {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	if v == nil || v.dead {
		a.shields.pending = nil
	}
	a.view.Store(v)
}
func (q *shieldInbox) take() *shieldDelivery {
	q.mu.Lock()
	defer q.mu.Unlock()
	b := q.pending
	q.pending = nil
	return b
}

type shieldApproach struct {
	peer  knownPeer
	spell *attackSkill
}

func (s *play) shieldView(peer knownPeer, w *attackSkill) *peerView {
	if peer.actor == nil || peer.view == nil || peer.actor == s.actor || s.target != peer.actor.id || s.peers[s.target].actor != peer.actor ||
		w.rank != 1 || (w.id != 1010 && w.id != 1040) || w.modifier == nil || w.modifier.group != "PD_UP" || s.game.geo == nil {
		return nil
	}
	v := peer.actor.view.Load()
	if !v.selectable(position(s.selected)) || v.generation != peer.view.generation {
		return nil
	}
	return v
}

func (s *play) startPeerShield(now time.Time, t template, w *attackSkill, peer knownPeer) error {
	v := s.shieldView(peer, w)
	from := position(s.selected)
	if v == nil || !s.canCastModifier(now, t, w) || !s.game.geo.canSeeTarget(from, v.point) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	reach := float64(w.reach) + t.radius[s.selected.Sex] + v.radius
	if distance2(from, v.point) >= reach {
		if move := s.approach(v.point, math.Nextafter(reach, 0), true, now); move != nil {
			s.shieldWalk = &shieldApproach{peer, w}
			s.destination = v.point
			return s.send(move)
		}
		return s.send(s.stopMoving(), packet{37})
	}
	if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	peer.view = v
	return s.castAt(now, nil, t, w, peer)
}

func (s *play) followShield(now time.Time) error {
	walk := s.shieldWalk
	v := s.shieldView(walk.peer, walk.spell)
	if v == nil || s.health <= 0 {
		s.shieldWalk = nil
		return s.send(s.stopMoving(), packet{37})
	}
	if v.point == s.destination && (len(s.move.path) > 0 || len(s.move.remaining) > 0) {
		return nil
	}
	s.shieldWalk = nil
	t, _, _ := s.attributes()
	if !s.canCastModifier(now, t, walk.spell) || !s.game.geo.canSeeTarget(position(s.selected), v.point) {
		return s.send(s.stopMoving(), packet{37})
	}
	return s.startPeerShield(now, t, walk.spell, walk.peer)
}

const shieldFlight = 400 * time.Millisecond

// Creature.onMagicLaunchedTimer checks escape and sight before onMagicHitTimer.
// The caster owns one pending spell, so no additional timer goroutine is needed.
func (s *play) launchShield(h impact) error {
	v := s.shieldView(h.recipient, h.spell)
	c := s.selected
	from := position(c)
	radius := s.game.classes[c.ClassID].radius[c.Sex]
	if s.health <= 0 || v == nil || distance3(from, v.point) >= float64(h.spell.escape)+radius ||
		h.checkSight && !s.game.geo.canSeeTarget(from, v.point) {
		return s.send(packet{0x49}.ints(c.ObjectID))
	}
	h.launch = false
	h.at = h.at.Add(shieldFlight)
	s.pending = []impact{h}
	return nil
}

func (s *play) deliverShield(now time.Time, h impact) bool {
	peer := h.recipient
	q := &peer.actor.shields
	q.mu.Lock()
	defer q.mu.Unlock()
	if s.shieldView(peer, h.spell) == nil {
		return false
	}
	b := h.spell.buff(now)
	if q.pending == nil || !q.pending.until.After(b.until) {
		q.pending = &shieldDelivery{b, s.selected.ObjectID}
	}
	return true
}
