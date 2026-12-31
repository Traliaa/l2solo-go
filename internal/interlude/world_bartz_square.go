package interlude

import (
	"fmt"
	"maps"
	"os"
	"time"
	"unicode/utf16"
)

// PublicSquare.trade adapted to the local CT0 channel. Ask about a real
// supply deficit, never advertise a sale or manufacture a market order.
type squareBoard struct {
	purchase    *squarePurchase
	reply       *squareReply
	turn        int
	next, sweep time.Time
	draft       *squareDraft
	closed      *play
	scan        time.Time
	listeners   map[*participant]*squareListener
}

type squareListener struct {
	replyAfter time.Time
	muted      bool
	next       time.Time
	topics     [7]squareStamp
}

type squareStamp struct {
	item  int32
	until time.Time
}

type squareDraft struct {
	group    *huntingParty
	index    int
	author   *play
	actor    *participant
	from     point
	need     offer
	audience []*participant
	due      time.Time
}

func squareEnabled(g *Game) bool {
	return g.bartzChatEnabled() && g.geo != nil && os.Getenv("L2SOLO_BARTZ_SQUARE") == "1"
}

func (b *squareBoard) listener(p *participant) *squareListener {
	if b.listeners == nil {
		b.listeners = make(map[*participant]*squareListener)
	}
	if b.listeners[p] == nil {
		b.listeners[p] = &squareListener{}
	}
	return b.listeners[p]
}

func (b *squareBoard) expire(g *Game, now time.Time) {
	if len(b.listeners) == 0 || now.Before(b.sweep) {
		return
	}
	b.sweep = now.Add(30 * time.Second)
	g.mu.Lock()
	maps.DeleteFunc(b.listeners, func(p *participant, l *squareListener) bool {
		return g.chat[p] == nil || !l.muted && !now.Before(l.topics[0].until)
	})
	g.mu.Unlock()
}

func (l *squareListener) accepts(item int32, now time.Time) bool {
	if l == nil {
		return true
	}
	if l.muted || now.Before(l.next) {
		return false
	}
	for _, topic := range l.topics {
		if topic.item == item && now.Before(topic.until) {
			return false
		}
	}
	return true
}

func (l *squareListener) heard(item int32, now time.Time, jitter int) {
	l.next = now.Add(40*time.Second + time.Duration(jitter)*time.Millisecond)
	copy(l.topics[1:], l.topics[:])
	l.topics[0] = squareStamp{item, now.Add(10 * time.Minute)}
}

// An opt-out belongs to the authenticated listener's session, never to
// a character named in the whisper. The world loop owns all mutations.
func (s *play) squarePreference(q botQuestion, id int32, name string) bool {
	b := s.bazaar.square
	if b == nil || q.bot != s.actor || q.group != nil || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !squareEnabled(s.game) {
		return false
	}
	key := tradeWords(q.text)
	if key != "не показывай объявления площади" && key != "показывай объявления площади" {
		return false
	}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat[s.actor] == nil || !s.actor.worldHunter || s.actor.here.Load() == nil {
		return true
	}
	for p := range g.chat {
		if p.id != id || p.name != name || p.mapBot || p.worldHunter || p.here.Load() == nil || q.player != nil && q.player != p {
			continue
		}
		l := b.listener(p)
		l.muted = key == "не показывай объявления площади"
		if l.muted && b.reply != nil {
			delete(b.reply.heard, p)
		}
		text := "Объявления площади включены."
		if l.muted {
			text = "Объявления площади скрыты до выхода из игры."
		}
		s.bazaarTellLocked(p, q.at, text)
		break
	}
	return true
}

func (w *worldTrio) squareAuthor(p *huntingParty, now time.Time) *play {
	s := w.squareAvailable(p, now)
	if s == nil || now.Before(w.giranStalls.sale.sellers[s.actor.id]) {
		return nil
	}
	return s
}

func (w *worldTrio) squareAvailable(p *huntingParty, now time.Time) *play {
	if p == nil || len(p.members) != 1 || p.resting || p.waitingParty || p.trip != nil || p.focus != nil ||
		p.raid.boss != nil || p.raid.plan != nil || p.raid.mass != nil || p.raid.travel != nil || w.giranTravelBusy(p) {
		return nil
	}
	s := p.members[0]
	if s == nil || s.game != w.g || !s.bartzClanFree(now) || bartzProtected(s) || s.qaPair.restore.ObjectID != 0 ||
		s.actor.roster() != nil || s.actor.inRoom.Load() || s.health <= .55*s.base().hp || now.Before(s.woundedUntil) ||
		s.giranShiftThreat() || s.enchantObject != 0 || s.warehouse != nil || now.Before(s.bartzReplyAfter) ||
		!giranCenter(position(s.selected)) {
		return nil
	}
	v := s.actor.view.Load()
	if v == nil || v.dead || v.point != position(s.selected) || v.store != nil || v.shop != nil {
		return nil
	}
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if s.actor.deal != nil || s.actor.cc != nil || !s.actor.worldHunter || s.actor.here.Load() == nil || g.chat[s.actor] == nil || g.chat[s.actor] != s.inbox {
		return nil
	}
	return s
}

// The catalogue price is a budget check, not a quoted shop price.
func (s *play) squareNeed() offer {
	pouch := s.shotPouch()
	for _, id := range []int32{pouch.preferred, 1060} {
		d, ok := s.game.defs[id]
		if id <= 0 || !ok || !d.stackable || d.noTrade || d.temporary || d.category == 3 || d.weight < 0 || d.price <= 0 || len(d.herb) != 0 {
			continue
		}
		shots := id != 1060
		if shots && (shortShotLabel(d) == "" || !s.needsCharges(pouch.kind) || s.usableCharge(id, pouch.kind) != pouch.cost) {
			continue
		}
		cart := s.stockCart([]offer{{id: id, price: d.price}}, pouch.kind, shots)
		line := cart[0]
		if shots {
			line = cart[1]
		}
		if line.id == id && line.count > 0 && s.fitsStock(cart) {
			return line
		}
	}
	return offer{}
}

func (s *play) squareMessage(v offer) packet {
	label := shortShotLabel(s.game.defs[v.id])
	if v.id == 1060 {
		label = "малые зелья здоровья"
	}
	if label == "" || v.count <= 0 {
		return nil
	}
	line := fmt.Sprintf("[Бот] Почём %s в Гиране? Нужно %d шт.", label, v.count)
	if len(utf16.Encode([]rune(line))) > 100 {
		return nil
	}
	return packet{0x4a}.ints(s.actor.id, 0).text(s.actor.name).text(line)
}

func (w *worldTrio) squareAudience(d *squareDraft, p *participant, now time.Time) *peerView {
	m := &w.giranStalls
	if p == nil || p == d.actor || p.mapBot || p.owner == d.author.user || p.match.Load() != nil ||
		!m.square.listeners[p].accepts(d.need.id, now) || m.neighbours.muted[p] {
		return nil
	}
	v := p.view.Load()
	if v == nil || v.store != nil || v.shop != nil || !giranCenter(v.point) || absDelta(d.from.z, v.z) > 100 || !neighbourNear(w.g, d.from, v) {
		return nil
	}
	return v
}

func (w *worldTrio) squarePost(d *squareDraft, now time.Time) {
	s, g := d.author, w.g
	if now.Sub(d.due) > 3*time.Second || d.index >= len(w.parties) || w.parties[d.index] != d.group || w.squareAuthor(d.group, now) != s || s.actor != d.actor ||
		position(s.selected) != d.from || s.squareNeed() != d.need {
		return
	}
	msg := s.squareMessage(d.need)
	if len(msg) == 0 {
		return
	}
	board := &w.giranStalls.square
	heard := d.audience[:0]
	for _, p := range d.audience {
		v := w.squareAudience(d, p, now)
		if v == nil {
			continue
		}
		g.mu.Lock()
		ok := g.chat[s.actor] == s.inbox && s.actor.deal == nil && p.deal == nil && !p.worldHunter &&
			p.here.Load() != nil && p.view.Load() == v && g.partySend(p, msg)
		g.mu.Unlock()
		if ok {
			board.listener(p).heard(d.need.id, now, s.pathRoll(20000))
			heard = append(heard, p)
		}
	}
	if len(heard) == 0 {
		return
	}
	s.bazaar.square = board
	a := &w.giranStalls.sale
	if a.sellers == nil {
		a.sellers = make(map[int32]time.Time)
	}
	a.sellers[s.actor.id] = now.Add(115 * time.Second)
	a.next = now.Add(32 * time.Second)
	board.next = now.Add(40*time.Second + time.Duration(s.pathRoll(25000))*time.Millisecond)
	w.queueSquareReply(d, heard, now)
}

func (w *worldTrio) squarePulse(now time.Time) {
	m := &w.giranStalls
	b := &m.square
	b.expire(w.g, now)
	if w.qa || !squareEnabled(w.g) || m.neighbours.pending != nil || now.Before(m.sale.next) {
		b.draft = nil
		return
	}
	if d := b.draft; d != nil {
		if !now.Before(d.due) {
			b.draft = nil
			w.squarePost(d, now)
		}
		return
	}
	if now.Before(b.next) || b.closed == nil && now.Before(b.scan) {
		return
	}
	b.scan = now.Add(3 * time.Second)
	// A traveller goes straight from the journey into a stall. On its
	// closing tick, check the released owner before hunting can resume.
	// Only this one owner is evaluated even in a large world.
	limit := min(32, len(w.parties))
	if b.closed != nil {
		limit = len(w.parties)
	}
	for range limit {
		i := b.turn % len(w.parties)
		p := w.parties[i]
		b.turn = (b.turn + 1) % len(w.parties)
		if b.closed != nil && (p == nil || len(p.members) != 1 || p.members[0] != b.closed) {
			continue
		}
		s := w.squareAuthor(p, now)
		if s == nil {
			continue
		}
		need := s.squareNeed()
		if need.id == 0 {
			continue
		}
		d := &squareDraft{group: p, index: i, author: s, actor: s.actor, from: position(s.selected), need: need, due: now.Add(time.Second)}
		near := s.nearbyPeers()
		for _, peer := range near {
			if w.squareAudience(d, peer.actor, now) != nil {
				d.audience = append(d.audience, peer.actor)
			}
			if len(d.audience) >= 32 {
				break
			}
		}
		clear(near)
		if len(d.audience) > 0 {
			if b.closed == s {
				d.due = now
				w.squarePost(d, now)
				return
			}
			b.draft = d
			return
		}
	}
}
