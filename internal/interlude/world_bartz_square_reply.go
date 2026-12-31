package interlude

import (
	"fmt"
	"os"
	"time"
	"unicode/utf16"
)

const squareReplyDelay = 9500 * time.Millisecond

// SquareReply.offer. One pending response per world. Only a delivered
// PublicSquare question can create this state, never parsed player chat.
type squareReply struct {
	group            *huntingParty
	index            int
	asker            *play
	author, merchant *participant
	lot              neighbourLot
	need             offer
	when             time.Time
	heard            map[*participant]bool
}

func (w *worldTrio) squareReplyEnabled() bool {
	return !w.qa && squareEnabled(w.g) && bartzStallsEnabled(w.g) && os.Getenv("L2SOLO_BARTZ_REPLY") == "1"
}

func (w *worldTrio) replyMerchant(a, b *play, now time.Time) bool {
	return w.squareSeller(a, b, now) && !now.Before(w.giranStalls.sale.sellers[b.actor.id])
}

func (w *worldTrio) squareSeller(a, b *play, now time.Time) bool {
	if b == a || !w.neighbourAvailable(b, now) || b.store.mode != 1 || a.actor.id == b.actor.id || a.user == b.user ||
		b.health <= .55*b.base().hp || now.Before(b.woundedUntil) || b.actor.offenseUntil.Load() > now.UnixNano() ||
		b.actor.pendingInvite.Load() || b.actor.inRoom.Load() {
		return false
	}
	from := position(a.selected)
	return absDelta(from.z, b.selected.PosZ) <= 100 && neighbourNear(w.g, from, b.actor.view.Load())
}

func (w *worldTrio) queueSquareReply(d *squareDraft, heard []*participant, now time.Time) {
	m := &w.giranStalls
	if !w.squareReplyEnabled() || m.square.reply != nil || len(heard) == 0 || m.neighbours.pending != nil ||
		d.need.count <= 0 || d.need.id <= 0 || d.author.squareNeed() != d.need {
		return
	}
	var best neighbourLot
	for shop, until := range m.active {
		if !now.Add(squareReplyDelay).Before(until) || !w.replyMerchant(d.author, shop, now) {
			continue
		}
		for _, r := range shop.store.lines {
			if r.item != d.need.id || r.price > d.need.price {
				continue
			}
			lot := neighbourLot{shop, shop.store, r}
			if !lot.live() {
				continue
			}
			if best.shop == nil || r.price < best.row.price || r.price == best.row.price && shop.actor.id < best.shop.actor.id {
				best = lot
			}
		}
	}
	if best.shop == nil {
		return
	}
	q := &squareReply{group: d.group, index: d.index, asker: d.author, author: d.actor, merchant: best.shop.actor, lot: best, need: d.need, when: now, heard: make(map[*participant]bool)}
	for _, p := range heard {
		if q.audible(w, p, now) {
			q.heard[p] = true
		}
		if len(q.heard) == 32 {
			break
		}
	}
	if len(q.heard) != 0 {
		m.square.reply = q
	}
}

func (q *squareReply) audible(w *worldTrio, p *participant, now time.Time) bool {
	m := &w.giranStalls
	l := m.square.listeners[p]
	if l == nil || l.muted || m.neighbours.muted[p] || now.Before(l.replyAfter) || p.mapBot || p.match.Load() != nil ||
		p == q.author || p == q.merchant || p.owner == q.merchant.owner || p.here.Load() == nil {
		return false
	}
	v := p.view.Load()
	a, b := position(q.asker.selected), position(q.lot.shop.selected)
	return v != nil && !v.dead && v.store == nil && v.shop == nil && giranCenter(v.point) &&
		absDelta(a.z, v.z) <= 100 && absDelta(b.z, v.z) <= 100 && neighbourNear(w.g, a, v) && neighbourNear(w.g, b, v)
}

func (q *squareReply) valid(w *worldTrio, now time.Time) bool {
	m := &w.giranStalls
	b := q.lot.shop
	return w.squareReplyEnabled() && len(q.heard) > 0 && !now.Before(q.when) && now.Sub(q.when) <= 26*time.Second &&
		m.neighbours.pending == nil && m.sale.next.Equal(q.when.Add(32*time.Second)) &&
		(w.peerTrade.pending == nil || w.peerTrade.pending.seller != b && w.peerTrade.pending.seller != q.asker && w.peerTrade.pending.buyer != q.asker) &&
		q.index < len(w.parties) && w.parties[q.index] == q.group && w.squareAvailable(q.group, now) == q.asker &&
		q.asker.actor == q.author && b.actor == q.merchant && w.replyMerchant(q.asker, b, now) && q.lot.live() && q.asker.squareNeed() == q.need
}

// The ordinary market pulse comes before hunt decisions. Never reserve a
// player or hold the bot beyond the response delay, even on a stalled tick.
func (s *play) waitSquareReply(p *huntingParty, now time.Time) bool {
	board := s.bazaar.square
	if board == nil || board.reply == nil || board.reply.asker != s {
		return false
	}
	q := board.reply
	if p != q.group || len(p.members) != 1 || s.actor != q.author || !s.ownsCharacter() || s.auto != nil ||
		p.focus != nil || p.underAttack() || now.Before(s.woundedUntil) || s.actor.offenseUntil.Load() > now.UnixNano() ||
		s.health <= .55*s.base().hp || len(s.pending) > 0 || s.actor.roster() != nil || s.actor.match.Load() != nil || now.Sub(q.when) > 26*time.Second {
		board.reply = nil
		return false
	}
	return !now.Before(q.when) && now.Sub(q.when) < squareReplyDelay
}

func (q *squareReply) packet() packet {
	r := q.lot.row
	label := shortShotLabel(q.asker.game.defs[r.item])
	if r.item == 1060 {
		label = "малые зелья здоровья"
	}
	if label == "" {
		return nil
	}
	text := fmt.Sprintf("[Бот] %s, у меня %s, %d шт. по %s.", q.author.name, label, min(q.need.count, r.qty), tradeMoney(int64(r.price), "адене"))
	if len(utf16.Encode([]rune(text))) > 100 {
		return nil
	}
	return packet{0x4a}.ints(q.merchant.id, 0).text(q.merchant.name).text(text)
}

func (w *worldTrio) advanceSquareReply(now time.Time) {
	m := &w.giranStalls
	q := m.square.reply
	if q == nil {
		return
	}
	if !q.valid(w, now) {
		m.square.reply = nil
		return
	}
	due := now.Sub(q.when) >= squareReplyDelay
	if due {
		m.square.reply = nil
	}
	g := w.g
	sent := false
	var msg packet
	if due {
		msg = q.packet()
		if len(msg) == 0 {
			return
		}
	}
	for p := range q.heard {
		v := p.view.Load()
		if !q.audible(w, p, now) {
			delete(q.heard, p)
			continue
		}
		g.mu.Lock()
		active := g.chat[p] != nil && !p.worldHunter && p.deal == nil && p.here.Load() != nil && p.view.Load() == v &&
			g.chat[q.author] != nil && g.chat[q.merchant] != nil && q.author.deal == nil && q.merchant.deal == nil
		ok := active && due && g.partySend(p, msg)
		g.mu.Unlock()
		if !active {
			delete(q.heard, p)
		}
		if ok {
			sent = true
			l := m.square.listeners[p]
			l.replyAfter = now.Add(55 * time.Second)
			l.next = l.replyAfter
		}
	}
	if len(q.heard) == 0 {
		m.square.reply = nil
	}
	if sent {
		if m.square.purchase == nil && w.squarePurchaseEnabled() {
			m.square.purchase = &squarePurchase{reply: q, until: now.Add(18 * time.Second)}
		}
		q.lot.shop.bazaar.square = &m.square
		m.sale.sellers[q.merchant.id] = now.Add(120 * time.Second)
		m.sale.next = now.Add(32 * time.Second)
	}
}
