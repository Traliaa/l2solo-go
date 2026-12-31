package interlude

import (
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

// Neighbours.follow. The world loop owns one pending response, not a chat
// parser. Chat packets never create demand, orders or more conversations.
type neighbourDesk struct {
	sweep    time.Time
	turn     int
	next     time.Time
	bidFirst bool
	pending  *neighbourPost
	muted    map[*participant]bool
}

func (d *neighbourDesk) expire(g *Game, now time.Time) {
	if d.pending != nil && now.Sub(d.pending.after) > 18*time.Second {
		d.pending = nil
	}
	if len(d.muted) == 0 || now.Before(d.sweep) {
		return
	}
	d.sweep = now.Add(30 * time.Second)
	g.mu.Lock()
	maps.DeleteFunc(d.muted, func(a *participant, _ bool) bool { return g.chat[a] == nil })
	g.mu.Unlock()
}

type neighbourLot struct {
	shop  *play
	store *privateStore
	row   goodsLine
}

type neighbourPost struct {
	first, second neighbourLot
	after         time.Time
	heard         []*participant
}

func (w *worldTrio) neighboursEnabled() bool {
	return !w.qa && bartzStallsEnabled(w.g) && w.g.bartzChatEnabled() && w.g.geo != nil &&
		os.Getenv("L2SOLO_BARTZ_TRADETALK") == "1" && os.Getenv("L2SOLO_BARTZ_NEIGHBOURS") == "1"
}

// Local, session-scoped opt-out. CT0 has no server-wide HF BlockList.
func (d *neighbourDesk) preferenceLocked(s *play, p *participant, key string, at time.Time) bool {
	if key != "не показывай диалоги лавок" && key != "показывай диалоги лавок" {
		return false
	}
	if p.worldHunter || p.mapBot || s.game.chat[p] == nil || p.here.Load() == nil {
		return true
	}
	text := "Диалоги лавок включены."
	if key == "не показывай диалоги лавок" {
		if d.muted == nil {
			d.muted = make(map[*participant]bool)
		}
		d.muted[p] = true
		text = "Диалоги лавок скрыты до выхода из игры."
	} else {
		delete(d.muted, p)
	}
	s.bazaarTellLocked(p, at, text)
	return true
}

func (w *worldTrio) neighbourAvailable(s *play, now time.Time) bool {
	m := &w.giranStalls
	if s == nil || s.store == nil || !w.currentGiranStore(s, s.store.mode, now) || s.store.mode != 1 && s.store.mode != 3 ||
		!s.bartzClanAccount() || bartzProtected(s) || s.qaPair.restore.ObjectID != 0 || s.actor.roster() != nil ||
		now.Before(s.bartzReplyAfter) || m.meet.active[s] != nil || m.meet.checking != nil && m.meet.checking.host == s ||
		s.giranShiftThreat() || s.inSiege(s.battlefield) {
		return false
	}
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	return s.actor.worldHunter && s.actor.deal == nil && g.chat[s.actor] != nil && g.chat[s.actor] == s.inbox && s.actor.here.Load() != nil
}

func (l neighbourLot) live() bool {
	s, r := l.shop, l.row
	if s.store != l.store || l.store == nil || !slices.Contains(l.store.lines, r) || r.item <= 0 || r.item == 57 || r.qty <= 0 || r.price <= 0 || r.price > 50000 {
		return false
	}
	d, ok := s.game.defs[r.item]
	if !ok || !d.stackable || d.noTrade || d.temporary || d.category == 3 || r.enchant != 0 {
		return false
	}
	total := int64(r.qty) * int64(r.price)
	switch l.store.mode {
	case 1:
		h := s.marketItem(r.object, r.qty, 0)
		return h != nil && h.CharacterID == s.actor.id && h.ItemID == r.item && h.EnchantLevel == r.enchant && total+int64(s.count(57)) <= math.MaxInt32
	case 3:
		return total <= int64(s.count(57))
	}
	return false
}

func neighbourNear(g *Game, from point, v *peerView) bool {
	return v.selectable(from) && distance3(from, v.point) <= 1250 && g.geo.canSeeTarget(from, v.point) && g.geo.canSeeTarget(v.point, from)
}

func (l neighbourLot) message(to *participant) packet {
	s, r := l.shop, l.row
	verb, link := "Куплю", ""
	if l.store.mode == 1 {
		verb = "Продам"
		link = fmt.Sprintf(" (лот %d)", r.object)
	}
	prefix := "[Бот] "
	if to != nil {
		prefix += to.name + ", "
		verb = strings.ToLower(verb)
	}
	format := func(name string) string {
		return fmt.Sprintf("%s%s %s%s, %d шт. по %s.", prefix, verb, name, link, r.qty, tradeMoney(int64(r.price), "адене"))
	}
	text := format(s.tradeLabel(r.item))
	if len(utf16.Encode([]rune(text))) > 105 {
		text = format(fmt.Sprintf("ID %d", r.item))
	}
	if len(utf16.Encode([]rune(text))) > 105 {
		return nil
	}
	return packet{0x4a}.ints(s.actor.id, 0).text(s.actor.name).text(text)
}

// Deliver to the actual opposite merchant and the same human listeners.
// Never relay to unselected bots, even when they are standing next to us.
func (d *neighbourDesk) deliver(f *neighbourPost, reply bool) bool {
	line, other := f.first, f.second
	var to *participant
	if reply {
		line, other = other, line
		to = other.shop.actor
	}
	a, b := line.shop, other.shop
	g := a.game
	x, y := position(a.selected), position(b.selected)
	if a == b || a.user == b.user || a.actor.id == b.actor.id || !neighbourNear(g, x, b.actor.view.Load()) {
		return false
	}
	msg := line.message(to)
	if len(msg) == 0 {
		return false
	}
	// Save immutable views now and check identity again at delivery. Geo
	// traces are never performed while holding the chat mutex.
	var audience []knownPeer
	add := func(p *participant) {
		if p == nil || p.mapBot || len(audience) >= 32 {
			return
		}
		v := p.view.Load()
		if neighbourNear(g, x, v) && neighbourNear(g, y, v) {
			audience = append(audience, knownPeer{actor: p, view: v})
		}
	}
	if reply {
		for _, p := range f.heard {
			add(p)
		}
	} else {
		near := a.nearbyPeers()
		for _, v := range near {
			add(v.actor)
		}
		clear(near)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	sent := false
	for _, h := range audience {
		p := h.actor
		if d.muted[p] || p.worldHunter || p.here.Load() == nil || p.view.Load() != h.view || g.chat[p] == nil || len(g.chat[p]) >= cap(g.chat[p]) {
			continue
		}
		if !sent && !g.partySend(b.actor, msg) {
			return false
		}
		if g.partySend(p, msg) {
			sent = true
			if !reply {
				f.heard = append(f.heard, p)
			}
		}
	}
	return sent
}

func (w *worldTrio) neighbourPulse(now time.Time) {
	m := &w.giranStalls
	d := &m.neighbours
	if !w.neighboursEnabled() {
		d.pending = nil
		return
	}
	if f := d.pending; f != nil {
		if now.Before(f.after) {
			return
		}
		d.pending = nil
		if now.Sub(f.after) > 18*time.Second || !w.neighbourAvailable(f.first.shop, now) || !w.neighbourAvailable(f.second.shop, now) ||
			!f.first.live() || !f.second.live() {
			return
		}
		d.deliver(f, true)
		return
	}
	if len(m.active) < 2 || now.Before(d.next) || now.Before(m.sale.next) {
		return
	}
	d.next = now.Add(8 * time.Second)
	var sellers, buyers []*play
	for s := range m.active {
		if !w.neighbourAvailable(s, now) || now.Before(m.sale.sellers[s.actor.id]) {
			continue
		}
		if s.store.mode == 1 {
			sellers = append(sellers, s)
		} else {
			buyers = append(buyers, s)
		}
	}
	compare := func(a, b *play) int { return int(a.actor.id) - int(b.actor.id) }
	slices.SortFunc(sellers, compare)
	slices.SortFunc(buyers, compare)
	// Fixed inspection budget. A single speaker and listener are chosen,
	// then the queued reply uses those same immutable store snapshots.
	pairs := len(sellers) * len(buyers)
	for range min(15, pairs) {
		i := d.turn % pairs
		d.turn = (i + 1) % pairs
		s, b := sellers[i/len(buyers)], buyers[i%len(buyers)]
		if b.user == s.user {
			continue
		}
		for _, sell := range s.store.lines {
			one := neighbourLot{s, s.store, sell}
			if !one.live() {
				continue
			}
			for _, buy := range b.store.lines {
				two := neighbourLot{b, b.store, buy}
				if sell.item != buy.item || sell.enchant != buy.enchant || !two.live() {
					continue
				}
				f := &neighbourPost{first: one, second: two, after: now.Add(9500 * time.Millisecond)}
				if d.bidFirst {
					f.first, f.second = f.second, f.first
				}
				if !d.deliver(f, false) {
					continue
				}
				d.bidFirst = !d.bidFirst
				d.pending = f
				d.next = now.Add(90 * time.Second)
				if m.sale.sellers == nil {
					m.sale.sellers = make(map[int32]time.Time)
				}
				for _, v := range []*play{s, b} {
					m.sale.sellers[v.actor.id] = now.Add(180 * time.Second)
				}
				m.sale.next = now.Add(32 * time.Second)
				return
			}
		}
	}
}
