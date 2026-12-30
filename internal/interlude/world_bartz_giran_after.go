package interlude

import (
	"maps"
	"os"
	"time"
)

// GiranAfter books are world-loop state. Retain one session per actor;
// never hold the customer, the inventory or the order queue after closing.
type giranAfter struct {
	user            string
	mode            byte
	wallet          int32
	lines           map[int32]giranAfterLine
	receipts, spent int64
	fills           int
	opened, closed  time.Time
	keepUntil       time.Time
	result          giranClose
}

type giranAfterLine struct {
	stock          int64
	listed, filled int32
	turnover       int64
}

type giranClose byte

const (
	giranOpen giranClose = iota
	giranFilled
	giranExpired
	giranInterrupted
	giranAfterLimit = 256
)

func (t *worldTrio) giranAfterEnabled() bool {
	return !t.qa && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_GIRAN_AFTER") == "1"
}

func (t *worldTrio) expireGiranBooks(now time.Time) {
	m := &t.giranStalls
	if len(m.after) == 0 || now.Before(m.sweep) {
		return
	}
	m.sweep = now.Add(time.Minute)
	maps.DeleteFunc(m.after, func(_ int32, a *giranAfter) bool {
		if a.result == giranOpen {
			return now.Sub(a.opened) > 10*time.Minute && now.After(a.keepUntil)
		}
		return now.Sub(a.closed) >= 30*time.Minute
	})
	maps.DeleteFunc(t.peerTrade.bought, func(_ [2]int32, until time.Time) bool { return !now.Before(until) })
}

func (t *worldTrio) openGiranBook(s *play, now time.Time) {
	if !t.giranAfterEnabled() || !t.giranQuoter(s) || s.store == nil || s.store.requests == nil {
		return
	}
	m := &t.giranStalls
	if m.after == nil {
		m.after = map[int32]*giranAfter{}
	}
	if len(m.after) >= giranAfterLimit && m.after[s.actor.id] == nil {
		// At most 120 active stores. Only evict a closed summary.
		var oldest int32
		for id, a := range m.after {
			if a.result != giranOpen && (oldest == 0 || a.closed.Before(m.after[oldest].closed)) {
				oldest = id
			}
		}
		if oldest == 0 {
			return
		}
		delete(m.after, oldest)
	}
	a := &giranAfter{opened: now, user: s.user, mode: s.store.mode, wallet: s.count(57), lines: map[int32]giranAfterLine{}}
	if m.shifts[s] != nil {
		a.keepUntil = m.active[s].Add(2 * time.Minute)
	}
	for _, l := range s.store.lines {
		var stock int64
		for _, v := range s.bag() {
			if v.ItemID == l.item && v.CharacterID == s.actor.id && v.EquippedSlot < 0 {
				stock += int64(v.Quantity)
			}
		}
		a.lines[l.item] = giranAfterLine{stock: stock, listed: l.qty}
	}
	m.after[s.actor.id] = a
}

// Consume the exact accepted rows, not wallet or menu deltas. A price
// refresh or inventory reload therefore cannot masquerade as an execution.
func (o *stallOrder) observeGiran(s *play, r peerReceipt, now time.Time) {
	t := o.world
	o.world = nil // consume the receipt even on a refusal
	if t == nil || !r.paid || r.err != nil || !t.giranAfterEnabled() || s.store == nil || s.store != o.quote || len(o.goods) == 0 {
		return
	}
	a := t.giranStalls.after[s.actor.id]
	if a == nil || a.user != s.user || a.result != giranOpen || a.mode != s.store.mode {
		return
	}
	for _, l := range o.goods {
		line := a.lines[l.item]
		value := int64(l.qty) * int64(l.price)
		line.filled += l.qty
		line.turnover += value
		a.lines[l.item] = line
		if a.mode == 3 {
			a.spent += value
			if t.peerTrade.bought == nil {
				t.peerTrade.bought = map[[2]int32]time.Time{}
			}
			t.peerTrade.bought[[2]int32{s.actor.id, l.item}] = now.Add(30 * time.Minute)
		} else {
			a.receipts += value
		}
	}
	a.fills++
	if len(o.left) == 0 {
		t.closeGiranBook(s, giranFilled, now)
	}
}

func (t *worldTrio) closeGiranBook(s *play, result giranClose, now time.Time) {
	if s.actor == nil {
		return
	}
	a := t.giranStalls.after[s.actor.id]
	if a == nil || a.result != giranOpen || a.user != s.user {
		return
	}
	a.closed, a.result = now, result
	if !t.giranAfterEnabled() {
		return
	}
	switch {
	case result == giranFilled && a.receipts > 0:
		s.bazaar.reopen = now.Add(30 * time.Second)
	case result == giranFilled && a.spent > 0:
		s.bazaar.reopen = now.Add(90 * time.Second)
	case result == giranExpired && a.fills == 0:
		s.bazaar.reopen = now.Add(2 * time.Minute)
	}
}

// Promote only one still eligible lot. The normal stock reserves, offer
// caps, pricing and fixed broker cargo remain authoritative.
func (t *worldTrio) preferGiranRepeat(s *play, lots []giranLot, now time.Time) {
	if len(lots) < 2 || !t.giranAfterEnabled() || !t.giranQuoter(s) {
		return
	}
	a := t.giranStalls.after[s.actor.id]
	if a == nil || a.user != s.user || a.receipts == 0 || a.result == giranOpen || now.Sub(a.closed) >= 30*time.Minute {
		return
	}
	var best int
	var top giranAfterLine
	for i, l := range lots {
		row := a.lines[l.v.ItemID]
		if row.filled > top.filled || row.filled == top.filled && row.turnover > top.turnover {
			top, best = row, i
		}
	}
	if best > 0 {
		l := lots[best]
		copy(lots[1:best+1], lots[:best])
		lots[0] = l
	}
}
