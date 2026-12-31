package interlude

import (
	"os"
	"time"
)

const deskFollowFlag = "L2SOLO_BARTZ_FOLLOW"

// Keep the evidence for one Journey target only. The ordinary CT0 reward
// transaction and observeBartzPull remain the sole award and memory paths.
type deskFollow struct {
	rally        deskJourney
	target       *npc
	xp           [3]int64
	started, won time.Time
}

func (p *huntingParty) startDeskFight(now time.Time) {
	j := p.formation.journey
	if j == nil || !now.Before(j.opening) || !lessonMonster(p.focus) || os.Getenv(deskFollowFlag) != "1" || !j.intact(p, now) {
		return
	}
	f := &deskFollow{rally: deskJourney{group: j.group, guard: j.guard, anchor: j.anchor, until: now.Add(90 * time.Second)}, target: p.focus, started: now}
	for i, s := range p.members {
		f.xp[i] = officerXP(s)
	}
	p.formation.follow = f
}

// No death credit for losing focus, a despawn, an unrelated XP change,
// or an uncommitted kill. CT0 retains this spawn's damage until respawn.
func (f *deskFollow) victory(p *huntingParty) bool {
	n := f.target
	if n != p.focus || n.destroyed.Load() {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp != 0 || n.resolving || n.killUncertain {
		return false
	}
	hit, gained := false, false
	for i, s := range p.members {
		hit = hit || n.damage[s.actor] > 0
		gained = gained || officerXP(s) > f.xp[i]
	}
	return hit && gained
}

func (p *huntingParty) finishDeskFight(now time.Time) {
	f := p.formation.follow
	if now.Before(f.started) || !now.Before(f.rally.until) || os.Getenv(deskFollowFlag) != "1" || !f.rally.intact(p, now) ||
		f.rally.guard != nil && !publicPartyRole(f.rally.guard.selected.ClassID, "танк") {
		p.formation.follow = nil
		return
	}
	if !f.won.IsZero() {
		if now.Before(f.won) || p.focus != nil {
			p.formation.follow = nil
		}
		return
	}
	if !f.victory(p) {
		p.formation.follow = nil
		return
	}
	f.won = now
	f.rally.until = now.Add(6 * regenPeriod)
}

// BotParty readiness after the opening rally. Check only after the
// regular care, pickup and regroup handlers have had their turn.
func (p *huntingParty) waitDeskFollow(now time.Time, override bool) bool {
	f := p.formation.follow
	if override || f.won.IsZero() || p.underAttack() {
		p.formation.follow = nil
		return false
	}
	wait := now.Before(f.won.Add(regenPeriod))
	f.rally.low, f.rally.high = maximumPlayerLevel, 0
	for _, s := range p.members {
		base := s.base()
		f.rally.low, f.rally.high = min(f.rally.low, base.level), max(f.rally.high, base.level)
		if distance3(position(s.selected), position(p.members[0].selected)) >= 480 {
			p.formation.follow = nil
			return false
		}
		medic := fieldRole(s) == 2 || publicPartyRole(s.selected.ClassID, "хил")
		if s.health < .66*base.hp || medic && float64(s.mp) < .15*base.mp || !s.partyReady(now) || s.controlled(now, false) ||
			s.actor.awaitingHeal() || now.Before(s.bowReady) || len(s.move.path) != 0 || len(s.move.remaining) != 0 {
			wait = true
		}
	}
	if wait {
		p.waitingParty = true
	}
	return wait
}

func (f *deskFollow) next(p *huntingParty, n *npc, now time.Time) bool {
	if n == f.target || !lessonMonster(n) || !bartzBand(f.rally.low, f.rally.high, n.data.Level) {
		return false
	}
	at := n.location()
	if distance3(at, f.rally.anchor) > 600 || distance3(at, position(p.members[0].selected)) > 550 || !freshLessonMonster(n, now) {
		return false
	}
	for _, s := range p.members {
		if s.visible[n.id] != n {
			return false
		}
	}
	return p.clearApproach(at)
}
