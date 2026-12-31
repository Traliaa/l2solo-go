package interlude

import (
	"os"
	"strings"
	"time"
)

// Captain.healing checks the known repertoire. An incoming healer must
// also be able to cast through an enabled CT0 party spell path now.
func (s *play) captainRole(now time.Time, ready bool) deskRole {
	class := s.selected.ClassID
	r := deskRole{tank: publicPartyRole(class, "танк"), damage: publicPartyRole(class, "дд")}
	if !publicPartyRole(class, "хил") && classFamily(class) != 17 {
		return r
	}
	base := s.base()
	for _, d := range s.learned {
		switch d.ID {
		case 1011, 1015, 1217, 1218, 1219, 1401, 1402:
		default:
			continue
		}
		if d.disabled || d.Attack == nil || d.Attack.id != d.ID || d.DisplayLevel < 1 || d.Attack.rank != d.DisplayLevel || !finitePositive(d.Attack.heal) {
			continue
		}
		if !ready || partyHeal(d.ID) && bartzGroupHealEnabled() && s.groupHealReady(now, base, d) {
			r.healing = true
			return r
		}
		for _, w := range s.aidSpells(now, base) {
			if w.id == d.ID && w.rank == d.DisplayLevel && (w.consumeID == 0 || s.count(w.consumeID) >= w.consumeCount) {
				r.healing = true
				return r
			}
		}
	}
	return r
}

// A CT0 trio has one local template: frontline, healer and damage.
// The role list is bounded, unique and shared by scoring and the notice.
type captainNeeds struct {
	tank, healing, damage bool
	low                   int32
}

func (p *huntingParty) captainNeeds(now time.Time) captainNeeds {
	n := captainNeeds{true, true, true, maximumPlayerLevel}
	for _, s := range p.members {
		r := s.captainRole(now, false)
		n.tank = n.tank && !r.tank
		n.healing = n.healing && !r.healing
		n.damage = n.damage && !r.damage
		n.low = min(n.low, s.actor.matchLevel())
	}
	return n
}

func (n captainNeeds) missing() string {
	var labels []string
	for _, slot := range []struct {
		needed bool
		role   string
		job    int32
	}{{n.healing, "хил", 16}, {n.tank, "танк", 5}, {n.damage, "ДД", 12}} {
		if slot.needed {
			label := slot.role
			if n.low >= 40 {
				label = bartzJobNames[slot.job]
			}
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, ", ")
}

// Captain.priority. CT0 has no HF5 Match tables. A direct role match is
// one fit unit, never an inferred future job or an invented friendship.
func (n captainNeeds) priority(r deskRole) int {
	fit := 0
	if n.tank && r.tank || n.damage && r.damage || n.healing && r.healing {
		fit = 1
	}
	if fit == 0 {
		return -1
	}
	score := 6 * fit
	if n.healing && r.healing {
		score += 240
	}
	if n.tank && r.tank {
		score += 130
	}
	return score
}

// Captain.eligible's RecruitDesk.open branch, after deskAvailable and
// inside the ordinary bounded scan. Never run a parallel invitation queue.
func (w *worldTrio) captainPriority(p *huntingParty, c *play, now time.Time) int {
	if len(p.members) != 2 || p.captain != nil || p.waitingParty || w.captainExcluded(p) || p.members[0].actor.roster() == nil ||
		c.actor.roster() != nil || c.actor.offenseUntil.Load() > now.UnixNano() || c.captainRank(now) == 0 {
		return -1
	}
	for _, s := range p.members {
		if s.health < .66*s.base().hp || s.actor.awaitingHeal() {
			return -1
		}
	}
	return p.captainNeeds(now).priority(c.captainRole(now, true))
}

// Game.mu is held. Limit announcements to the incumbent bot teammate.
// Do not solicit nearby players or impersonate a human responder.
func (p *huntingParty) captainJoined(now time.Time) {
	lead, mate := p.members[0], p.members[1]
	line := "[Бот] На добор искали " + p.captainNeeds(now).missing() + ". Собираемся у ПЛ."
	lead.game.partySend(mate.actor, packet{0x4a}.ints(lead.actor.id, 3).text(lead.actor.name).text(line))
}

// Captain.respond gives a new arrival a short grace period before a pull.
func (p *huntingParty) captainWaiting(now time.Time, ordered *npc) bool {
	r := p.formation.captainGroup
	if p.captain != nil {
		r = p.captain.group
	} else if !now.Before(p.formation.captainUntil) || os.Getenv(captainFlag) != "1" {
		p.formation.captainGroup = nil
		return false
	}
	if r == nil || ordered != nil || p.focus != nil || p.members[0].actor.roster() != r || r.campOrder.Load() != nil || p.underAttack() {
		p.captain = nil
		p.formation.captainGroup = nil
		return false
	}
	return true
}
