// CT0 Area, LocationUtil.checkIfInRange and Creature.onMagicLaunchedTimer.
// The cast owns a fixed set of sessions. Re-entry and resurrection invalidate it.
package interlude

import "time"

func withinMonsterArea(center, other *peerView, radius int32) bool {
	return distance3(center.point, other.point) <= float64(radius+int32(center.radius)+int32(other.radius))
}

func (s *play) monsterAreaTargets(n *npc, w *attackSkill, pet *participant) []knownPeer {
	s.publishPeer()
	primary := s.actor
	if pet != nil {
		primary = pet
	}
	center := primary.view.Load()
	if center == nil {
		return nil
	}
	from := n.location()
	var targets []knownPeer
	add := func(a *participant) {
		if a == nil {
			return
		}
		v := a.view.Load()
		if v == nil || v.dead || a.here.Load() == nil {
			return
		}
		if a != primary && (!nearCell(cellID(from), cellID(v.point)) || !s.game.geo.canSeeTarget(from, v.point)) {
			return
		}
		if monsterDotSpecs[w.id].target == "AURA" {
			if distance3(from, v.point) > float64(w.area) {
				return
			}
		} else if !withinMonsterArea(center, v, w.area) {
			return
		}
		targets = append(targets, knownPeer{actor: a, view: v})
	}
	add(primary)
	if pet != nil {
		add(s.actor)
	} else {
		add(center.companion)
	}
	for _, peer := range s.peers {
		v := peer.actor.view.Load()
		if peer.actor == s.actor || v == nil || v.dead || v.generation != peer.view.generation {
			continue
		}
		add(peer.actor)
		if peer.view.companion == v.companion {
			add(v.companion)
		}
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
		notified := map[*participant]bool{}
		for _, peer := range kept {
			recipient := peer.actor
			if recipient.master != nil {
				recipient = recipient.master
			}
			if notified[recipient] {
				continue
			}
			notified[recipient] = true
			q := &recipient.shields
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
	if m.mp < float64(w.cost) {
		m.target, m.targets = nil, nil
		return nil
	}
	m.spend(now, w.cost)
	var counter monsterCounter
	if w.directPhysical() && w.reach <= 40 {
		counter = n.counterSource(now)
	}
	for _, peer := range m.targets {
		q := &peer.actor.shields
		q.mu.Lock()
		if v := peer.areaView(); v != nil {
			landed := w.curse != nil && n.acceptDebuff(w, template{traits: v.traits, level: v.level, con: v.con, men: v.men, mDef: v.mDef}, s.game.mods, now, roll)
			if monsterDotSpecs[w.id].instant != "" {
				q.pending = append(q.pending, shieldDelivery{hit: &areaImpact{counter: counter, at: now, source: n.id, from: n.location(), data: n.data, spell: w, weakness: n.weakness, until: n.weakUntil, landed: landed, attackDown: n.curses["ALL_ATTACK_DOWN"]}})
			} else if landed {
				q.enqueue(now, shieldDelivery{herbEffect: w.dotEffect(now), from: n.id})
			}
		}
		q.mu.Unlock()
	}
	m.resolved = now
	m.target, m.targets = nil, nil
	return nil
}
