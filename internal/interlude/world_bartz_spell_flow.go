package interlude

import (
	"os"
	"slices"
	"time"
)

// SpellFlow.act retries after 160 ms. Here the ordinary hunt tick already
// selects ready alternatives first. Only defer its final melee click when
// a learned ranged spell is about to recover. Never queue a future cast.
func (s *play) bartzSpellFlow(now time.Time, n *npc) bool {
	if !s.worldBot || s.qaPilot || s.localMapBot || s.game.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_SPELL_FLOW") != "1" ||
		!s.bartzCombatEnabled(n) || !s.stockReady(now) || !s.actor.mapBot || !s.partyReady(now) || s.seat != nil || s.mount != 0 ||
		s.auto != nil || s.closingOn != nil || s.closingSpell != nil || s.managing || s.arrival != nil || s.errand != nil ||
		len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.controlled(now, true) || s.game.geo == nil {
		return false
	}
	class := classFamily(s.selected.ClassID)
	switch class {
	case 12, 13, 27, 40: // Sorcerer, Necromancer, Spellsinger, Spellhowler
	default:
		return false
	}
	if n.id <= 0 || s.target != n.id || s.visible[n.id] != n || !huntSpawn(n) || n.fieldOwner != 0 || n.control != nil || n.data.farm != nil || n.flagClan != 0 || n.mobileHire || s.bag().hasBow() {
		return false
	}
	for _, item := range s.bag() {
		if item.EquippedSlot >= 0 && item.CharacterID != s.actor.id {
			return false
		}
	}
	stats, _, _ := s.attributes()
	if !finitePositive(stats.hp) || !finitePositive(stats.mp) || s.health < .48*stats.hp || float64(s.mp) < .15*stats.mp || stats.fishingRod {
		return false
	}
	at, from := n.location(), position(s.selected)
	distance := distance3(from, at)
	if distance <= s.attackLimit(stats, n, nil) || distance > 2500 || !s.game.geo.huntSight(from, at) {
		return false
	}
	order, reserve := s.bartzCombatOrder(n, stats, class, distance), s.bartzCombatReserve(class)
	for _, d := range s.learned {
		until := s.skillReuse[d.ID]
		if left := until.Sub(now); left < time.Millisecond || left > 160*time.Millisecond || !slices.Contains(order, d.ID) {
			continue
		}
		// Evaluate availability at the existing deadline, without writing it.
		w := s.bartzStrikeReady(until, stats, d, reserve)
		if w == nil || w.physical() || w.power <= 0 || distance > s.attackLimit(stats, n, w) || !s.seeds.permits(w.id, until) {
			continue
		}
		s.game.mu.Lock()
		trading := s.actor.deal != nil
		s.game.mu.Unlock()
		return !trading && s.spellFlowTarget(n, now)
	}
	return false
}

func (s *play) spellFlowTarget(n *npc, now time.Time) bool {
	party := s.actor.roster()
	ally := func(a *participant) bool {
		return a == s.actor || party != nil && a != nil && a.roster() == party && party.contains(a.id)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || n.homePath != nil || n.stone(now) || n.victim != nil && !ally(n.victim) {
		return false
	}
	for a, value := range n.hate {
		if value > 0 && !ally(a) {
			return false
		}
	}
	for a, value := range n.damage {
		if value > 0 && !ally(a) {
			return false
		}
	}
	return true
}
