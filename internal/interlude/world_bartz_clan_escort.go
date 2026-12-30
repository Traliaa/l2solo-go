package interlude

import (
	"slices"
	"time"
)

const clanEscortFlag = "L2SOLO_BARTZ_CLAN_ESCORT"

// ClanEscort.defend and Skirmish.incoming. This only redirects an idle
// expedition's next pull. Combat, aid, taunts and healer protection still
// run once in the normal hunting pulse.
func (w *worldTrio) clanEscort(r *bartzClanRun, now time.Time) bool {
	p := r.party
	if r.clan != r.leader.actor.clan.name || r.members != p.supplyMembers() || r.owners != p.supplyOwners() {
		return false
	}
	for _, s := range p.members {
		if s.game != w.g || !s.ownsCharacter() || !s.inside || !s.actor.worldHunter || s.actor.match.Load() != nil || s.errand != nil || s.localMapBot || s.qaPilot {
			return false
		}
	}
	if other := w.claims[p.focus]; other != nil && other != p {
		return false
	}
	// partyTick also calls the expiry check before attempting new plans.
	if now.Equal(r.checked) {
		return true
	}
	r.checked = now
	if r.escort != nil {
		if !now.Before(r.escortUntil) {
			return false
		}
		if _, ok := r.attacker(w, r.escort, now); ok {
			return true
		}
		// Never reclaim the original target from another party or while a
		// different threat, a pending hit or a pursuit still needs attention.
		if p.underAttack() || !p.canEscortSwitch() || !w.clanObjective(p, r.target, now) || !r.uncontested(r.target, now) {
			return false
		}
		w.escortFocus(p, r.target, now)
		r.escort = nil
		return true
	}
	if !r.uncontested(r.target, now) {
		return false
	}
	priority := p.priority(r.target, now)
	if priority == 0 {
		return false
	}
	if priority != 1 || !p.canEscortSwitch() {
		return true
	}
	var tank bool
	for _, s := range p.members {
		if fieldRole(s) == 0 {
			tank = true
		}
	}
	var best *npc
	bestHP, bestDist := 2., 0.
	for _, n := range r.leader.visible {
		if n == r.target || n == p.coverMob && now.Before(p.coverUntil) {
			continue
		}
		victim, ok := r.attacker(w, n, now)
		if !ok {
			continue
		}
		// coverParty already redirects the whole party to a healer's attacker.
		if tank && fieldRole(victim) == 2 {
			continue
		}
		hp := victim.health / max(1, victim.base().hp)
		if hp >= .65 {
			hp = 1
		}
		d := distance3(position(victim.selected), n.location())
		if best == nil || hp < bestHP || hp == bestHP && (d < bestDist || d == bestDist && n.id < best.id) {
			best, bestHP, bestDist = n, hp, d
		}
	}
	if best != nil {
		w.escortFocus(p, best, now)
		r.escort, r.escortUntil = best, now.Add(12*time.Second)
	}
	return true
}

func (p *huntingParty) canEscortSwitch() bool {
	if p.bartzAttackUnderway() {
		return false
	}
	for _, s := range p.members {
		if !s.partyIdle() || s.closingOn != nil || s.closingSpell != nil || s.arrival != nil {
			return false
		}
	}
	return true
}

func (w *worldTrio) escortFocus(p *huntingParty, n *npc, now time.Time) {
	if w.claims[p.focus] == p {
		delete(w.claims, p.focus)
	}
	p.focus = n
	p.response.begin(n, p.members, now)
	w.claims[n] = p
}

// Check participation before calling enemy(), which prunes disconnected
// actors. A pending swing, spoil or previous damage from outside vetoes it.
func (r *bartzClanRun) exclusiveLocked(n *npc, now time.Time) bool {
	if n.hp <= 0 || n.resolving || n.homePath != nil || n.rights.channel != nil || n.stone(now) || n.scriptedHate != 0 ||
		n.victim != nil && !slices.Contains(r.roster.members, n.victim) ||
		n.attackTarget != 0 && !slices.Contains(r.members[:], n.attackTarget) ||
		n.spoil != nil && !slices.Contains(r.members[:], n.spoil.owner) {
		return false
	}
	for a, v := range n.hate {
		if v > 0 && !slices.Contains(r.roster.members, a) {
			return false
		}
	}
	for a, v := range n.damage {
		if v > 0 && !slices.Contains(r.roster.members, a) {
			return false
		}
	}
	return true
}

func (r *bartzClanRun) uncontested(n *npc, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return r.exclusiveLocked(n, now)
}

func (r *bartzClanRun) attacker(w *worldTrio, n *npc, now time.Time) (*play, bool) {
	if n == nil || n.data == nil || !huntSpawn(n) || n.fieldOwner != 0 || n.control != nil || n.id <= 0 || r.party.response.avoid(n, now) ||
		w.claims[n] != nil && w.claims[n] != r.party {
		return nil, false
	}
	n.mu.Lock()
	if !r.exclusiveLocked(n, now) {
		n.mu.Unlock()
		return nil, false
	}
	a := n.enemy()
	n.mu.Unlock()
	if a == nil || r.party.priority(n, now) != 2 {
		return nil, false
	}
	var victim *play
	to := n.location()
	for _, s := range r.party.members {
		if s.actor == a {
			victim = s
		}
		from, level := position(s.selected), s.base().level
		if s.visible[n.id] != n || level+1 < n.data.Level || level > n.data.Level+3 || distance3(from, to) > 850 || absDelta(from.z, to.z) > 150 ||
			!w.g.geo.huntSight(from, to) || !w.g.geo.canMoveToTarget(from, to, geoPolicy{}) {
			return nil, false
		}
	}
	return victim, victim != nil
}
