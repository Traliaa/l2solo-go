package interlude

import (
	"os"
	"slices"
	"strings"
	"time"
)

// RecruitDesk.open and candidates. Only the world loop owns huntingParty.
// The singleton remains in its slot until CT0 accepts the invitation.
type bartzRecruitDesk struct {
	offers captainOffers
	next   time.Time
	turn   int
}

type deskRole struct {
	tank, healing, damage bool
}

func (s *play) deskRole(now time.Time) deskRole {
	c := s.selected.ClassID
	r := deskRole{tank: publicPartyRole(c, "танк"), damage: publicPartyRole(c, "дд")}
	if publicPartyRole(c, "хил") || classFamily(c) == 17 {
		r.healing = len(s.aidSpells(now, s.base())) > 0
	}
	return r
}

// Scores retain RecruitDesk.rank's distance and level penalties. CT0
// has a single remaining seat, so a usable missing role comes first.
func deskBaseRank(extra int32, distance float64) int {
	points := 27 - 14*int(extra)
	if distance <= 900 {
		points += 21
	}
	return points
}

func deskRank(team [2]deskRole, recruit deskRole, extra int32, distance float64) int {
	points := deskBaseRank(extra, distance)
	switch {
	case recruit.healing && !team[0].healing && !team[1].healing:
		points += 400
	case recruit.tank && !team[0].tank && !team[1].tank:
		points += 260
	case recruit.damage && !team[0].damage && !team[1].damage:
		points += 120
	}
	return points
}

func (w *worldTrio) deskAvailable(p *huntingParty, now time.Time) bool {
	if p.trip != nil || p.focus != nil || p.campMob != nil || p.observation != nil || p.coverTank != nil || p.resting ||
		p.raid.boss != nil || p.raid.travel != nil || p.raid.mass != nil || p.raid.plan != nil || p.raid.regroup != nil || p.raid.coalition != nil ||
		w.clanPlans.run != nil && w.clanPlans.run.party == p || w.massBusy(p) {
		return false
	}
	for _, s := range p.members {
		if !w.meetupHunter(s) || s.botQuarry != nil || s.mount != 0 || s.seat != nil || s.huntWalk.defense != nil ||
			s.huntWalk.farm != nil || s.fishingSession != nil || s.inSiege(s.battlefield) || w.giranStalls.meet.active[s] != nil ||
			w.giranStalls.meet.checking != nil && w.giranStalls.meet.checking.host == s {
			return false
		}
	}
	if p.underAttack() {
		return false
	}
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	return w.deskRosterLocked(p, now)
}

func (w *worldTrio) deskRosterLocked(p *huntingParty, now time.Time) bool {
	r := p.members[0].actor.roster()
	switch len(p.members) {
	case 1:
		if r != nil {
			return false
		}
	case 2:
		if r == nil || len(r.members) != 2 || r.channelPool || r.campOrder.Load() != nil || p.members[0].actor.id == p.members[1].actor.id {
			return false
		}
	default:
		return false
	}
	for i, s := range p.members {
		a := s.actor
		if !w.meetupReadyLocked(s, now) || a.id <= 0 || a.matchLevel() >= maximumPlayerLevel || a.waiting || a.inRoom.Load() || a.looters.Load() != nil ||
			a.publicParty != nil && now.Before(a.publicParty.until) || w.g.chat[a] != s.inbox || a.roster() != r || r != nil && r.members[i] != a {
			return false
		}
	}
	return true
}

func (w *worldTrio) deskScore(p, single *huntingParty, team [2]deskRole, now time.Time) (int, bool) {
	lead, mate, c := p.members[0], p.members[1], single.members[0]
	if single.origin != p.origin || lead.actor.id == c.actor.id || mate.actor.id == c.actor.id {
		return 0, false
	}
	a, b, l := lead.actor.matchLevel(), mate.actor.matchLevel(), c.actor.matchLevel()
	low, high := min(a, b), max(a, b)
	if max(high, l)-min(low, l) > bartzPartySpan {
		return 0, false
	}
	from, to := position(lead.selected), position(c.selected)
	d := distance3(from, to)
	if d > 1600 || !w.g.geo.huntSight(from, to) || !w.g.geo.canMoveToTarget(from, to, geoPolicy{}) {
		return 0, false
	}
	if w.g.journeyEnabled() && (len(w.g.journeyPath(to, from)) == 0 || len(w.g.journeyPath(position(mate.selected), from)) == 0) {
		return 0, false
	}
	if w.captainEnabled() {
		points := w.captainPriority(p, c, now)
		if points < 0 {
			return 0, false
		}
		return points + deskBaseRank(max(0, low-l, l-high), d) - 3*int(absDelta(a, l)), true
	}
	role := c.deskRole(now)
	if !role.damage && !role.tank && !role.healing {
		return 0, false
	}
	return deskRank(team, role, max(0, low-l, l-high), d), true
}

// Revalidate the exact two source rosters and reserve the candidate
// through CT0's own pending invite, under the same lock as assemble.
func (w *worldTrio) deskInvite(p, single *huntingParty, now time.Time, offer *captainOffer) bool {
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(p.members) != 2 || len(single.members) != 1 || !w.deskRosterLocked(p, now) || !w.deskRosterLocked(single, now) {
		return false
	}
	lead, c := p.members[0].actor, single.members[0].actor
	if offer != nil && (!offer.accepted || lead.roster() != offer.roster || c != offer.guest || c.publicParty != nil) {
		return false
	}
	captain := w.captainEnabled()
	if captain && (!w.captainRosterLocked(p, lead.roster()) || w.captainPriority(p, single.members[0], now) < 0) {
		return false
	}
	for a := range g.chat {
		if a != c && (a.id == c.id || strings.EqualFold(a.name, c.name)) {
			return false
		}
	}
	if !g.partyRequestLocked(lead, packet{0x29}.text(c.name).ints(3), now) {
		return false
	}
	if c.invite == nil || c.invite.leader != lead || !g.partyRequestLocked(c, packet{0x2a}.ints(1), now) {
		g.clearInvite(lead, true)
		return false
	}
	if c.roster() == nil || c.roster() != lead.roster() {
		return false
	}
	if captain {
		p.captainJoined(now)
	}
	p.members = append(p.members, single.members[0])
	p.resetMarch()
	if captain {
		p.formation.captainGroup = c.roster()
		p.formation.captainUntil = now.Add(2 * time.Second)
	}
	if g.journeyEnabled() {
		p.formation.journey = &deskJourney{group: c.roster(), anchor: position(p.members[0].selected), until: now.Add(30 * time.Second)}
	}
	return true
}

func (w *worldTrio) recruitHunters(now time.Time, occupied *huntingParty) {
	enabled := !w.qa && w.g != nil && w.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_RECRUIT_DESK") == "1"
	offer := enabled && os.Getenv("L2SOLO_BARTZ_OFFER") == "1" && w.captainEnabled()
	w.tickOffers(now, occupied, offer)
	if !enabled || len(w.parties) < 2 || now.Before(w.recruitDesk.next) {
		return
	}
	w.recruitDesk.next = now.Add(3 * time.Second)
	var duos []*huntingParty
	var free []int
	for offset := range len(w.parties) {
		i := (w.recruitDesk.turn + offset) % len(w.parties)
		p := w.parties[i]
		if p == nil || p == occupied || p.captain != nil || offer && w.recruitDesk.offers.busy(p) {
			continue
		}
		switch len(p.members) {
		case 1:
			if len(free) < 32 {
				free = append(free, i)
			}
		case 2:
			if len(duos) < 3 {
				duos = append(duos, p)
			}
		}
		if len(duos) == 3 && len(free) == 32 {
			break
		}
	}
	w.recruitDesk.turn = (w.recruitDesk.turn + 1) % len(w.parties)
	if len(duos) == 0 || len(free) == 0 {
		return
	}
	free = slices.DeleteFunc(free, func(i int) bool { return !w.deskAvailable(w.parties[i], now) })
	for _, p := range duos {
		if !w.deskAvailable(p, now) {
			continue
		}
		team := [2]deskRole{p.members[0].deskRole(now), p.members[1].deskRole(now)}
		best, score := -1, 0
		for _, i := range free {
			candidate := w.parties[i]
			if offer && !w.canOffer(p, candidate.members[0]) {
				continue
			}
			rank, ok := w.deskScore(p, candidate, team, now)
			if ok && (best < 0 || rank > score || rank == score && candidate.members[0].actor.id < w.parties[best].members[0].actor.id) {
				best, score = i, rank
			}
		}
		if offer && best >= 0 {
			w.openOffer(p, w.parties[best], now)
			return
		}
		if best >= 0 && w.deskInvite(p, w.parties[best], now, nil) {
			w.parties = slices.Delete(w.parties, best, best+1)
			return
		}
	}
}
