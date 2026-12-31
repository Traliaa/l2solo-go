package interlude

import (
	"maps"
	"math/rand/v2"
	"slices"
	"time"
	"weak"
)

type rumorNetClock struct {
	quiet map[weak.Pointer[participant]]time.Time
	sweep time.Time
	draw  func(int) int
}

func (n *rumorNetClock) roll(limit int) int {
	if n.draw != nil {
		return n.draw(limit)
	}
	return rand.IntN(limit)
}

func (n *rumorNetClock) delivered(a, b *participant, now time.Time) {
	if n.quiet == nil {
		n.quiet = make(map[weak.Pointer[participant]]time.Time)
	}
	n.quiet[weak.Make(a)] = now.Add(time.Minute)
	n.quiet[weak.Make(b)] = now.Add(30 * time.Second)
}

func (w *worldTrio) rumorEligible(b *participant, now time.Time) bool {
	return b != nil && !now.Before(w.rumors.net.quiet[weak.Make(b)]) && b.offenseUntil.Load() <= now.UnixNano() && b.cc == nil && !b.inRoom.Load() && !b.pendingInvite.Load()
}

// There is no global CT0 BlockList. A known negative hunt in either
// direction precludes using even a clan connection as an alternate route.
func (w *worldTrio) rumorAllowed(h, a, b *participant) bool {
	return a != b && a.id != b.id && a.owner != b.owner && a.owner != h.owner && b.owner != h.owner && w.memory.score(a.id, b.id) >= 0 && w.memory.score(b.id, a.id) >= 0
}

func rumorChance(heard int, friend bool) int {
	if friend {
		return 35
	}
	return max(1, min(30, 6+heard*5))
}

func rumorLead(s *play, order int) int {
	if publicPartyRole(s.selected.ClassID, "танк") {
		return 100 + order
	}
	return order
}

// CT0 has no Persona.outgoing. Use a neutral zero and Banter's stable
// cautious voice flag rather than creating a second personality store.
func rumorCaution(b *participant) int {
	if uint32(b.id)*2654435761%3 == 2 {
		return 2
	}
	return 1
}

func rumorImpression(weight int, b *participant) int {
	n := min(4, (weight+40)/100)
	if rumorCaution(b) >= 2 {
		return max(0, n-1)
	}
	return n
}

func rumorOrder(h, b *participant, heard int, now time.Time) int {
	if score, _ := b.standingHelpLocked(h, now); score != 0 {
		if score < 0 {
			return max(-9, score-4)
		}
		return min(9, score+4)
	}
	if heard == rumorDirect {
		return 0
	}
	return rumorImpression(heard, b)
}

// Three subjects per pulse with circular ID order. Keep only the next
// three IDs during the single existing chat scan.
func (w *worldTrio) spreadRumorNetLocked(now time.Time) {
	net := &w.rumors.net
	if !now.Before(net.sweep) {
		net.sweep = now.Add(24 * time.Second)
		maps.DeleteFunc(net.quiet, func(p weak.Pointer[participant], until time.Time) bool {
			return !now.Before(until) || w.g.chat[p.Value()] == nil
		})
	}
	var list [3]*participant
	for h, inbox := range w.g.chat {
		if h.mapBot || h.worldHunter || inbox == nil || h.here.Load() == nil || h.standing == nil || len(h.standing.tales) == 0 {
			continue
		}
		for i, old := range list {
			if old == nil || uint32(h.id-w.rumors.last-1) < uint32(old.id-w.rumors.last-1) {
				copy(list[i+1:], list[i:])
				list[i] = h
				break
			}
		}
	}
	for _, h := range list {
		if h == nil {
			return
		}
		w.rumors.last = h.id
		book := h.standing
		book.tales = slices.DeleteFunc(book.tales, func(r *rumorTale) bool { return now.Sub(r.at) >= 3*rumorDay })
		if w.chooseRumorLocked(h, now) {
			return
		}
	}
}

func (w *worldTrio) chooseRumorLocked(h *participant, now time.Time) bool {
	n := &w.rumors.net
	choices := 0
	for _, r := range h.standing.tales {
		if !r.current(now) || len(r.ears) >= 32 {
			continue
		}
		for i := range r.ears {
			e := &r.ears[i]
			if !e.ready(now) || e.hops >= 2 {
				continue
			}
			choices++
			if choices > 6 {
				return false
			}
			a := e.bot.Value()
			if !w.rumorEligible(a, now) || !w.rumorPathLocked(h, r, i, now) {
				e.next = now.Add(30 * time.Second)
				continue
			}
			if e.hops == 0 && h.standing.story.share && w.g.storyEnabled() && w.publicStoryLocked(h, r, i, now) {
				return true
			}
			e.next = now.Add(35*time.Second + time.Duration(n.roll(30000))*time.Millisecond)
			if n.roll(100) >= max(20, 50-8*rumorCaution(a)-6*e.hops) {
				continue
			}
			if w.relayRumorLocked(h, r, i, now) {
				return true
			}
		}
	}
	return false
}
