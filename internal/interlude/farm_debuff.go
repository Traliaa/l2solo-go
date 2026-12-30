package interlude

import (
	"fmt"
	"math"
	"time"
)

func farmDebuff(id int32) bool { return id >= 5196 && id <= 5199 }

func (d skillDefinition) farmAttack() (farmSpell, error) {
	group := [...]string{"ATTACK_TIME_UP", "PD_DOWN", "SPEED_DOWN", "MD_DOWN"}[d.ID-5196]
	if d.Mode != "A2" || d.TargetKind != "ONE" || d.Group != group || d.Property != "MEN" || d.Debuff != "true" || d.MagicKind != "1" || d.Ranks != "3" || d.DisplayLevel < 1 || d.DisplayLevel > 3 {
		return farmSpell{}, fmt.Errorf("invalid ONE debuff")
	}
	w, err := d.monsterDot(monsterDotSpec{"ONE", group, "", "MEN", true})
	if err != nil {
		return farmSpell{}, err
	}
	w.cleansable, w.reflectable = d.CanDispel != "false", true
	h := w.dotEffect(time.Time{})
	h.until = time.Time{}
	h.hit, h.reuse = w.hit, w.reuse
	if d.ID == 5197 {
		h.stat = "pDef"
	}
	if d.ID == 5199 {
		h.stat = "mDef"
	}
	return farmSpell{herbEffect: h, attack: w, reach: w.reach, escape: w.escape, initial: w.initial, cost: w.cost}, nil
}

// AttackableAI may initiate a LONG_RANGE spell when the beast itself
// was hit. Only the session owning the beast drives its shared MP and reuse.
func (s *play) farmDefend(b *trainedBeast, now time.Time) []packet {
	n := b.n
	n.mu.Lock()
	target := n.farmAggressor
	if target == nil || n.enemy() != target.actor {
		n.mu.Unlock()
		return nil
	}
	n.mu.Unlock()
	if s.pathRoll(100) >= 7+s.pathRoll(9) {
		return nil
	}
	spells := n.data.farm.attacks
	return s.beginFarmAttack(b, *target, spells[s.pathRoll(len(spells))], now)
}

// TamedBeast.onOwnerGotAttacked instead checks the exact active skill ID.
// This callback cannot seed a curse, even if another skill has the same group.
func (s *play) farmRetaliate(attacker *participant, now time.Time) []packet {
	if attacker == nil || s.career == nil || s.career.trained == nil || !s.ownsCharacter() || s.health < .8*s.base().hp {
		return nil
	}
	b := s.career.trained
	peer := s.peers[attacker.id]
	if peer.actor != attacker || peer.view == nil || b.spell.id != 0 || !b.nearOwner(position(s.selected)) {
		return nil
	}
	v := peer.areaView()
	if v == nil {
		return nil
	}
	for _, w := range b.n.data.farm.attacks {
		if v.farmExpiry[w.id-5196] > now.UnixNano() && s.pathRoll(3) == 0 {
			if out := s.beginFarmAttack(b, peer, w, now); len(out) > 0 {
				return out
			}
		}
	}
	return nil
}

// The pet has no independent entry in peers. Check both the last
// advertised companion and the master's current summon before delivery.
func (s *play) visibleFarmPet(p *participant) bool {
	master := p.master
	current := master.view.Load()
	if current == nil || current.dead || current.petDead || current.companion != p || current.pet.id != p.id ||
		p.here.Load() == nil || master.here.Load() == nil || master.match.Load() != nil {
		return false
	}
	if master == s.actor {
		return s.career != nil && s.career.pet.actor == p && s.pet.id == p.id && !s.petDead()
	}
	known := s.peers[master.id]
	return known.actor == master && known.view != nil && known.view.generation == current.generation && known.view.companion == p && !known.view.petDead && known.view.pet.id == p.id
}

func (s *play) farmVictim(peer knownPeer) *peerView {
	if peer.actor == nil || peer.view == nil {
		return nil
	}
	if peer.actor.master != nil {
		if s.seat != nil || !s.visibleFarmPet(peer.actor) {
			return nil
		}
	} else if peer.actor != s.actor && s.peers[peer.actor.id].actor != peer.actor {
		return nil
	}
	v := peer.areaView()
	if v == nil || v.farmProtected || v.seat != peer.view.seat || v.seat != peer.actor.match.Load() ||
		(s.seat != nil && (s.seat.opponent != peer.actor || s.actor.match.Load() != s.seat)) ||
		(v.seat != nil && v.seat.opponent != s.actor) {
		return nil
	}
	return v
}

func (n *npc) farmSilenced(now time.Time) bool {
	n.tickCurses(now)
	for _, key := range []string{"SLEEP", "STUN", "PARALYZE", "SILENCE", "SILENCE_ALL"} {
		if now.Before(n.curses[key].until) {
			return true
		}
	}
	return n.hp <= 0 || n.resolving || n.stone(now)
}

func (s *play) beginFarmAttack(b *trainedBeast, peer knownPeer, w farmSpell, now time.Time) []packet {
	v := s.farmVictim(peer)
	owner := s.actor.view.Load()
	n := b.n
	if b.owner != s.actor || owner == nil || owner.dead || v == nil || !s.careerOwns(n, 631, now) || distance3(n.location(), v.point) >= float64(w.reach) {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.farmSilenced(now) {
		return nil
	}
	return s.castFarmAt(b, w, now, peer, v.point)
}

func (s *play) tickFarmAttack(b *trainedBeast, now time.Time) error {
	n, peer, w := b.n, b.victim, b.spell
	if s.ownsCharacter() && s.farmAttackValid(b, now) {
		if now.Before(b.ready) {
			return nil
		}
		b.spell, b.victim = farmSpell{}, knownPeer{}
		b.mana.spend(now, w.cost)
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.farmSilenced(now) {
			return nil
		}
		q := &peer.actor.shields
		q.mu.Lock()
		defer q.mu.Unlock()
		v := s.farmVictim(peer)
		if v == nil {
			return nil
		}
		t := template{traits: v.traits, level: v.level, con: v.con, men: v.men, mDef: v.mDef}
		if n.acceptDebuff(w.attack, t, s.game.mods, now, func(limit int32) int32 { return int32(s.pathRoll(int(limit))) }) {
			w.until = now.Add(w.duration)
			q.enqueue(now, shieldDelivery{herbEffect: w.herbEffect, from: n.id, announced: true})
		}
		return nil
	}
	b.spell, b.victim = farmSpell{}, knownPeer{}
	msg := packet{0x49}.ints(n.id)
	s.queueVisual(msg, nil, n, peer.actor)
	return s.send(msg)
}

func (s *play) farmAttackValid(b *trainedBeast, now time.Time) bool {
	owner := s.actor.view.Load()
	v := s.farmVictim(b.victim)
	if owner == nil || owner.dead || owner.generation != b.generation || v == nil {
		return false
	}
	n := b.n
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.farmSilenced(now) {
		return false
	}
	from := n.location()
	return distance3(from, v.point) < float64(b.spell.escape)+math.Trunc(n.data.Radius.Value) && s.game.geo.canSeeTarget(from, v.point)
}
