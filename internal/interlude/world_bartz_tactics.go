package interlude

import "time"

// Bartz-1000 TankAI.priority, used only inside an existing Interlude
// rescue tier. A wounded damage dealer never displaces a threatened healer.
func bartzRescueScore(tank *play, victim *participant, n, focus *npc) int {
	score := -int(distance2(position(tank.selected), n.location()) / 35)
	if n == focus {
		score += 25
	}
	if v := victim.view.Load(); v != nil && v.maxHP > 0 {
		score += int((1 - float64(v.hp)/float64(v.maxHP)) * 90)
	}
	return score
}

func (s *play) readyTaunt(d skillDefinition, id int32, now time.Time) *attackSkill {
	w := d.Attack
	if d.disabled || d.ID != id || w == nil || w.id != id || w.rank <= 0 || w.rank != d.DisplayLevel ||
		w.hate <= 0 || w.cost <= 0 || w.initial < 0 || w.hit <= 0 || w.reuse <= 0 ||
		int64(s.mp) < int64(w.initial)+int64(w.cost) || now.Before(s.skillReuse[id]) {
		return nil
	}
	return w
}

// TankAI.unstable: do not confuse unrelated attackers with teammates.
func bartzUnstable(n *npc, tank *participant) bool {
	r := tank.roster()
	if r == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	own := n.hate[tank]
	if n.hp <= 0 || own <= 0 || n.enemy() != tank {
		return false
	}
	for _, mate := range r.members {
		if mate == tank || mate.here.Load() == nil || mate.roster() != r {
			continue
		}
		if v := mate.view.Load(); v != nil && !v.dead && float64(n.hate[mate]) >= float64(own)*.78 {
			return true
		}
	}
	return false
}

// TankAI.defend and Tactics.pull: spend a defensive aura preemptively
// only on a safe pack already fighting the party. Rescue always goes first.
func (p *huntingParty) bartzHoldAggro(tank *play, now time.Time) error {
	n := p.focus
	if n == nil || tank.visible[n.id] != n || !tank.partyReady(now) || tank.closingOn != nil ||
		len(tank.move.path) > 0 || len(tank.move.remaining) > 0 || tank.mount != 0 ||
		now.Before(p.coverUntil) || !bartzUnstable(n, tank.actor) || !p.allowed(n, now) {
		return nil
	}
	for _, s := range p.members {
		if s.health <= 0 || s.raising() {
			return nil
		}
	}
	base := tank.base()
	if base.mp <= 0 || float64(tank.mp) <= base.mp*.22 {
		return nil
	}
	for _, d := range base.skills {
		w := tank.readyTaunt(d, 18, now)
		if w == nil || tank.safeHateCount(now, w, n) < 2 {
			continue
		}
		if err := tank.action(packet{0x2f}.ints(w.id, 0).bytes(0), now); err != nil {
			return err
		}
		if len(tank.pending) > 0 && tank.pending[0].spell == w {
			p.coverMob, p.coverTank, p.coverUntil = n, tank, now.Add(4*time.Second)
		}
		break
	}
	return nil
}
