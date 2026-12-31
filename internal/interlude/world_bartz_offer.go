package interlude

import (
	"math/rand/v2"
	"slices"
	"time"
)

// Only the world loop owns these reservations. CT0's invitation slot
// remains free until both bots have agreed and can join immediately.
type captainOffers struct {
	tick    uint64
	pending []*captainOffer
	pause   map[bartzPair]uint64
	draw    func(int) int
}

type captainOffer struct {
	team, single  *huntingParty
	roster        *partyRoster
	guest         *participant
	answer, until uint64
	accepted      bool
}

func (o *captainOffers) random(n int) int {
	if o.draw != nil {
		return o.draw(n)
	}
	return rand.IntN(n)
}

func (o *captainOffers) busy(p *huntingParty) bool {
	for _, v := range o.pending {
		if v.team == p || v.single == p {
			return true
		}
		for _, s := range p.members {
			if s != nil && s.actor != nil && (s.actor.id == v.guest.id || slices.Contains(v.roster.members, s.actor)) {
				return true
			}
		}
	}
	return false
}

func (v *captainOffer) release() {
	v.team.formation.offered = false
	v.single.formation.offered = false
}

func (w *worldTrio) canOffer(p *huntingParty, c *play) bool {
	o := &w.recruitDesk.offers
	if !w.meetupsEnabled() || o.tick < o.pause[bartzPair{p.members[0].actor.id, c.actor.id}] {
		return false
	}
	for _, s := range p.members {
		if w.meetupLinked(s.actor, c.actor) || w.meetupLinked(c.actor, s.actor) {
			return true
		}
	}
	return false
}

// Use a local baseline and the existing CT0 shared combat score. There
// is no HF Persona or MemberBook in the Interlude world loop.
func (w *worldTrio) offerChance(v *captainOffer) int {
	bond := w.memory.score(v.guest.id, v.roster.members[0].id)
	return min(97, 60+12+min(26, bond))
}

// Do not start a fresh pull while awaiting a reply. This never interrupts
// a cast, an attack, a movement segment or defense against incoming aggro.
func (p *huntingParty) offerIdle(now time.Time) bool {
	if p.focus != nil || p.trip != nil || p.underAttack() || p.coverTank != nil {
		return false
	}
	for _, s := range p.members {
		if !s.partyReady(now) || s.auto != nil || s.closingOn != nil || s.closingSpell != nil || len(s.move.path)+len(s.move.remaining) > 0 || s.health < .66*s.base().hp || s.actor.awaitingHeal() {
			return false
		}
	}
	return true
}

func (w *worldTrio) offerValid(v *captainOffer) bool {
	p, q := v.team, v.single
	if len(p.members) != 2 || len(q.members) != 1 || p.captain != nil || p.waitingParty || p.origin != q.origin || !w.meetupHunter(q.members[0]) || q.members[0].actor != v.guest || q.members[0].health <= 0 {
		return false
	}
	for _, s := range p.members {
		if !w.meetupHunter(s) || s.health < .66*s.base().hp || s.actor.awaitingHeal() {
			return false
		}
	}
	if w.captainExcluded(p) || w.captainExcluded(q) || !w.canOffer(p, q.members[0]) {
		return false
	}
	s, a := q.members[0], v.guest
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	return w.captainRosterLocked(p, v.roster) && a.roster() == nil && a.worldHunter && a.here.Load() != nil && w.g.chat[a] != nil && w.g.chat[a] == s.inbox &&
		a.invite == nil && !a.pendingInvite.Load() && a.publicParty == nil && a.match.Load() == nil && a.cc == nil && a.looters.Load() == nil && a.room == nil && !a.waiting && a.deal == nil &&
		s.store == nil && s.stall == nil && !s.managing && s.errand == nil && s.arrival == nil && s.bazaar.visit == nil && !s.inSiege(s.battlefield) && s.huntWalk.defense == nil
}

func (w *worldTrio) offerTell(from, to *participant, line string) bool {
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	return w.g.partySend(to, packet{0x4a}.ints(from.id, 2).text(from.name).text("[Бот] "+line))
}

func (w *worldTrio) openOffer(p, q *huntingParty, now time.Time) {
	o := &w.recruitDesk.offers
	lead, c := p.members[0].actor, q.members[0]
	v := &captainOffer{team: p, single: q, roster: lead.roster(), guest: c.actor, answer: o.tick + 1 + uint64(o.random(3)), until: o.tick + 25}
	if !w.offerValid(v) {
		return
	}
	line := "2/3, го к нам на кач?"
	if p.captainNeeds(now).healing && c.captainRole(now, true).healing {
		line = "2/3, подхилишь нас?"
	}
	if !w.offerTell(lead, c.actor, line) {
		return
	}
	p.formation.offered, q.formation.offered = true, true
	o.pending = append(o.pending, v)
}

// Tick before the slower RecruitDesk scan, even if a team disappeared.
func (w *worldTrio) tickOffers(now time.Time, occupied *huntingParty, enabled bool) {
	o := &w.recruitDesk.offers
	if !enabled {
		for _, v := range o.pending {
			v.release()
		}
		o.pending = nil
		o.pause = nil
		return
	}
	o.tick++
	for k, until := range o.pause {
		if o.tick >= until {
			delete(o.pause, k)
		}
	}
	o.pending = slices.DeleteFunc(o.pending, func(v *captainOffer) bool {
		delay := w.respondOffer(v, now, occupied)
		if delay < 0 {
			return false
		}
		v.release()
		if delay > 0 {
			if o.pause == nil {
				o.pause = make(map[bartzPair]uint64)
			}
			o.pause[bartzPair{v.roster.members[0].id, v.guest.id}] = o.tick + uint64(delay)
		}
		return true
	})
}

// Negative means still pending, zero joined, positive is the retry delay.
func (w *worldTrio) respondOffer(v *captainOffer, now time.Time, occupied *huntingParty) int {
	o := &w.recruitDesk.offers
	p, q := v.team, v.single
	index := slices.Index(w.parties, q)
	if o.tick >= v.until || index < 0 || !slices.Contains(w.parties, p) || p == occupied || q == occupied || !w.offerValid(v) {
		return 12
	}
	c := q.members[0]
	if p.captainNeeds(now).priority(c.captainRole(now, false)) < 0 {
		return 8
	}
	if o.tick < v.answer {
		return -1
	}
	if !v.accepted {
		lead := v.roster.members[0]
		if o.random(100) >= w.offerChance(v) {
			w.offerTell(v.guest, lead, "Сорян, пока соло.")
			return 64 + o.random(40)
		}
		v.accepted = true
		w.offerTell(v.guest, lead, "Го, ща добью и к вам.")
	}
	if !w.deskAvailable(p, now) || !w.deskAvailable(q, now) {
		return -1
	}
	if _, ok := w.deskScore(p, q, [2]deskRole{}, now); !ok || !w.deskInvite(p, q, now, v) {
		return 12
	}
	w.parties = slices.Delete(w.parties, index, index+1)
	return 0
}
