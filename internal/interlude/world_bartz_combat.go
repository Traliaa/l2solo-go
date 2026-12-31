package interlude

import (
	"os"
	"time"
)

func (s *play) bartzCombatEnabled(n *npc) bool {
	return s.worldBot && n != nil && n.data != nil && n.data.Type == "Monster" && n.raid == nil &&
		!n.castleGuard && !n.castleTower && n.dwarfOwner == 0 && os.Getenv("L2SOLO_BARTZ_COMBAT") == "1"
}

// Bartz-1000 ClassArts.cast. Test the reserve after both MP charges.
func (s *play) bartzCombatReserve(class int32) float64 {
	if s.actor.roster() != nil {
		switch class {
		case 15, 16, 17, 29, 30, 42, 43, 51, 52:
			return 55
		}
		if fieldRole(s) == 2 {
			return 55
		}
	}
	if bartzMage(class) {
		return 11
	}
	return 21
}

// MageSpells.single and MAIN, restricted to implemented single-target
// attacks. CT0's 1100 is a curse. Keep 1177 as the starter damage spell.
func (s *play) bartzCombatOrder(n *npc, stats template, class int32, distance float64) []int32 {
	if !bartzMage(class) {
		return []int32{16, 29, 3, 70}
	}
	var order [14]int32
	ids := order[:0]
	if distance < 145 && firstCaster(class) && botEnemy(n) == s.actor {
		ids = append(ids, 1172)
	}
	if s.health < stats.hp*.55 {
		return append(ids, 1234, 1147, 1230, 1235, 1239, 1148, 1245, 1175, 1178, 1090, 1177)
	}
	return append(ids, 1230, 1235, 1239, 1148, 1234, 1245, 1175, 1178, 1090, 1147, 1177)
}

func (s *play) bartzHasArrows() bool {
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && v.def.bow {
			return s.bag().arrowFor(v.def.grade) != nil
		}
	}
	return false
}

func (s *play) bartzStrikeReady(now time.Time, stats template, d skillDefinition, reserve float64) *attackSkill {
	w := stats.castDefinition(d).Attack
	if d.disabled || w == nil || w.id != d.ID || w.rank <= 0 || w.rank != d.DisplayLevel || w.aura || w.area != 0 ||
		w.initial < 0 || w.cost <= 0 || w.hit <= 0 || w.reach <= 0 || w.reuse <= 0 || now.Before(s.skillReuse[w.id]) ||
		s.health-float64(w.hpCost) < .25*stats.hp || s.mp < w.initial || s.mp-w.initial < w.cost ||
		float64(s.mp-w.initial-w.cost)*100 < reserve*stats.mp {
		return nil
	}
	if w.consumeID != 0 && (w.consumeCount <= 0 || s.count(w.consumeID) < w.consumeCount) {
		return nil
	}
	if w.physical() {
		if stats.pSpeed <= 0 || s.physicalMuted(now) || !s.canUsePhysical(now, w) {
			return nil
		}
	} else if stats.mSpeed <= 0 {
		return nil
	}
	return w
}

// Use the normal CT0 skill request. A false result lets engageMob issue
// the ordinary attack, including bow pursuit and its ammunition transaction.
func (s *play) bartzAttack(now time.Time, n *npc) (bool, error) {
	if s.visible[n.id] != n || s.controlled(now, false) || s.auto != nil || s.closingOn != nil ||
		len(s.move.path) != 0 || len(s.move.remaining) != 0 || s.actor == nil || s.actor.match.Load() != nil {
		return false, nil
	}
	class := classFamily(s.selected.ClassID)
	n.mu.Lock()
	hp, maxHP := int64(n.hp), int64(n.maxHP)
	n.mu.Unlock()
	if hp <= 0 || maxHP <= 0 || !bartzMage(class) && hp*10 < maxHP {
		return false, nil
	}
	stats, _, _ := s.attributes()
	from, at := position(s.selected), n.location()
	distance := distance3(from, at)
	bow := s.bag().hasBow()
	var order []int32
	if bow {
		// RangedFire.shoot: leave finishing shots to the regular bow AI.
		if hp*100 < maxHP*35 || float64(s.mp) <= stats.mp*.4 || now.Before(s.bowReady) || !s.bartzHasArrows() {
			return false, nil
		}
		order = []int32{19, 101, 56}
	} else {
		order = s.bartzCombatOrder(n, stats, class, distance)
		if id := s.qaSecondStrike(now, n, stats); id != 0 {
			order = append([]int32{id}, order...)
		}
	}
	reserve := s.bartzCombatReserve(class)
	if !finitePositive(stats.mp) || !s.game.geo.huntSight(from, at) {
		return false, nil
	}
	// Prefer a usable alternative over closing to a short-range spell.
	// If every spell is too far, approach for the longest one instead
	// of making a wizard run into melee. Archers use CT0 bow follow.
	var approach int32
	bestReach := s.attackLimit(stats, n, nil)
	for _, id := range order {
		for i := range stats.skills {
			if stats.skills[i].ID != id {
				continue
			}
			w := s.bartzStrikeReady(now, stats, stats.skills[i], reserve)
			if w == nil {
				continue
			}
			reach := s.attackLimit(stats, n, w)
			if distance > reach {
				if !bow && reach > bestReach && distance2(from, at) > reach {
					approach, bestReach = id, reach
				}
				continue
			}
			err := s.partySkill(now, n.id, id)
			if err != nil || len(s.pending) > 0 || s.closingOn != nil {
				return len(s.pending) > 0 || s.closingOn != nil, err
			}
		}
	}
	if approach != 0 {
		err := s.partySkill(now, n.id, approach)
		return len(s.pending) > 0 || s.closingOn != nil, err
	}
	return false, nil
}
