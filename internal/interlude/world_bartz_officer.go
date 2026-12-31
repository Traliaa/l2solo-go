package interlude

import (
	"os"
	"time"
	"weak"
)

const officerFlag = "L2SOLO_BARTZ_OFFICER"

func (w *worldTrio) officerEnabled() bool {
	return !w.qa && w.g != nil && w.g.server.ID == 1 && bartzMemoryEnabled() && os.Getenv(officerFlag) == "1"
}

// Standing.Link is directional. Keep character evidence across changes
// of party but never transfer it to a new clan or another owner.
type officerKey struct {
	clan, subject, witness int32
	name, user, peer       string
}

func officerPair(s, b *play) officerKey {
	return officerKey{s.actor.clan.id, s.actor.id, b.actor.id, s.actor.clan.name, s.user, b.user}
}

type officerLink struct {
	trust, delves, leads, wins, aids, kills, deaths int
	last, trip, help, review                        time.Time
}

func (l officerLink) value(now time.Time) int {
	fade := max(0, int(now.Sub(l.last)/(24*time.Hour))-14)
	if l.trust < 0 {
		return min(0, l.trust+fade)
	}
	return max(0, l.trust-fade)
}
func (l *officerLink) add(now time.Time, delta int) {
	l.trust = max(-60, min(100, l.value(now)+delta))
	l.last = now
}
func (l *officerLink) victory(now time.Time, lead, raid, rescue bool) {
	if rescue && now.Sub(l.help) >= 90*time.Second {
		l.help = now
		l.aids++
		l.add(now, 4)
	}
	l.kills++
	if !raid && !lead && l.kills < 2 {
		return
	}
	l.kills = 0
	if now.Sub(l.trip) < 2*time.Minute {
		return
	}
	l.trip = now
	l.delves++
	delta := 2
	if raid {
		delta = 5
		l.wins++
	}
	if lead {
		delta += 2
		l.leads++
	}
	l.add(now, delta)
}
func (l *officerLink) loss(now time.Time) {
	l.deaths++
	if l.deaths < 2 {
		return
	}
	l.deaths = 0
	if now.Sub(l.review) >= 6*time.Minute {
		l.review = now
		l.add(now, -3)
	}
}

type officerBook struct {
	links   map[officerKey]officerLink
	fights  map[int32]*officerFight
	next    time.Time
	offered map[[2]int32]time.Time
}

type officerFight struct {
	target    *npc
	roster    weak.Pointer[partyRoster]
	ids       [3]int32
	clan      int32
	name      string
	xp        [3]int64
	damage    [3]int64
	protected [3]bool
	raid      bool
	start     time.Time
}

func officerXP(s *play) int64 {
	xp := s.selected.Xp
	if a := s.actor.progress.Load(); a != nil {
		xp = max(xp, a.Xp)
	}
	return xp
}

func (w *worldTrio) officerBot(s *play) bool {
	return s != nil && s.game == w.g && s.worldBot && !s.localMapBot && !s.qaPilot && s.ownsSessionCharacter() && s.actor.mapBot && s.bartzClanAccount() && s.activeSlot == 0 && s.actor.bartzClanID() > 0
}

// Witness.enough, nearby and observe. Observe boss XP separately from
// guard kills. A cast request or an average notebook score is not evidence.
func (w *worldTrio) observeOfficer(p *huntingParty, now time.Time) {
	if len(p.members) < 2 || len(p.members) > 3 || !w.officerBot(p.members[0]) {
		return
	}
	book := &w.clanPlans.officers
	first := p.members[0].actor
	f := book.fights[first.id]
	delete(book.fights, first.id)
	r := first.roster()
	if p.trip != nil || r == nil || r.channelPool || len(r.members) != len(p.members) {
		return
	}
	var ids [3]int32
	var xp [3]int64
	for i, s := range p.members {
		if !w.officerBot(s) || s.actor.roster() != r || !r.contains(s.actor.id) || s.actor.clan.id != first.clan.id || s.actor.clan.name != first.clan.name || s.actor.looters.Load() != nil || s.actor.match.Load() != nil || s.stall != nil {
			return
		}
		ids[i] = s.actor.id
		xp[i] = officerXP(s)
	}
	target := p.focus
	raid := p.raid.boss != nil
	if raid {
		target = p.raid.boss
		if p.raid.target != target {
			target = nil
		}
	}
	if f != nil && (f.ids != ids || f.roster.Value() != r || f.clan != first.clan.id || f.name != first.clan.name || now.Before(f.start) || now.Sub(f.start) > 10*time.Minute) {
		f = nil
	}
	starting := f == nil
	if starting {
		if target == nil || target.data == nil || target.data.Reward.XP <= 0 || target.castleGuard || target.castleTower || target.dwarfOwner != 0 {
			return
		}
		if raid {
			if target.raid == nil || target.raid.boss != target {
				return
			}
		} else if target.raid != nil || target.data.Type != "Monster" {
			return
		}
		f = &officerFight{target: target, roster: weak.Make(r), ids: ids, clan: first.clan.id, name: first.clan.name, xp: xp, raid: raid, start: now}
	}
	n := f.target
	n.mu.Lock()
	dead, maxHP := n.hp <= 0, n.maxHP
	for i, s := range p.members {
		f.damage[i] = max(f.damage[i], n.damage[s.actor])
		if (n.victim == s.actor || n.attackTarget == s.actor.id) && s.health > 0 && s.health < s.base().hp*.5 {
			f.protected[i] = true
		}
	}
	n.mu.Unlock()
	if maxHP <= 0 || starting && dead || !dead && target != n {
		return
	}
	fallen := false
	for _, s := range p.members {
		if s.health <= 0 {
			fallen = true
		}
	}
	if !dead && !fallen {
		if book.fights == nil {
			book.fights = make(map[int32]*officerFight)
		}
		book.fights[first.id] = f
		return
	}
	if starting {
		return
	}
	threshold := int64(8)
	if f.raid {
		threshold = 1
	}
	for i, s := range p.members {
		if s.actor.clan.leader || f.damage[i] < (threshold*int64(maxHP)+99)/100 {
			continue
		}
		pl := r.members[0] == s.actor
		for j, b := range p.members {
			if i == j || s.actor.id == b.actor.id || distance3(position(s.selected), position(b.selected)) > 1500 {
				continue
			}
			k := officerPair(s, b)
			link, known := book.links[k]
			if !known && len(book.links) >= bartzMemoryLimit {
				continue
			}
			switch {
			case pl && b.health <= 0:
				link.loss(now)
			case dead && s.health > 0 && b.health > 0 && xp[i] > f.xp[i] && xp[j] > f.xp[j]:
				link.victory(now, pl, f.raid, f.protected[j])
			default:
				continue
			}
			if book.links == nil {
				book.links = make(map[officerKey]officerLink)
			}
			book.links[k] = link
		}
	}
}
