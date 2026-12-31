package interlude

import "os"

const clanGuardFlag = "L2SOLO_BARTZ_CLAN_GUARD"

// CircleLife.free and Hunt.threatened. The world loop owns both sessions.
// A new AI target does not cancel a blow already aimed at the donor or PL.
// Check before visiting the keeper and on both warehouse permit checks.
func (f *bartzClanPledge) guardClear() bool {
	if os.Getenv(clanGuardFlag) != "1" {
		return true
	}
	return f.clanSafe()
}

func (f *bartzClanPledge) clanSafe() bool {
	return f.clanMembersSafe([]*play{f.leader, f.donor})
}

func (f *bartzClanPledge) clanMembersSafe(sessions []*play) bool {
	l, r := f.leader, f.roster
	g := l.game
	if g.server.ID != 1 || r == nil || len(r.members) != 3 || r.members[0] != l.actor {
		return false
	}
	for _, s := range sessions {
		if !s.bartzClanFree(f.now) || s.selected.PkKills != 0 || s.actor.pkChanged.Load() || s.actor.field.Load() != nil ||
			s.seat != nil || s.spectator.group != nil || s.closingSpell != nil || len(s.move.clickTail) != 0 || s.quote != nil {
			return false
		}
	}
	// No NPC lock or SQL during this roster check.
	g.mu.Lock()
	for _, a := range r.members {
		if a == nil || !a.mapBot || !a.worldHunter || g.chat[a] == nil || a.here.Load() == nil || a.roster() != r ||
			a.cc != nil || a.inRoom.Load() || a.looters.Load() != nil || a.pendingInvite.Load() || a.invite != nil && f.now.Before(a.invite.until) ||
			f.now.Before(a.clanInvite.until) || a.deal != nil || a.match.Load() != nil || a.field.Load() != nil {
			g.mu.Unlock()
			return false
		}
	}
	g.mu.Unlock()
	for _, s := range sessions {
		for _, n := range s.visible {
			if n == nil || n.data == nil {
				return false
			}
			if !n.monster() && n.data.Type != "RaidBoss" {
				continue
			}
			if !n.mu.TryLock() {
				return false
			}
			threatened := f.guardedThreatLocked(n)
			n.mu.Unlock()
			if threatened {
				return false
			}
		}
	}
	return true
}

// Read-only: enemy() prunes the hate table and thinkAttackTarget() changes
// AI intention. Neither belongs in a financial eligibility check.
func (f *bartzClanPledge) guardedThreatLocked(n *npc) bool {
	if n.hp <= 0 {
		return false
	}
	var top *participant
	highest := n.scriptedHate
	for actor, hate := range n.hate {
		if actor != nil && actor.here.Load() != nil && (hate > highest || hate == highest && top != nil && actor.id < top.id) {
			top, highest = actor, hate
		}
	}
	for _, a := range f.roster.members {
		at := a.here.Load()
		if at == nil {
			return true
		}
		from := at.point
		switch a {
		case f.leader.actor:
			from = position(f.leader.selected)
		case f.donor.actor:
			from = position(f.donor.selected)
		}
		if distance3(from, n.location()) > 1400 {
			continue
		}
		if n.victim == a || n.attackTarget == a.id || top == a || n.focus.owner == a || n.magic != nil && n.magic.target == a {
			return true
		}
		if n.casting != nil {
			if _, ok := n.casting.targets[a]; ok {
				return true
			}
		}
	}
	return false
}
