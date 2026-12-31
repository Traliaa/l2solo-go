package interlude

import (
	"os"
	"slices"
	"time"
	"weak"
)

const rumorsFlag = "L2SOLO_BARTZ_RUMORS"
const rumorDay = 24 * time.Hour

type rumorClock struct {
	net  rumorNetClock
	next time.Time
	last int32
}

// Game.mu protects the session's 24 tales and each tree of receipts.
// Keep no names, account keys, text or strong references to other sessions.
type rumorTale struct {
	storyID     uint64
	publicAfter time.Time
	at          time.Time
	mana        bool
	ears        []rumorEar
}

type rumorEar struct {
	route               rumorRoute
	id                  int32
	bot, source         weak.Pointer[participant]
	next                time.Time
	hops, quality, sent int
}

func (g *Game) rumorsEnabled() bool {
	return g.witnessEnabled() && os.Getenv(rumorsFlag) == "1"
}

func (r *rumorTale) current(now time.Time) bool {
	return !now.Before(r.at) && now.Sub(r.at) < 3*rumorDay
}

func (r *rumorTale) index(id int32) int {
	return slices.IndexFunc(r.ears, func(e rumorEar) bool { return e.id == id })
}

func (r *rumorTale) witness(b *participant, now time.Time) {
	i := r.index(b.id)
	peer := weak.Make(b)
	e := rumorEar{id: b.id, bot: peer, source: peer, quality: 100, next: now.Add(20 * time.Second)}
	if i >= 0 {
		old := r.ears[i]
		if old.hops == 0 {
			return
		}
		if old.next.After(e.next) {
			e.next = old.next
		}
		e.sent = old.sent
		r.ears[i] = e
	} else if len(r.ears) < 32 {
		r.ears = append(r.ears, e)
	}
}

// Rumors.group("help"): a stronger heal may replace a mana event only
// before its first relay. Witnesses of mana never vouch for a later heal.
func recordRumorLocked(h, b *participant, now time.Time, mana bool) {
	if h.id <= 0 || b.id <= 0 || h.id == b.id || h.mapBot || !b.mapBot || !b.worldHunter || h.owner == "" || h.owner == b.owner {
		return
	}
	if h.standing == nil {
		h.standing = &bartzStanding{}
	}
	book := h.standing
	book.tales = slices.DeleteFunc(book.tales, func(r *rumorTale) bool { return now.Sub(r.at) >= 3*rumorDay })
	for _, r := range book.tales {
		if !r.current(now) || now.Sub(r.at) >= 2*time.Minute {
			continue
		}
		if mana != r.mana {
			if mana || slices.ContainsFunc(r.ears, func(e rumorEar) bool { return e.hops > 0 }) {
				return
			}
			r.mana = false
			r.ears = nil
		}
		r.witness(b, now)
		return
	}
	r := &rumorTale{at: now, mana: mana}
	if os.Getenv(storyFlag) == "1" {
		r.storyID = storySequence.Add(1)
	}
	r.witness(b, now)
	if len(book.tales) == 24 {
		book.tales = book.tales[:23]
	}
	book.tales = slices.Insert(book.tales, 0, r)
}

func (e rumorEar) ready(now time.Time) bool {
	return e.hops < 3 && e.quality >= 34 && e.sent < 2 && !now.Before(e.next)
}

func (r *rumorTale) tell(from, to *participant, friend, clan bool, now time.Time) bool {
	if !r.current(now) || len(r.ears) >= 32 || !friend && !clan || to.id <= 0 || r.index(to.id) >= 0 {
		return false
	}
	i := r.index(from.id)
	if i < 0 {
		return false
	}
	e := &r.ears[i]
	if !e.ready(now) || e.bot.Value() != from {
		return false
	}
	factor := 62
	if friend {
		factor = 78
	}
	e.sent++
	e.next = now.Add(2 * time.Minute)
	hops := e.hops + 1
	r.ears = append(r.ears, rumorEar{id: to.id, bot: weak.Make(to), source: e.source, hops: hops, quality: e.quality * factor / 100, next: now.Add(time.Duration(hops) * time.Minute)})
	return true
}

func (g *Game) rumorHunterLocked(b *participant) bool {
	return b != nil && b.mapBot && b.worldHunter && b.id > 0 && g.chat[b] != nil && b.here.Load() != nil
}

// Rotate among online subjects. Under the chat lock, inspect at most
// one tree with a ready sender per pass and send at most one receipt.
func (w *worldTrio) spreadRumors(now time.Time) {
	if w.qa || now.Before(w.rumors.next) || !w.g.rumorsEnabled() {
		return
	}
	w.rumors.next = now.Add(2 * time.Second)
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if w.rumorNetEnabled() {
		w.spreadRumorNetLocked(now)
		return
	}
	var first, next *participant
	for a, inbox := range g.chat {
		if a.mapBot || a.worldHunter || inbox == nil || a.here.Load() == nil || a.standing == nil || len(a.standing.tales) == 0 {
			continue
		}
		if first == nil || a.id < first.id {
			first = a
		}
		if a.id > w.rumors.last && (next == nil || a.id < next.id) {
			next = a
		}
	}
	if next == nil {
		next = first
	}
	if next == nil {
		return
	}
	w.rumors.last = next.id
	book := next.standing
	book.tales = slices.DeleteFunc(book.tales, func(r *rumorTale) bool { return now.Sub(r.at) >= 3*rumorDay })
	friends := w.meetupsEnabled()
	for _, r := range book.tales {
		if !r.current(now) || len(r.ears) >= 32 {
			continue
		}
		for i, e := range r.ears {
			from := e.bot.Value()
			if !e.ready(now) || !g.rumorHunterLocked(from) || !g.rumorHunterLocked(e.source.Value()) {
				continue
			}
			clan := from.bartzClanID()
			for _, s := range w.members {
				if s == nil || s.qaPilot || s.localMapBot || !s.worldBot || !s.ownsCharacter() || !g.rumorHunterLocked(s.actor) {
					continue
				}
				to := s.actor
				mate := clan > 0 && clan == to.bartzClanID() && from.clan.name == to.clan.name
				if r.tell(from, to, friends && w.meetupLinked(from, to), mate, now) {
					return
				}
			}
			r.ears[i].next = now.Add(20 * time.Second)
			return
		}
	}
}

func (g *Game) rumorBiasLocked(h, b *participant, now time.Time, careful bool) int {
	if h.standing == nil || g.chat[h] == nil || h.here.Load() == nil || !g.rumorHunterLocked(b) {
		return 0
	}
	if l := h.standing.saved.link(h, b.id, now); l.aids > 0 && (l.value(now) != 0 || now.Sub(l.last) < 14*rumorDay) {
		return 0
	}
	if b.standing != nil {
		l := b.standing.links[weak.Make(h)]
		if l.aids > 0 && !now.Before(l.last) && (l.value(now) != 0 || now.Sub(l.last) < 14*rumorDay) {
			return 0
		}
	}
	total := 0
	for _, r := range h.standing.tales {
		if !r.current(now) {
			continue
		}
		i := r.index(b.id)
		if i < 0 {
			continue
		}
		e := r.ears[i]
		if e.bot.Value() != b {
			continue
		}
		if e.hops == 0 {
			return 0
		}
		if !g.rumorHunterLocked(e.source.Value()) {
			continue
		}
		power := 3
		if r.mana {
			power = 2
		}
		total += power * e.quality * (3 - int(now.Sub(r.at)/rumorDay)) / 3
	}
	n := min(4, (total+40)/100)
	if careful {
		return max(0, n-1)
	}
	return n
}

// A first impression only changes which existing neutral Banter topic is
// used after a successful pull. No names, details or additional packets.
func (w *worldTrio) rumorTeam(r *partyRoster, b *participant, now time.Time) bool {
	if r == nil || !w.g.rumorsEnabled() || b.roster() != r {
		return false
	}
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	for _, h := range r.members {
		if !h.mapBot && !h.worldHunter && h.roster() == r {
			if w.rumorNetEnabled() {
				score := w.rumorAffinityLocked(h, b, now)
				return score < rumorDirect && rumorImpression(score, b) > 0
			}
			return w.g.rumorBiasLocked(h, b, now, uint32(b.id)*2654435761%3 == 2) > 0
		}
	}
	return false
}
