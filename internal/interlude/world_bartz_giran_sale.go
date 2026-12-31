package interlude

import (
	"fmt"
	"maps"
	"os"
	"time"
	"unicode/utf16"
)

// GiranTalk.say limits are per world and per seller. Keep only the
// cooldown deadlines, including across a close and immediate reopening.
type giranSale struct {
	next, sweep time.Time
	sellers     map[int32]time.Time
}

func (a *giranSale) expire(now time.Time) {
	if len(a.sellers) == 0 || now.Before(a.sweep) {
		return
	}
	maps.DeleteFunc(a.sellers, func(_ int32, until time.Time) bool { return !now.Before(until) })
	a.sweep = now.Add(time.Second)
}

// A partial fill preserves the request channel, a different stall does
// not. Compare identities in the original menu order and ignore new rows.
func giranDiscount(old, current *privateStore) (goodsLine, bool) {
	if old == nil || current == nil || old.mode != 1 || current.mode != 1 || old.requests == nil || old.requests != current.requests {
		return goodsLine{}, false
	}
	for _, before := range old.lines {
		for _, row := range current.lines {
			if row.item > 0 && row.item == before.item && row.object > 0 && row.object == before.object && row.enchant == before.enchant &&
				row.qty > 0 && row.qty <= before.qty && row.price > 0 && row.price < before.price {
				return row, true
			}
		}
	}
	return goodsLine{}, false
}

func (s *play) giranSaleMessage(l goodsLine) packet {
	format := func(name string) string {
		return fmt.Sprintf("[Бот] Скидка на %s, теперь по %s. Осталось %d шт.", name, tradeMoney(int64(l.price), "адене"), l.qty)
	}
	line := format(s.tradeLabel(l.item))
	if len(utf16.Encode([]rune(line))) > 105 {
		line = format(fmt.Sprintf("товар %d", l.item))
	}
	return packet{0x4a}.ints(s.actor.id, 0).text(s.actor.name).text(line)
}

func (t *worldTrio) announceGiranSale(s *play, old *privateStore, now time.Time) {
	a, g := &t.giranStalls.sale, t.g
	if t.qa || !bartzStallsEnabled(g) || !g.bartzChatEnabled() || os.Getenv("L2SOLO_BARTZ_GIRAN_SALE") != "1" ||
		now.Before(a.next) || !t.currentGiranStore(s, 1, now) || now.Before(a.sellers[s.actor.id]) || g.geo == nil {
		return
	}
	l, ok := giranDiscount(old, s.store)
	if !ok {
		return
	}
	h := s.marketItem(l.object, l.qty, 0)
	if h == nil || h.CharacterID != s.actor.id || h.ItemID != l.item || h.EnchantLevel != l.enchant {
		return
	}
	from := position(s.selected)
	msg := s.giranSaleMessage(l)
	// Trace sight without holding Game.mu. Recheck the same session and
	// immutable view immediately before nonblocking chat delivery.
	near := s.nearbyPeers()
	defer clear(near)
	sent := false
	for _, peer := range near {
		p, v := peer.actor, peer.view
		if p == nil || p == s.actor || p.mapBot || !v.selectable(from) || distance3(from, v.point) > 1250 ||
			!g.geo.canSeeTarget(from, v.point) || !g.geo.canSeeTarget(v.point, from) {
			continue
		}
		g.mu.Lock()
		if g.chat[s.actor] != nil && s.actor.worldHunter && s.actor.here.Load() != nil && !p.worldHunter &&
			p.here.Load() != nil && p.view.Load() == v && g.partySend(p, msg) {
			sent = true
		}
		g.mu.Unlock()
	}
	if !sent {
		return
	}
	if a.sellers == nil {
		a.sellers = make(map[int32]time.Time)
	}
	a.sellers[s.actor.id] = now.Add(180 * time.Second)
	a.next = now.Add(19*time.Second + time.Duration(s.pathRoll(15000))*time.Millisecond)
}
