package interlude

import (
	"os"
	"slices"
	"strings"
	"time"
)

// CT0 stalls last five minutes. Anchor concessions to the original menu,
// never to successive discounted prices.
const giranQuoteDelay = 90 * time.Second

type giranStallQuote struct {
	base  []goodsLine
	store *privateStore
	due   time.Time
}

func (t *worldTrio) giranCompetition() bool {
	return !t.qa && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_COMPETITION") == "1"
}

func (t *worldTrio) giranQuoter(s *play) bool {
	return s != nil && s.game == t.g && s.worldBot && !s.qaPilot && !s.localMapBot &&
		s.ownsCharacter() && s.actor.mapBot && (strings.HasPrefix(s.user, "world1_trio_") || strings.HasPrefix(s.user, "w1_starter_")) &&
		giranCenter(position(s.selected))
}

func (t *worldTrio) currentGiranStore(s *play, mode byte, now time.Time) bool {
	if !now.Before(t.giranStalls.active[s]) || !t.giranQuoter(s) || !s.sitting || s.store == nil ||
		s.store.mode != mode || s.store.requests == nil || !s.shopIdle() || s.actor.match.Load() != nil {
		return false
	}
	v := s.actor.view.Load()
	return v != nil && v.store == s.store && v.point == position(s.selected) && !v.dead
}

// GiranQuotes.survey/rival. Only inspect the world's live bot stalls
// (at most 120 x 5 rows), never player inventories or cached client menus.
func (t *worldTrio) giranRivals(s *play, mode byte, now time.Time) map[[2]int32]int32 {
	best := make(map[[2]int32]int32)
	from, geo := position(s.selected), t.g.geo
	for r := range t.giranStalls.active {
		if geo == nil || r == s || !t.currentGiranStore(r, mode, now) || r.user == s.user || r.actor.id == s.actor.id {
			continue
		}
		v := r.actor.view.Load()
		if !v.selectable(from) || distance3(from, v.point) > 1500 ||
			!geo.canSeeTarget(from, v.point) || !geo.canSeeTarget(v.point, from) {
			continue
		}
		for _, line := range r.store.lines {
			if line.qty <= 0 || line.price <= 0 || line.price > 50000 {
				continue
			}
			if mode == 1 {
				h := r.marketItem(line.object, line.qty, 0)
				if h == nil || h.ItemID != line.item || h.EnchantLevel != line.enchant {
					continue
				}
			} else if int64(line.qty)*int64(line.price) > int64(r.count(57)) {
				continue
			}
			key := [2]int32{line.item, line.enchant}
			if old := best[key]; old == 0 || mode == 1 && line.price < old || mode == 3 && line.price > old {
				best[key] = line.price
			}
		}
	}
	return best
}

// One adena minimum step. A bid must fund every remaining unit out of
// today's budget, excluding travel and hunting reserves. CT0 bot buy
// stores admit exactly one line.
func giranCompete(mode byte, line goodsLine, base, other, ref, ceiling, budget int32) int32 {
	if other <= 0 || other > 50000 || ref <= 0 || ref > 50000 || line.qty <= 0 || base <= 0 || base > ref {
		return line.price
	}
	step := max(1, other/100)
	if mode == 1 && other <= line.price {
		floor := max(giranFloor(ref), (base*94+99)/100)
		return min(line.price, max(floor, other-step))
	}
	if mode == 3 && other >= line.price {
		return max(line.price, min(ceiling, base*107/100, budget/line.qty, other+step))
	}
	return line.price
}

func (t *worldTrio) competingLines(s *play, mode byte, lines, base []goodsLine, now time.Time) []goodsLine {
	if t.peerTrade.pending != nil || mode == 3 && len(lines) != 1 {
		return lines
	}
	best := t.giranRivals(s, mode, now)
	if len(best) == 0 {
		return lines
	}
	out := slices.Clone(lines)
	var budget int32
	if mode == 3 {
		budget = min(s.kitBudget(), (s.count(57)-5000)/3)
	}
	for i, l := range lines {
		other := best[[2]int32{l.item, l.enchant}]
		if other == 0 {
			continue
		}
		for _, b := range base {
			if l.item == b.item && l.enchant == b.enchant && l.object == b.object && l.qty <= b.qty {
				ref := t.g.defs[l.item].price
				out[i].price = giranCompete(mode, l, b.price, other, ref, t.giranCeiling(l.item, ref), budget)
				break
			}
		}
	}
	return out
}

// Reprice one oldest menu per second. A partial fill replaces the
// immutable store pointer and starts a fresh quiet period. Orders using
// a superseded view fail the existing nearPrivate/privateOrder checks.
func (t *worldTrio) refreshGiranQuote(now time.Time) error {
	m := &t.giranStalls
	m.nextQuote = now.Add(time.Second)
	var owner *play
	var q *giranStallQuote
	for s, candidate := range m.quotes {
		if candidate.store != s.store {
			candidate.store, candidate.due = s.store, now.Add(giranQuoteDelay)
		}
		if now.Before(candidate.due) || s.store == nil || !t.currentGiranStore(s, s.store.mode, now) {
			continue
		}
		if q == nil || candidate.due.Before(q.due) || candidate.due.Equal(q.due) && s.actor.id < owner.actor.id {
			owner, q = s, candidate
		}
	}
	if q == nil {
		return nil
	}
	q.due = now.Add(giranQuoteDelay)
	lines := q.store.lines
	if q.store.mode == 1 && t.giranDemandEnabled() {
		lines = t.demandLines(owner, q, now)
	}
	if t.giranCompetition() {
		lines = t.competingLines(owner, q.store.mode, lines, q.base, now)
	}
	if slices.Equal(lines, q.store.lines) {
		return nil
	}
	if err := owner.privateRemainder(lines); err != nil {
		return err
	}
	t.announceGiranSale(owner, q.store, now)
	q.store = owner.store
	return nil
}
