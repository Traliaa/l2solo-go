// CT0 Area, LocationUtil.checkIfInRange and Creature.onMagicLaunchedTimer.
// The cast owns a fixed set of sessions. Re-entry and resurrection invalidate it.
package interlude

import "time"

func withinMonsterArea(center, other *peerView, radius int32) bool {
	return distance3(center.point, other.point) <= float64(radius+int32(center.radius)+int32(other.radius))
}

func (s *play) monsterAreaTargets(n *npc, w *attackSkill) []knownPeer {
	s.publishPeer()
	center := s.actor.view.Load()
	from := n.location()
	var targets []knownPeer
	if monsterDotSpecs[w.id].target != "AURA" || distance3(from, center.point) <= float64(w.area) {
		targets = append(targets, knownPeer{actor: s.actor, view: center})
	}
	for _, peer := range s.peers {
		v := peer.actor.view.Load()
		if peer.actor == s.actor || v == nil || v.dead || v.generation != peer.view.generation || !nearCell(cellID(from), cellID(v.point)) ||
			!s.game.geo.canSeeTarget(from, v.point) {
			continue
		}
		// Aura is centered on the caster without collision padding.
		if monsterDotSpecs[w.id].target == "AURA" {
			if distance3(from, v.point) > float64(w.area) {
				continue
			}
		} else if !withinMonsterArea(center, v, w.area) {
			continue
		}
		targets = append(targets, knownPeer{actor: peer.actor, view: v})
	}
	return targets
}

func (peer knownPeer) areaView() *peerView {
	v := peer.actor.view.Load()
	if v == nil || v.dead || v.generation != peer.view.generation || peer.actor.here.Load() == nil {
		return nil
	}
	return v
}

// Called under npc.mu by the first observer reaching each deadline. Other
// sessions receive packets and effects through their own synchronized inbox.
func (s *play) finishAreaPoison(n *npc, now time.Time, roll func(int32) int32) []packet {
	w, m := n.magic.spell, n.magic
	if !m.checked {
		if now.Before(n.ready.Add(-shieldFlight)) {
			return nil
		}
		from := n.location()
		kept := m.targets[:0]
		for _, peer := range m.targets {
			v := peer.areaView()
			if v != nil && s.monsterLaunchTarget(n, from, v.point) {
				kept = append(kept, peer)
			}
		}
		clear(m.targets[len(kept):])
		m.targets = kept
		if len(kept) == 0 {
			owner := m.target
			m.target = nil
			if owner == s.actor {
				return []packet{packet{0x49}.ints(n.id)}
			}
			return nil
		}
		m.checked = true
		msg := packet{0x76}.ints(n.id, w.id, w.rank, int32(len(kept)))
		for _, peer := range kept {
			msg = msg.ints(peer.actor.id)
		}
		for _, peer := range kept {
			q := &peer.actor.shields
			q.mu.Lock()
			if peer.areaView() != nil {
				// stream.send copies into a per-recipient frame before writing.
				q.launch = append(q.launch, msg)
			}
			q.mu.Unlock()
		}
	}
	if now.Before(n.ready) {
		return nil
	}
	m.recover(now, n.data.maxMonsterMP(s.game.mods), n.data.Stats.HP.MPRegen)
	m.spend(now, w.cost)
	for _, peer := range m.targets {
		q := &peer.actor.shields
		q.mu.Lock()
		if v := peer.areaView(); v != nil && float64(roll(100)) < w.monsterChance(n.data, s.game.mods, template{level: v.level, con: v.con, men: v.men, mDef: v.mDef}) {
			q.enqueue(now, shieldDelivery{w.dotEffect(now), n.id})
		}
		q.mu.Unlock()
	}
	m.resolved = now
	m.target, m.targets = nil, nil
	return nil
}
