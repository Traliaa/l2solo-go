package interlude

import (
	"os"
	"time"
	"weak"
)

const rumorNetFlag = "L2SOLO_BARTZ_RUMOR_NET"
const rumorDirect = 1000
const rumorWindow = 64

// CT0 adds routing metadata to the same Witness receipt. No new ledger,
// chat, standing points or lifetime extension for relayed evidence.
type rumorRoute struct {
	via    weak.Pointer[participant]
	clan   int32 // zero means a confirmed successful hunt led by via
	offset int
}

func (w *worldTrio) rumorNetEnabled() bool {
	return !w.qa && w.g.rumorsEnabled() && os.Getenv(rumorNetFlag) == "1"
}

// Witness has already validated the cast and the recipient's group.
// Network distribution additionally requires current mutual visibility.
func (s *play) rumorWitnessVisible(h *participant) bool {
	if os.Getenv(rumorNetFlag) != "1" {
		return true
	}
	k, v := s.peers[h.id], h.view.Load()
	return k.actor == h && k.view != nil && v != nil && k.view.generation == v.generation && v.selectable(position(s.selected))
}

func (g *Game) rumorContactLocked(h, b *participant) bool {
	if !g.rumorHunterLocked(b) || h == nil || h.mapBot || h.worldHunter || h.id <= 0 || g.chat[h] == nil || h.here.Load() == nil || h.owner == "" || b.owner == "" || b.owner == h.owner || b.id == h.id {
		return false
	}
	v := b.view.Load()
	return v != nil && !v.dead && v.store == nil && v.shop == nil && b.match.Load() == nil && b.field.Load() == nil && b.deal == nil
}

func rumorClan(a, b *participant) int32 {
	if id := a.bartzClanID(); id > 0 && id == b.bartzClanID() && a.clan.name == b.clan.name {
		return id
	}
	return 0
}

// Validate every original edge at the point of use. A replacement login,
// a new social tie or a later promotion cannot stand in for the old path.
func (w *worldTrio) rumorPathLocked(h *participant, r *rumorTale, i int, now time.Time) bool {
	if !r.current(now) || i < 0 || i >= len(r.ears) {
		return false
	}
	e := r.ears[i]
	if e.hops < 0 || e.hops > 2 {
		return false
	}
	source := e.source
	for depth := e.hops; depth >= 0; depth-- {
		bot := e.bot.Value()
		if !w.g.rumorContactLocked(h, bot) || bot.id != e.id || e.source != source || e.hops != depth {
			return false
		}
		if depth == 0 {
			return source.Value() == bot
		}
		via := e.route.via.Value()
		if !w.g.rumorContactLocked(h, via) || !w.rumorAllowed(h, via, bot) {
			return false
		}
		if e.route.clan != 0 {
			if rumorClan(via, bot) != e.route.clan {
				return false
			}
		} else if !w.meetupsEnabled() || !w.meetupLinked(via, bot) {
			return false
		}
		j := r.index(via.id)
		if j < 0 || r.ears[j].bot != e.route.via {
			return false
		}
		e = r.ears[j]
	}
	return false
}

type rumorCandidate struct {
	to       *participant
	clan     int32
	strength int
	mutual   bool
	distance float64
}

func (c rumorCandidate) better(old rumorCandidate) bool {
	if old.to == nil || c.strength != old.strength {
		return old.to == nil || c.strength > old.strength
	}
	if c.mutual != old.mutual {
		return c.mutual
	}
	if c.distance != old.distance {
		return c.distance < old.distance
	}
	return c.to.id < old.to.id
}

func (r *rumorTale) unusedAccount(to *participant) bool {
	for _, e := range r.ears {
		seen := e.bot.Value()
		if seen == nil || seen.id == to.id || seen.owner == to.owner {
			return false
		}
	}
	return true
}

// Game.mu; inspect one rotating window of the active CT0 population. A
// successful hunt is directional. Mutual evidence and distance resolve ties.
func (w *worldTrio) relayRumorLocked(h *participant, r *rumorTale, i int, now time.Time) bool {
	e := &r.ears[i]
	a := e.bot.Value()
	if a == nil || len(w.members) == 0 {
		return false
	}
	origin := a.here.Load()
	if origin == nil {
		return false
	}
	friends := w.meetupsEnabled()
	var best rumorCandidate
	n := min(len(w.members), rumorWindow)
	for j := 0; j < n; j++ {
		s := w.members[(e.route.offset+j)%len(w.members)]
		if s == nil || s.game != w.g || s.qaPilot || s.localMapBot || !s.worldBot || !s.ownsCharacter() || !w.g.rumorContactLocked(h, s.actor) {
			continue
		}
		b := s.actor
		at := b.here.Load()
		if at == nil || !r.unusedAccount(b) || !w.rumorEligible(b, now) || !w.rumorAllowed(h, a, b) {
			continue
		}
		candidate := rumorCandidate{to: b, distance: distance3(origin.point, at.point)}
		switch {
		case friends && w.meetupLinked(a, b):
			candidate.strength = 16
			candidate.mutual = w.meetupLinked(b, a)
		default:
			candidate.clan = rumorClan(a, b)
			if candidate.clan == 0 {
				continue
			}
		}
		candidate.strength += w.rumors.net.roll(42)
		if candidate.better(best) {
			best = candidate
		}
	}
	e.route.offset = (e.route.offset + n) % len(w.members)
	if best.to == nil {
		e.next = now.Add(3 * time.Minute)
		return false
	}
	e.next = now
	if r.tell(a, best.to, best.clan == 0, best.clan != 0, now) {
		r.ears[len(r.ears)-1].route = rumorRoute{via: weak.Make(a), clan: best.clan}
		w.rumors.net.delivered(a, best.to, now)
		return true
	}
	return false
}

// Only the strongest current path contributes, never a sum of votes.
func (w *worldTrio) rumorAffinityLocked(h, b *participant, now time.Time) int {
	if !w.g.rumorContactLocked(h, b) || h.standing == nil {
		return 0
	}
	if score, n := b.standingHelpLocked(h, now); n > 0 {
		if score > 0 {
			return rumorDirect
		}
		return 0
	}
	top := 0
	for _, r := range h.standing.tales {
		i := r.index(b.id)
		if i < 0 || r.ears[i].bot.Value() != b || !w.rumorPathLocked(h, r, i, now) {
			continue
		}
		e := r.ears[i]
		if e.hops == 0 {
			return rumorDirect
		}
		power := 3
		if r.mana {
			power = 2
		}
		top = max(top, power*e.quality*(3-int(now.Sub(r.at)/rumorDay))/3)
	}
	return top
}

// Decide only who gives the second scheduled Banter line. Do not start
// another conversation, change its text topic or announce any facts.
func (w *worldTrio) rumorResponder(p *huntingParty, r *partyRoster, fallback int32, now time.Time) int32 {
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	var guest *participant
	for _, h := range r.members {
		if h == nil || h.roster() != r {
			return fallback
		}
		if !h.mapBot {
			if guest != nil {
				return fallback
			}
			guest = h
		}
	}
	if guest == nil {
		return fallback
	}
	winner, score := fallback, 0
	direct := false
	for _, s := range p.members[1:] {
		b := s.actor
		if b == nil || b.roster() != r {
			return fallback
		}
		heard := w.rumorAffinityLocked(guest, b, now)
		isDirect := heard == rumorDirect
		order := rumorOrder(guest, b, heard, now)
		if order <= 0 || direct && !isDirect {
			continue
		}
		if b.id != fallback && w.rumors.net.roll(100) >= rumorChance(order, isDirect) {
			continue
		}
		quality := rumorLead(s, order)
		if isDirect && !direct || quality > score || quality == score && b.id == fallback {
			winner, score, direct = b.id, quality, isDirect
		}
	}
	return winner
}
