package interlude

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// Only the seller's tick may mutate the stall. Peers see immutable offers.
// A customer waits for its own order before processing another packet.
type stockBook struct {
	rows     []stockRow
	requests chan stockRequest
}
type stockRow struct {
	cmd         string
	item, price int32
	bid         bool
}
type stockRequest struct {
	customer *play
	row      stockRow
	done     chan error
}

func (s *play) loadRates() error {
	if s.bazaar.loaded || s.game.server.ID != 1 {
		return nil
	}
	rows, err := s.game.q.BotMarketRates(s.ctx, s.actor.id)
	if err != nil {
		return err
	}
	s.bazaar.rates = make(map[int32]int32, len(rows))
	for _, r := range rows {
		s.bazaar.rates[r.Product] = r.Rate
	}
	s.bazaar.loaded = true
	return nil
}
func (s *play) saveRates() error {
	s.bazaar.reprice(s.stall.offers)
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	for _, v := range s.stall.offers {
		if err = q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: s.actor.id, Kind: "rate", Product: v.id, Rate: s.bazaar.rates[v.id], UnitPrice: s.ask(s.game.recipes[v.id])}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *play) stockOffers() *stockBook {
	book := &stockBook{requests: make(chan stockRequest)}
	needs := map[int32]int32{}
	for _, a := range s.stall.offers {
		for _, v := range s.game.recipes[a.id].Materials {
			d := s.game.defs[v.ID]
			if v.ID != 57 && d.stackable && d.category != 3 && !d.petRestricted && !d.noSale && d.price > 0 && d.slot < 0 && d.potion == nil && len(d.herb) == 0 {
				needs[v.ID] = max(needs[v.ID], v.Count)
			}
		}
	}
	var ids []int32
	for id := range needs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		have := s.count(id)
		if have == needs[id] {
			continue
		}
		bid := have < needs[id]
		price := s.game.defs[id].price
		if bid {
			price = max(1, int32(int64(price)*3/4))
			if price > s.count(57)/2 {
				continue
			}
		}
		book.rows = append(book.rows, stockRow{"_bbsmarket " + rand.Text(), id, price, bid})
	}
	return book
}

func (b *play) marketBoard(cmd string) (string, error) {
	if !b.shopIdle() || b.stall != nil || b.sitting || b.actor.match.Load() != nil {
		return "Торговля сейчас недоступна.", nil
	}
	var out strings.Builder
	out.WriteString("Лавки рядом. Цена за одну единицу в аденах.<br>")
	var ids []int32
	for id := range b.peers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	page := 0
	if value, ok := strings.CutPrefix(cmd, "_bbsmarket page "); ok {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 100000 {
			return "Страница недоступна.", nil
		}
		page = n
		cmd = "_bbsmarket"
	}
	count := 0
	for _, id := range ids {
		a := b.peers[id].actor
		v := a.view.Load()
		if v == nil || v.stock == nil || v.dead || distance3(position(b.selected), v.point) > 150 {
			continue
		}
		for _, r := range v.stock.rows {
			if r.cmd == cmd {
				req := stockRequest{b, r, make(chan error, 1)}
				select {
				case v.stock.requests <- req:
				case <-time.After(time.Second):
					return "Предложение устарело.", nil
				case <-b.ctx.Done():
					return "", b.ctx.Err()
				}
				// Once accepted the seller must finish before the customer's session resumes.
				if err := <-req.done; err != nil {
					if errors.Is(err, errRefused) {
						return "Условия сделки изменились.", nil
					}
					return "", err
				}
				if err := b.send(b.bag().list(0), b.info()); err != nil {
					return "", err
				}
				return "Сделка завершена. Обновите список лавок.", nil
			}
			index := count
			count++
			if index/8 != page {
				continue
			}
			verb := "Купить"
			if r.bid {
				verb = "Продать"
			}
			name := []rune(b.game.defs[r.item].marketName)
			if len(name) > 38 {
				name = name[:38]
			}
			fmt.Fprintf(&out, `<br><a action="bypass %s">%s %s #%d за %d (%s)</a>`, r.cmd, verb, html.EscapeString(string(name)), r.item, r.price, html.EscapeString(v.name))
		}
	}
	if cmd != "_bbsmarket" {
		return "Предложение устарело.", nil
	}
	if page > 0 {
		fmt.Fprintf(&out, `<br><a action="bypass _bbsmarket page %d">Назад</a>`, page-1)
	}
	if count > (page+1)*8 {
		fmt.Fprintf(&out, `<br><a action="bypass _bbsmarket page %d">Далее</a>`, page+1)
	}
	if count == 0 {
		out.WriteString("Нет доступных предложений.")
	}
	return out.String(), nil
}

func (s *play) fillStock(req stockRequest) (err error) {
	b, r := req.customer, req.row
	defer func() { req.done <- err }()
	if !s.worldBot || s.game.server.ID != 1 || b == s || b.game != s.game || !b.shopIdle() || !s.openForBusiness() || !slices.Contains(s.bazaar.stock.rows, r) || b.peers[s.actor.id].actor != s.actor {
		return errRefused
	}
	from, to := position(b.selected), position(s.selected)
	if distance3(from, to) > 150 || !s.game.geo.canSeeTarget(from, to) {
		return errRefused
	}
	valid := false
	for _, x := range s.stockOffers().rows {
		if x.item == r.item && x.bid == r.bid && x.price == r.price {
			valid = true
			break
		}
	}
	if !valid {
		return errRefused
	}
	buyer, seller, kind := b, s, "ask"
	if r.bid {
		buyer, seller, kind = s, b, "bid"
	}
	if buyer.count(57) < r.price || seller.count(r.item) < 1 || seller.count(57) > math.MaxInt32-r.price {
		return errRefused
	}
	for _, p := range []*play{buyer, seller} {
		item, qty := r.item, int32(1)
		if p == seller {
			item, qty = 57, r.price
		}
		limit := 80
		if dwarfCraftLimit(p.selected.ClassID) > 0 {
			limit = 100
		}
		if p.receivingStack(item) == nil && len(p.bag()) >= limit {
			return errRefused
		}
		weight := int64(qty) * int64(s.game.defs[item].weight)
		for _, h := range p.bag() {
			weight += int64(h.Quantity) * int64(h.def.weight)
		}
		if weight > int64(p.base().maxLoad) {
			return errRefused
		}
	}
	err = s.exchange(func(ctx context.Context, q *storage.Queries) error {
		ids, e := q.LockMarketPair(ctx, storage.LockMarketPairParams{CustomerID: b.actor.id, CustomerName: b.user, MerchantID: s.actor.id, MerchantName: s.user})
		if e != nil {
			return e
		}
		if len(ids) != 2 {
			return errRefused
		}
		if e = buyer.spend(ctx, q, buyer.findItem(57), r.price); e != nil {
			return e
		}
		if e = seller.spend(ctx, q, seller.findItem(r.item), 1); e != nil {
			return e
		}
		if e = buyer.give(ctx, q, r.item, 1); e != nil {
			return e
		}
		if e = seller.give(ctx, q, 57, r.price); e != nil {
			return e
		}
		return q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: s.actor.id, Kind: kind, Product: r.item, UnitPrice: r.price, Quantity: 1, Rate: 100})
	})
	if err != nil {
		return err
	}
	s.bazaar.stock = s.stockOffers()
	s.publishPeer()
	return b.loadBags(b.ctx)
}
