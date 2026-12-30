package interlude

import "time"

// Both endpoints and their event queues are protected by Game.mu. Only
// each session's owner writes packets or touches its live bag.
type tradeEnd struct {
	peer                                  *participant
	invited, accepted, started, confirmed bool
	deadline                              time.Time
	lines                                 []goodsLine
	pending                               []packet
}

type goodsRequest struct {
	from     *participant
	snapshot *play
	limit    int32
	trade    *tradeEnd
	quote    *privateStore
	order    []goodsLine
	result   chan error
}

func (a *participant) cancelTrade() {
	if d := a.deal; d != nil {
		d.peer.deal = nil
		d.peer.tradeClosed = true
		a.deal = nil
		a.tradeClosed = true
	}
}

func (s *play) marketReadyPlayer() bool {
	return s.shopIdle() && !s.worldBot && !s.localMapBot && s.stall == nil && s.store == nil && !s.sitting && s.mount == 0 && !s.managing && s.actor.match.Load() == nil
}

func (s *play) nearTrader(p *participant) bool {
	if p == nil || p == s.actor || p.mapBot {
		return false
	}
	v := p.view.Load()
	return v.selectable(position(s.selected)) && distance3(position(s.selected), v.point) <= 150
}

func tradeRow(p packet, h held, n int32) packet {
	return p.short(h.def.kind).ints(h.ObjectID, h.ItemID, n).short(h.def.category).short(0).ints(h.def.mask).short(uint16(h.EnchantLevel)).zero(4)
}
func (s *play) tradeWindow(id int32) packet {
	p := packet{0x1e}.ints(id).short(0)
	var count uint16
	for _, h := range s.bag() {
		if s.marketItem(h.ObjectID, h.Quantity, 0) != nil {
			p = tradeRow(p, h, h.Quantity)
			count++
		}
	}
	le.PutUint16(p[5:], count)
	return p
}

func (s *play) tradeButton(b packet) error {
	g, a := s.game, s.actor
	if !s.marketReadyPlayer() {
		return s.send(packet{37})
	}
	now := time.Now()
	g.mu.Lock()
	d := a.deal
	fail := func() error { g.mu.Unlock(); return s.send(packet{37}) }
	if b[0] == 0x15 {
		if len(b) != 5 || d != nil || a.tradeClosed || !s.flood.Allow() {
			return fail()
		}
		p := s.peers[int32(le.Uint32(b[1:]))].actor
		if !s.nearTrader(p) || p.deal != nil || p.tradeClosed || p.goods == nil || g.chat[p] == nil {
			return fail()
		}
		deadline := now.Add(30 * time.Second)
		a.deal = &tradeEnd{peer: p, deadline: deadline}
		p.deal = &tradeEnd{peer: a, invited: true, deadline: deadline, pending: []packet{packet{0x5e}.ints(a.id)}}
		g.mu.Unlock()
		return nil
	}
	if d == nil {
		return fail()
	}
	peer := d.peer.deal
	if now.After(d.deadline) || !s.nearTrader(d.peer) {
		a.cancelTrade()
		return fail()
	}
	switch b[0] {
	case 0x44:
		if len(b) != 5 || !d.invited || d.accepted || len(d.pending) != 0 {
			return fail()
		}
		if le.Uint32(b[1:]) != 1 {
			a.cancelTrade()
			g.mu.Unlock()
			return nil
		}
		d.accepted, peer.accepted = true, true
		d.deadline = now.Add(2 * time.Minute)
		peer.deadline = d.deadline
	case 0x16:
		if len(b) != 13 || !d.started || d.confirmed || peer.confirmed || len(d.lines) >= 100 {
			return fail()
		}
		obj, n := int32(le.Uint32(b[5:])), int32(le.Uint32(b[9:]))
		h := s.marketItem(obj, n, 0)
		if h == nil {
			return fail()
		}
		for _, l := range d.lines {
			if l.object == obj {
				return fail()
			}
		}
		d.lines = append(d.lines, goodsLine{obj, h.ItemID, n, 0, h.EnchantLevel})
		peer.pending = append(peer.pending, tradeRow(packet{0x21}.short(1), *h, n))
		g.mu.Unlock()
		left, change := h.Quantity-n, uint16(3)
		if left == 0 {
			left, change = 1, 2
		}
		return s.send(tradeRow(packet{0x20}.short(1), *h, n), tradeRow(packet{0x74}.short(1).short(change), *h, left))
	case 0x17:
		if len(b) != 5 {
			return fail()
		}
		if le.Uint32(b[1:]) != 1 {
			a.cancelTrade()
			g.mu.Unlock()
			return nil
		}
		// Both players may press OK together. Only undelivered item changes
		// invalidate consent, not the notification of the other player's OK.
		for _, msg := range d.pending {
			if msg[0] != 0x7c {
				return fail()
			}
		}
		if !d.started || d.confirmed || len(peer.lines)+len(d.lines) == 0 {
			return fail()
		}
		d.confirmed = true
		if !peer.confirmed {
			peer.pending = append(peer.pending, packet{0x7c})
			g.mu.Unlock()
			return nil
		}
		g.mu.Unlock()
		err := s.submitGoods(d.peer, goodsRequest{trade: d})
		g.mu.Lock()
		if a.deal == d {
			a.cancelTrade()
		}
		a.tradeClosed = false
		g.mu.Unlock()
		return s.tradeResult(err)
	default:
		return fail()
	}
	g.mu.Unlock()
	return nil
}

func (s *play) tradeResult(err error) error {
	if err != nil {
		if !goodsRejected(err) {
			return err
		}
		return s.send(packet{0x22}.ints(0))
	}
	if err = s.send(packet{0x22}.ints(1)); err != nil {
		return err
	}
	return s.reloadGoods()
}

// The sender waits after handoff: neither session can spend the same goods
// while the receiver commits. A blocked or departed peer cannot accept.
func (s *play) submitGoods(to *participant, r goodsRequest) error {
	r.from = s.actor
	r.snapshot = s.goodsSnapshot()
	r.limit = s.base().maxLoad
	r.result = make(chan error, 1)
	inbox := to.goods
	if r.quote != nil && r.quote.requests != nil {
		inbox = r.quote.requests
	}
	select {
	case inbox <- r:
		return <-r.result
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-time.After(1500 * time.Millisecond):
		return errRefused
	}
}

func (s *play) syncTrade(now time.Time) error {
	g, a := s.game, s.actor
	g.mu.Lock()
	var events []packet
	var start int32
	if d := a.deal; d != nil {
		if !s.marketReadyPlayer() || !s.nearTrader(d.peer) || now.After(d.deadline) {
			a.cancelTrade()
		} else {
			if d.accepted && !d.started {
				start = d.peer.id
				d.started = true
			}
			events = d.pending
			d.pending = nil
		}
	}
	if a.tradeClosed {
		events = []packet{packet{0x22}.ints(0)}
		a.tradeClosed = false
	}
	g.mu.Unlock()
	if start != 0 {
		if err := s.send(s.tradeWindow(start)); err != nil {
			return err
		}
	}
	return s.send(events...)
}

func (s *play) marketTick(now time.Time) error {
	if s.actor == nil || s.actor.goods == nil {
		return nil
	}
	if s.store != nil && (!s.shopIdle() || !s.sitting) {
		return s.closePrivate()
	}
	if err := s.syncTrade(now); err != nil {
		return err
	}
	select {
	case r := <-s.actor.goods:
		if s.ctx.Err() != nil || !s.nearTrader(r.from) || distance3(position(s.selected), position(r.snapshot.selected)) > 150 {
			r.result <- errRefused
			return nil
		}
		if r.trade == nil {
			return s.fillStore(r)
		}
		g := s.game
		g.mu.Lock()
		d := s.actor.deal
		if d == nil || time.Now().After(d.deadline) || d.peer != r.from || r.from.deal != r.trade || !d.confirmed || !r.trade.confirmed || !s.marketReadyPlayer() {
			g.mu.Unlock()
			r.result <- errRefused
			return nil
		}
		g.mu.Unlock()
		err := s.settleGoods(r.snapshot, d.lines, r.trade.lines, r.limit)
		g.mu.Lock()
		s.actor.deal = nil
		r.from.deal = nil
		g.mu.Unlock()
		r.result <- err
		return s.tradeResult(err)
	default:
		return nil
	}
}
