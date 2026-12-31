package interlude

import (
	"os"
	"time"
)

const clanRoutineFlag = "L2SOLO_BARTZ_CLAN_ROUTINE"
const clanRoutineReply = "[Бот] Сейчас на охоте. Напиши после боя."

// CircleInvite.routine/farming. Permit only the interval between physical
// hits on a single ordinary monster. Keep all other clan interest gates.
// The CT0 offense clock covers PvE too. Duels, siege roles and PK history
// are checked independently; there is no separate live karma field.
func (s *play) bartzClanRoutineLocked(now time.Time) bool {
	a, n := s.actor, s.auto
	if n == nil || s.game.server.ID != 1 || os.Getenv(clanRoutineFlag) != "1" ||
		!s.ownsCharacter() || !s.worldBot || s.qaPilot || s.localMapBot || !a.mapBot || !s.bartzClanAccount() || s.activeSlot != 0 ||
		a.roster() != nil || a.cc != nil || a.pendingInvite.Load() || a.match.Load() != nil || s.seat != nil || s.spectator.group != nil ||
		s.selected.PkKills != 0 || a.pkChanged.Load() || a.field.Load() != nil || s.inSiege(s.battlefield) || s.raidPenalty != 0 ||
		!s.partyIdle() || s.controlled(now, true) || s.closingOn != nil || s.closingSpell != nil || s.approaching != 0 || s.arrival != nil ||
		len(s.move.path) != 0 || len(s.move.remaining) != 0 || len(s.move.clickTail) != 0 || s.mount != 0 || s.fishingSession != nil ||
		s.botQuarry != nil && s.botQuarry != n || s.managing || s.store != nil || s.storeMenu != 0 || s.stall != nil || s.errand != nil || s.bazaar.visit != nil ||
		a.offenseUntil.Load() <= now.UnixNano() || s.target != n.id || n.id <= 0 || s.visible[s.target] != n ||
		n.data == nil || !huntSpawn(n) || n.data.farm != nil || n.fieldOwner != 0 || n.control != nil || n.mobileHire || n.flagClan != 0 {
		return false
	}
	hp := s.base().hp
	if !(hp > 0 && s.health >= .8*hp && s.health <= hp) {
		return false
	}
	// Never wait on NPC locks under Game.mu. Unlike enemy(), this read
	// does not prune threats, choose a new victim or change any combat state.
	for _, other := range s.visible {
		if other == nil || other.data == nil {
			return false
		}
		if other == n || !other.monster() {
			continue
		}
		if !other.mu.TryLock() {
			return false
		}
		danger := other.hp > 0 && (other.victim == a || other.attackTarget == a.id || other.hate[a] > 0 || other.focus.owner == a || other.magic != nil && other.magic.target == a)
		other.mu.Unlock()
		if danger {
			return false
		}
	}
	if !n.mu.TryLock() {
		return false
	}
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || n.homePath != nil || n.scriptedHate != 0 || n.rights.channel != nil || n.stone(now) ||
		n.attackTarget != a.id || n.hate[a] <= 0 || n.victim != nil && n.victim != a || n.magic != nil && n.magic.target != nil && n.magic.target != a ||
		n.spoil != nil && n.spoil.owner != a.id || distance3(position(s.selected), n.location()) > 900 {
		return false
	}
	for peer, hate := range n.hate {
		if peer != a && hate > 0 {
			return false
		}
	}
	for peer, damage := range n.damage {
		if peer != a && damage > 0 {
			return false
		}
	}
	return true
}
