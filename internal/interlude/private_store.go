package interlude

import (
	"math"
	"strings"
	"time"
)

// Immutable once advertised in a peer view. Replacing a quote after each
// fill makes a stale order or retransmission fail without a second debit.
type privateStore struct {
	mode     byte // 1 sell, 3 buy, 8 packaged sale
	title    string
	lines    []goodsLine
	requests chan goodsRequest // set only on world-managed Giran stalls
}
type retailState struct {
	walletTalk         *bartzWalletTalk
	tradeQuestions     [8]bartzTradeQuestion
	store, viewedStore *privateStore
	storeMenu          byte
	storeTitle         string
	launch             chan goodsRequest
}

func (v *privateStore) sign(id int32) packet {
	op := byte(0x9c)
	if v.mode == 3 {
		op = 0xb9
	}
	return packet{op}.ints(id).text(v.title)
}

func (s *play) closePrivate() error {
	s.retailState = retailState{}
	s.publishPeer()
	if s.sitting && s.health > 0 {
		if err := s.rest(time.Now(), nil); err != nil {
			return err
		}
	}
	return s.send(s.info())
}

func (s *play) storeManage(mode byte) error {
	if s.store != nil {
		if err := s.closePrivate(); err != nil {
			return err
		}
	}
	if !s.privateOwnerReady() || !s.shopSite() {
		return s.send(packet{37})
	}
	s.retailState = retailState{storeMenu: mode, launch: s.launch}
	var list packet
	var n int32
	seen := map[int32]bool{}
	for _, h := range s.bag() {
		if h.ItemID == 57 || s.marketItem(h.ObjectID, h.Quantity, 0) == nil {
			continue
		}
		d := h.def
		if mode == 3 {
			if seen[h.ItemID] {
				continue
			}
			seen[h.ItemID] = true
			list = list.ints(h.ItemID).short(0).ints(h.Quantity, d.price).short(0).ints(d.mask).short(d.category)
		} else {
			list = list.ints(int32(d.category), h.ObjectID, h.ItemID, h.Quantity).short(0).short(uint16(h.EnchantLevel)).short(0).ints(d.mask, d.price)
		}
		n++
	}
	p := packet{0x9a}.ints(s.actor.id, 0, s.count(57), n)
	if mode == 3 {
		p = packet{0xb7}.ints(s.actor.id, s.count(57), n)
	}
	return s.send(append(p, list...).ints(0))
}

func (s *play) storeCommand(b packet) error {
	fail := func() error { return s.send(packet{37}) }
	switch b[0] {
	case 0x73, 0x90:
		if len(b) != 1 && len(b) != 5 {
			return fail()
		}
		if b[0] == 0x90 {
			return s.storeManage(3)
		}
		return s.storeManage(1)
	case 0x76, 0x93:
		if s.store != nil {
			return s.closePrivate()
		}
		s.storeMenu = 0
		return nil
	case 0x77, 0x94:
		text, tail := readText(b[1:], 29)
		if len(tail) != 0 || len(b) < 3 || b[len(b)-1] != 0 || b[len(b)-2] != 0 || s.storeMenu == 0 && s.store == nil {
			return fail()
		}
		s.storeTitle = strings.TrimSpace(text)
		if s.store != nil {
			next := *s.store
			next.title = s.storeTitle
			s.store = &next
			s.publishPeer()
			return s.send(next.sign(s.actor.id))
		}
		return nil
	case 0x79, 0x96:
		return s.storeOrder(b)
	}
	if !s.privateOwnerReady() || !s.shopSite() {
		return fail()
	}
	v := &privateStore{mode: s.storeMenu, title: s.storeTitle, requests: s.launch}
	width := 12
	if b[0] == 0x74 {
		if v.mode != 1 || len(b) < 9 || le.Uint32(b[1:]) > 1 {
			return fail()
		}
		if le.Uint32(b[1:]) == 1 {
			v.mode = 8
		}
		b = b[4:]
	} else {
		if v.mode != 3 || len(b) < 5 {
			return fail()
		}
		width = 16
	}
	n := int(le.Uint32(b[1:]))
	if n < 1 || n > 8 || len(b) != 5+n*width {
		return fail()
	}
	seen := map[int32]bool{}
	var total int64
	for off := 5; off < len(b); off += width {
		id := int32(le.Uint32(b[off:]))
		qty, price := int32(le.Uint32(b[off+width-8:])), int32(le.Uint32(b[off+width-4:]))
		if qty < 1 || price < 1 || seen[id] || int64(qty)*int64(price) > math.MaxInt32-total {
			return fail()
		}
		total += int64(qty) * int64(price)
		seen[id] = true
		if v.mode == 3 {
			h := s.findItem(id)
			if id == 57 || h == nil || s.marketItem(h.ObjectID, 1, 0) == nil {
				return fail()
			}
			v.lines = append(v.lines, goodsLine{item: id, qty: qty, price: price})
		} else {
			h := s.marketItem(id, qty, 0)
			if h == nil || h.ItemID == 57 {
				return fail()
			}
			v.lines = append(v.lines, goodsLine{id, h.ItemID, qty, price, h.EnchantLevel})
		}
	}
	if v.mode == 3 && total > int64(s.count(57)) || v.mode != 3 && total+int64(s.count(57)) > math.MaxInt32 {
		return fail()
	}
	if err := s.rest(time.Now(), nil); err != nil {
		return err
	}
	if !s.sitting {
		return fail()
	}
	s.store = v
	s.storeMenu = 0
	s.publishPeer()
	return s.send(s.info(), v.sign(s.actor.id))
}

func (s *play) viewPrivate(id int32, v *privateStore) error {
	if !s.marketReadyPlayer() || !s.nearPrivate(s.peers[id].actor, v) {
		return s.send(packet{37})
	}
	s.viewedStore = v
	if v.mode == 3 {
		p := packet{0xb8}.ints(id, s.count(57), 0)
		var count int32
		for _, l := range v.lines {
			for _, h := range s.bag() {
				if h.ItemID != l.item || h.EnchantLevel != 0 || s.marketItem(h.ObjectID, 1, 0) == nil {
					continue
				}
				d := h.def
				p = p.ints(h.ObjectID, h.ItemID).short(0).ints(min(h.Quantity, l.qty), d.price).short(0).ints(d.mask).short(d.category).ints(l.price, l.qty)
				count++
			}
		}
		le.PutUint32(p[9:], uint32(count))
		return s.send(p)
	}
	var pack int32
	if v.mode == 8 {
		pack = 1
	}
	p := packet{0x9b}.ints(id, pack, s.count(57), int32(len(v.lines)))
	for _, l := range v.lines {
		d := s.game.defs[l.item]
		p = p.ints(int32(d.category), l.object, l.item, l.qty).short(0).short(uint16(l.enchant)).short(0).ints(d.mask, l.price, d.price)
	}
	return s.send(p)
}

func (s *play) storeOrder(b packet) error {
	fail := func() error { return s.send(packet{37}) }
	v := s.viewedStore
	peer := s.peers[s.target].actor
	if !s.marketReadyPlayer() || v == nil || len(b) < 9 || int32(le.Uint32(b[1:])) != s.target || !s.nearPrivate(peer, v) || (v.mode == 3) != (b[0] == 0x96) {
		return fail()
	}
	width := 12
	if v.mode == 3 {
		width = 20
	}
	n := int(le.Uint32(b[5:]))
	if n < 1 || n > 100 || len(b) != 9+n*width {
		return fail()
	}
	var lines []goodsLine
	for off := 9; off < len(b); off += width {
		l := goodsLine{object: int32(le.Uint32(b[off:])), qty: int32(le.Uint32(b[off+width-8:])), price: int32(le.Uint32(b[off+width-4:]))}
		if v.mode == 3 {
			l.item = int32(le.Uint32(b[off+4:]))
		}
		lines = append(lines, l)
	}
	s.viewedStore = nil
	err := s.submitGoods(peer, goodsRequest{quote: v, order: lines})
	if goodsRejected(err) {
		return fail()
	}
	if err != nil {
		return err
	}
	return s.reloadGoods()
}

func (v *privateStore) priceOrder(order []goodsLine) ([]goodsLine, []goodsLine, int32) {
	left := append([]goodsLine(nil), v.lines...)
	seen := map[int32]bool{}
	var price int64
	var goods []goodsLine
	for _, req := range order {
		if req.qty <= 0 || req.price <= 0 || seen[req.object] {
			return nil, nil, 0
		}
		seen[req.object] = true
		found := false
		for i, l := range left {
			if v.mode == 3 && l.item != req.item || v.mode != 3 && l.object != req.object {
				continue
			}
			if req.price != l.price || req.qty > l.qty || v.mode == 8 && req.qty != l.qty {
				return nil, nil, 0
			}
			left[i].qty -= req.qty
			l.object = req.object
			l.qty = req.qty
			price += int64(l.price) * int64(l.qty)
			if price > math.MaxInt32 {
				return nil, nil, 0
			}
			goods = append(goods, l)
			found = true
			break
		}
		if !found {
			return nil, nil, 0
		}
	}
	var remaining []goodsLine
	for _, l := range left {
		if l.qty > 0 {
			remaining = append(remaining, l)
		}
	}
	if v.mode == 8 && len(remaining) > 0 {
		return nil, nil, 0
	}
	return goods, remaining, int32(price)
}

func (s *play) privateOrder(r goodsRequest) (own, theirs, remaining []goodsLine, ok bool) {
	v := s.store
	if v == nil || v != r.quote || !s.sitting || !s.shopIdle() {
		return
	}
	goods, left, price := v.priceOrder(r.order)
	if price <= 0 {
		return
	}
	payer := r.snapshot
	if v.mode == 3 {
		payer = s
	}
	gold := payer.findItem(57)
	if gold == nil || gold.Quantity < price {
		return
	}
	pay := []goodsLine{{object: gold.ObjectID, item: 57, qty: price}}
	if v.mode == 3 {
		goods, pay = pay, goods
	}
	return goods, pay, left, true
}

func (s *play) fillStore(r goodsRequest) error {
	goods, pay, left, ok := s.privateOrder(r)
	if !ok {
		r.result <- errRefused
		return nil
	}
	err := s.settleGoods(r.snapshot, goods, pay, r.limit)
	r.result <- err
	if goodsRejected(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = s.privateRemainder(left); err != nil {
		return err
	}
	return s.reloadGoods()
}

func (s *play) privateRemainder(left []goodsLine) error {
	if len(left) == 0 {
		return s.closePrivate()
	}
	next := *s.store
	next.lines = left
	s.store = &next
	s.publishPeer()
	return nil
}
