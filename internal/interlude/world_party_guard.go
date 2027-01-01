package interlude

import (
	"os"
	"time"
)

// Read the server's actual hate list. A selected NPC alone is not aggro.
func botEnemy(n *npc) *participant {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 {
		return nil
	}
	return n.enemy()
}

// Keep the server's hate table authoritative. The bot chooses a skill or
// a normal attack, never a victim or a synthetic amount of threat.
func (t *huntingParty) coverParty(now time.Time) error {
	t.coverTank = nil
	if len(t.members) < 2 || t.trip != nil {
		return nil
	}
	var tank, healer *play
	recovering := false
	for _, s := range t.members {
		if s.worldBot && s.health <= 0 {
			recovering = true
		}
		if s.health <= 0 || !s.worldBot {
			continue
		}
		switch fieldRole(s) {
		case 0:
			if tank == nil {
				tank = s
			}
		case 2:
			if healer == nil {
				healer = s
			}
		}
	}
	if tank == nil {
		t.coverMob = nil
		return nil
	}
	if tank.game.geo == nil || tank.controlled(now, false) || tank.actor.roster() == nil {
		return nil
	}
	var target *npc
	tactics := os.Getenv("L2SOLO_BARTZ_TACTICS") == "1"
	best, bestScore := 0, 0
	for _, n := range tank.visible {
		if n == nil || !n.monster() || n.raid != nil || n.castleGuard || n.castleTower || n.dwarfOwner != 0 {
			continue
		}
		a := botEnemy(n)
		if a == nil || a == tank.actor || a.roster() == nil || a.roster() != tank.actor.roster() || !t.allowed(n, now) || t.response.avoid(n, now) {
			continue
		}
		priority := 1
		if !a.mapBot {
			priority = 2
		}
		if healer != nil && a == healer.actor {
			priority = 3
		}
		score := 0
		if tactics {
			score = bartzRescueScore(tank, a, n, t.focus)
		}
		if priority > best || priority == best && (score > bestScore || score == bestScore && n.id < target.id) {
			target, best, bestScore = n, priority, score
		}
	}
	if n := t.coverMob; n != nil && tank.auto == n && n == t.focus && tank.partyReadyForHate(n) {
		t.coverTank = tank
		for _, s := range t.members {
			if s.auto == n && t.yieldDamage(s, n, now) {
				if err := s.stopAttack(); err != nil {
					return err
				}
			}
		}
	}
	if target == nil {
		// On return from death allow a short lead before damage dealers resume.
		if t.coverMob != nil && now.Before(t.coverUntil.Add(-2*time.Second)) {
			t.coverTank = tank
		}
		if tactics {
			return t.bartzHoldAggro(tank, now)
		}
		return nil
	}
	if best == 3 && target != t.focus {
		t.focus = target
		t.response.begin(target, t.members, now)
		for _, s := range t.members {
			if s.auto != nil && s.auto != target {
				if err := s.stopAttack(); err != nil {
					return err
				}
			}
		}
	}
	if tank.raising() || len(tank.move.path) > 0 || tank.closingOn != nil {
		return nil
	}
	skills := tank.base().skills
	order := [2]int32{28, 18}
	if tactics {
		for _, d := range skills {
			if w := tank.readyTaunt(d, 18, now); w != nil && tank.safeHateCount(now, w, target) >= 2 {
				order = [2]int32{18, 28}
				break
			}
		}
	}
	for _, id := range order {
		for _, d := range skills {
			w := tank.readyTaunt(d, id, now)
			if w == nil {
				continue
			}
			if id == 18 {
				if !tank.safeHateAura(now, w, target) {
					continue
				}
			} else if w.aura || w.reach <= 0 || distance3(position(tank.selected), target.location()) > float64(w.reach) || !tank.game.geo.canSeeTarget(position(tank.selected), target.location()) {
				continue
			}
			// Only yield damage when a usable provocation can actually land.
			if t.coverMob != target || now.After(t.coverUntil.Add(6*time.Second)) {
				t.coverMob = target
				t.coverUntil = now.Add(4 * time.Second)
			}
			if now.Before(t.coverUntil) {
				t.coverTank = tank
				for _, s := range t.members {
					if s != tank && s.auto == target {
						if err := s.stopAttack(); err != nil {
							return err
						}
					}
				}
			}
			if !tank.partyReady(now) {
				return tank.stopAttack()
			}
			if id == 18 {
				return tank.action(packet{0x2f}.ints(id, 0).bytes(0), now)
			}
			return tank.partySkill(now, target.id, id)
		}
	}
	// A healer's attacker is already the focus. While a bot is dead,
	// pulse returns through recoverMember before the normal focus attack.
	if recovering && best == 3 && !tank.qaPilot && tank.game.server.ID == 1 {
		return tank.engageMob(target, now)
	}
	if target != t.focus && tank.auto != target {
		if err := tank.stopAttack(); err != nil {
			return err
		}
		return tank.engageMob(target, now)
	}
	return nil
}

// Only throttle damage while the tank is actually building hate.
func (s *play) partyReadyForHate(n *npc) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	a := n.enemy()
	return n.hp > 0 && n.hate[s.actor] > 0 && a != nil && a.roster() != nil && a.roster() == s.actor.roster()
}

func (t *huntingParty) yieldDamage(s *play, n *npc, now time.Time) bool {
	tank := t.coverTank
	if tank == nil || s == tank || n != t.coverMob {
		return false
	}
	if now.Before(t.coverUntil.Add(-2 * time.Second)) {
		return true
	}
	if tank.auto != n {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	// Let each attacker resume independently after the tank builds a lead.
	return n.hate[s.actor] > 0 && n.hate[s.actor]*4 >= n.hate[tank.actor]*3
}

// An aura must not pull a neutral mob or interfere with another party.
func (s *play) safeHateAura(now time.Time, w *attackSkill, target *npc) bool {
	return s.safeHateCount(now, w, target) > 0
}

func (s *play) safeHateCount(now time.Time, w *attackSkill, target *npc) int {
	r := s.actor.roster()
	if w.id != 18 || !w.aura || w.area <= 0 || r == nil {
		return 0
	}
	found := false
	hits := s.spellTargets(nil, w, now, nil)
	for _, n := range hits {
		a := botEnemy(n)
		if n.raid != nil || n.castleGuard || n.dwarfOwner != 0 || a == nil || a.roster() != r {
			return 0
		}
		found = found || n == target
	}
	if !found {
		return 0
	}
	return len(hits)
}

// Break a repeat attack or an unlaunched buff, never a paid hit or revival.
func (t *huntingParty) emergency(now time.Time) error {
	for _, s := range t.members {
		if !s.worldBot || s.health <= 0 || s.actor == nil || s.actor.roster() == nil || fieldRole(s) != 2 {
			continue
		}
		r := s.actor.roster()
		if r == nil || s.auto == nil && len(s.pending) == 0 {
			continue
		}
		for _, a := range r.members {
			v := a.view.Load()
			if v == nil || v.dead || v.maxHP <= 0 || float64(v.hp) > .35*float64(v.maxHP) || !v.selectable(position(s.selected)) {
				continue
			}
			for _, d := range s.base().skills {
				w := d.Attack
				if w == nil || !w.peerShield() || w.id == 1013 || !finitePositive(w.heal) || d.disabled || s.mp < w.cost+w.initial || now.Before(s.skillReuse[w.id]) || distance3(position(s.selected), v.point) >= float64(w.reach) || !s.game.geo.canSeeTarget(position(s.selected), v.point) {
					continue
				}
				if len(s.pending) == 1 {
					h := s.pending[0]
					if h.launch && h.spell != nil && h.spell.peerShield() && h.spell.modifier != nil {
						if err := s.action(packet{0x37}.short(0), now); err != nil {
							return err
						}
						s.ready = now
					}
				}
				return s.stopAttack()
			}
		}
	}
	return nil
}

func (t *huntingParty) waitForRevival(now time.Time, dead *play) *play {
	if t.rescueID != dead.actor.id {
		t.rescueID = dead.actor.id
		t.rescueUntil = now.Add(4 * time.Second)
	}
	if !now.Before(t.rescueUntil) {
		return nil
	}
	for _, s := range t.members {
		if s.health <= 0 || s.peers[dead.actor.id].actor != dead.actor || s.actor.roster() == nil || s.actor.roster() != dead.actor.roster() || s.skillReuse[1016].After(t.rescueUntil) {
			continue
		}
		for _, d := range s.base().skills {
			if d.ID != 1016 || d.disabled || s.mp < d.Initial+d.Cost {
				continue
			}
			reach, ok := supportRank(d)
			if ok && distance3(position(s.selected), position(dead.selected)) <= float64(reach) && s.game.geo.canSeeTarget(position(s.selected), position(dead.selected)) {
				return s
			}
		}
	}
	return nil
}
