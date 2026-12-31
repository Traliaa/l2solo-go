// CT0 One, PlayerAI.thinkCast, CreatureAI.maybeMoveToPawn and Creature cast timers.
package interlude

import (
	"math"
	"sync"
	"time"
)

// Keep one winner per abnormal group until
// the recipient's next tick. No foreign session writes its boosts or stream.
type shieldDelivery struct {
	witness  *witnessCast
	recharge *attackSkill
	petHeal  *summonHealing
	gate     *partyCall
	mirage   int32
	balance  *lifeDelta
	restore  int32
	hit      *areaImpact
	herbEffect
	from      int32
	announced bool
}
type shieldInbox struct {
	witness       *witnessCast
	witnessAmount float64
	launch        []packet
	mu            sync.Mutex
	bleed         int32
	cure          int32
	healing       float64
	pending       []shieldDelivery
}

func (a *participant) publishView(v *peerView) {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	if v == nil || v.dead {

		a.shields.launch = nil
		// The player's death does not invalidate a living summon.
		pending := a.shields.pending
		a.shields.pending = nil
		if v != nil && !v.petDead && v.pet.id != 0 {
			for _, d := range pending {
				if d.petHeal != nil && d.petHeal.id == v.pet.id {
					a.shields.pending = append(a.shields.pending, d)
				}
			}
		}
		a.shields.healing = 0
		a.shields.witness = nil
		a.shields.cure = 0
		a.shields.bleed = 0
	}
	a.view.Store(v)
	if v == nil || !v.dead {
		a.raise.Store(nil)
	}
}
func (q *shieldInbox) take() ([]packet, []shieldDelivery) {
	q.mu.Lock()
	defer q.mu.Unlock()
	launch, b := q.launch, q.pending
	q.launch, q.pending = nil, nil
	return launch, b
}

type shieldApproach struct {
	servitorID int32
	peer       knownPeer
	spell      *attackSkill
}

func (w *attackSkill) peerShield() bool {
	if w == nil || w.rank < 1 {
		return false
	}
	if w.cure > 0 {
		return w.id == 1012 || w.id == 1020
	}
	if w.heal > 0 {
		return w.id == 1013 || w.id == 1401 || w.id == 1011 || w.id == 1015 || w.id == 1217 || w.id == 1218 || w.id == 262
	}
	if w.id == 1410 || w.id == 341 || w.id == 1409 {
		return w.rank == 1
	}
	if w.modifier == nil {
		return false
	}
	if memberBlessing(w.id) {
		return w.rank == 1
	}
	if protection(w.id) {
		return w.rank == 1 && w.modifier.group == protectionGroup(w.id)
	}
	if seedSpell(w.id) {
		return w.rank == 1 && w.modifier.group == "HOLY_ATTACK"
	}
	if line := secondBoon(w.id); line.ranks > 0 {
		enchanted := enchantableBoon(w.id) && (w.rank >= 101 && w.rank <= 130 || w.rank >= 141 && w.rank <= 170)
		return (w.rank <= line.ranks || enchanted) && w.modifier.group == line.group
	}
	switch w.id {
	case 1323:
		return w.rank == 1 && w.modifier.group == "PRESERVE_ABNORMAL"
	case 1068:
		return w.rank >= 1 && w.rank <= 3 && w.modifier.group == "PA_UP"
	case 1040:
		return w.rank >= 1 && w.rank <= 3 && w.modifier.group == "PD_UP"
	case 1010:
		return w.rank == 1 && w.modifier.group == "PD_UP"
	case 1243:
		return w.rank <= 6 && w.modifier.group == "SHIELD_PROB_UP"
	case 1304:
		return w.rank <= 3 && w.modifier.group == "SHIELD_DEFENCE_UP"
	}
	return false
}

func (s *play) shieldView(peer knownPeer, w *attackSkill) *peerView {
	if peer.actor == nil || s.target != peer.actor.id {
		return nil
	}
	return s.knownShieldView(peer, w)
}

// The player must still be selected during approach and cast initiation.
// Once Heal starts, only the captured participant can receive it.
func (s *play) shieldImpactView(h impact) *peerView {
	if h.capturedPlayerHeal() {
		return s.knownShieldView(h.recipient, h.spell)
	}
	return s.shieldView(h.recipient, h.spell)
}

func (s *play) knownShieldView(peer knownPeer, w *attackSkill) *peerView {
	if peer.actor == nil || peer.view == nil || peer.actor == s.actor || s.peers[peer.actor.id].actor != peer.actor ||
		!w.peerShield() || s.game.geo == nil {
		return nil
	}
	if s.worldBot || memberBlessing(w.id) {
		if r := s.actor.roster(); r == nil || peer.actor.roster() != r {
			return nil
		}
	}
	v := peer.actor.view.Load()
	if !v.selectable(position(s.selected)) || v.generation != peer.view.generation || w.id == 1013 && v.knowsRecharge {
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
			s.shieldWalk = &shieldApproach{peer: peer, spell: w}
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
	if walk.servitorID != 0 {
		t, _, _ := s.attributes()
		for _, d := range t.skills {
			if !d.disabled && d.ID == walk.spell.id && d.Attack != nil && d.Attack.rank == walk.spell.rank {
				walk.spell = t.castDefinition(d).Attack
				return s.startServitorBoon(now, t, walk, true)
			}
		}
		s.shieldWalk = nil
		return s.send(s.stopMoving(), packet{37})
	}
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
	v := s.shieldImpactView(h)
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
	if h.spell.id == 1409 {
		q.pending = append(q.pending, shieldDelivery{restore: 1409, from: s.selected.ObjectID})
		return true
	}
	b := h.spell.buff(now)
	if h.spell.id == 1410 {
		b.reviver = s.selected.Name
	}
	return q.enqueue(now, shieldDelivery{herbEffect: b, from: s.selected.ObjectID, announced: h.announced})
}

// Caller holds q.mu. Effects from NPCs and players share stacking rules.
func (q *shieldInbox) enqueue(now time.Time, next shieldDelivery) bool {
	b := next.herbEffect
	for i := len(q.pending) - 1; i >= 0; i-- {
		old := q.pending[i]
		if old.petHeal != nil || old.recharge != nil || old.gate != nil || old.mirage != 0 || old.hit != nil || old.restore != 0 || old.balance != nil {
			break
		}
		if seedSpell(b.id) || old.group != b.group {
			continue
		}
		if forceEffect(b.id) && old.id == b.id && now.Before(old.until) && old.level >= b.level {
			return true
		}
		if !now.Before(old.until) || old.priority < b.priority || old.priority == b.priority && !old.until.After(b.until) {
			q.pending[i] = next
		}
		return true
	}
	q.pending = append(q.pending, next)
	return true
}
