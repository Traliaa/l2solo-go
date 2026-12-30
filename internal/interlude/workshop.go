// CT0 0.1.27 Dwarven Manufacture, RecipeShop* and RecipeManager. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

type workshopState struct {
	stall, quote *workshop
	managing     bool
	title        string
}
type listing struct{ id, price int32 }

// A new immutable offer, with its own inbox, on every reopening. Only the
// seller's owner loop can accept an order or modify the seller's mana.
type workshop struct {
	offers []listing
	orders chan craftOrder
}
type craftOrder struct {
	id       int32
	customer string
	ready    chan int32
	result   chan int32 // -1 rollback, 0 failed roll, 1 success
}

func (w *workshop) find(id int32) (listing, bool) {
	for _, v := range w.offers {
		if v.id == id {
			return v, true
		}
	}
	return listing{}, false
}
func (p *gamePack) loadNoStore(root string) error {
	raw, err := os.ReadFile(filepath.Join(root, "extra/zones/custom_no_store.xml.json"))
	if err != nil {
		return err
	}
	var list struct {
		Enabled bool `xml:"enabled,attr"`
		Zones   []struct {
			Min   int32  `xml:"minZ,attr"`
			Max   int32  `xml:"maxZ,attr"`
			Shape string `xml:"shape,attr"`
			Nodes []struct {
				X int32 `xml:"X,attr"`
				Y int32 `xml:"Y,attr"`
			} `xml:"node"`
		} `xml:"zone"`
	}
	if err = gamedata.DecodeDefinition(raw, &list); err != nil {
		return err
	}
	if !list.Enabled {
		return nil
	}
	for _, z := range list.Zones {
		a := territory{Min: min(z.Min, z.Max), Max: max(z.Min, z.Max)}
		for _, n := range z.Nodes {
			a.Nodes = append(a.Nodes, xy{n.X, n.Y})
		}
		if z.Shape == "Cuboid" && len(a.Nodes) == 2 {
			l, h := a.Nodes[0], a.Nodes[1]
			a.Nodes = []xy{l, {h.X, l.Y}, h, {l.X, h.Y}}
		} else if z.Shape != "NPoly" || len(a.Nodes) < 3 {
			return errors.New("invalid no-store zone")
		}
		p.noStore = append(p.noStore, a)
	}
	return nil
}
func (s *play) shopSite() bool {
	at := position(s.selected)
	for _, z := range s.game.noStore {
		if z.Min <= at.z && at.z <= z.Max && z.contains(at.x, at.y) {
			return false
		}
	}
	for _, n := range s.visible {
		if distance3(at, n.location()) <= 100 {
			return false
		}
	}
	for _, p := range s.nearbyPeers() {
		if distance3(at, p.view.point) <= 50 {
			return false
		}
	}
	return true
}
func (s *play) shopIdle() bool {
	return s.ownsCharacter() && s.auto == nil && s.fishingSession == nil && len(s.pending) == 0 && len(s.move.path) == 0 && len(s.move.remaining) == 0 && !s.controlled(time.Now(), false) && !time.Now().Before(s.ready)
}
func (s *play) closeShop() error {
	s.managing = false
	if s.stall == nil {
		return nil
	}
	s.stall = nil
	s.bazaar.stock = nil
	s.publishPeer()
	if s.sitting && s.health > 0 {
		if err := s.rest(time.Now(), nil); err != nil {
			return err
		}
	}
	return s.send(s.info())
}
func (s *play) manage(b []byte) error {
	reject := func() error { return s.send(packet{37}) }
	if !s.ownsCharacter() || (s.selected.ClassID != 57 && s.selected.ClassID != 118) || s.craftRank() == 0 || !s.game.report.Warsmith || s.game.trialRecipesOnly || len(s.game.recipes) == 0 {
		return reject()
	}
	switch b[0] {
	case 0xb3:
		if len(b) != 1 {
			return reject()
		}
		return s.closeShop()
	case 0xb1:
		name, rest := readText(b[1:], 29)
		if (!s.managing && s.stall == nil) || len(rest) != 0 || name == "" {
			return reject()
		}
		s.title = name
		if s.stall != nil {
			s.publishPeer()
			return s.send(packet{0xdb}.ints(s.actor.id).text(name))
		}
		return nil
	}
	if !s.shopIdle() {
		return reject()
	}
	if b[0] == 0x45 {
		if err := s.closeShop(); err != nil {
			return err
		}
		if s.sitting {
			if err := s.rest(time.Now(), nil); err != nil {
				return err
			}
		}
	} else if !s.managing || len(b) < 5 || !s.shopSite() {
		return reject()
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	ids, err := s.game.q.WorkshopBook(ctx, storage.WorkshopBookParams{ObjectID: s.actor.id, OwnerName: s.user})
	if err != nil {
		return err
	}
	book := map[int32]bool{}
	for _, id := range ids {
		if r, ok := s.game.recipes[id]; ok && r.Level <= s.craftRank() {
			book[id] = true
		}
	}
	if b[0] == 0x45 {
		s.managing = true
		msg := packet{0xd8}.ints(s.actor.id, s.count(57), 0, int32(len(book)))
		var index int32
		for _, id := range ids {
			if book[id] {
				index++
				msg = msg.ints(id, index)
			}
		}
		return s.send(msg.ints(0))
	}
	count := int(le.Uint32(b[1:]))
	if count < 1 || count > len(book) || len(b) != 5+8*count || s.sitting {
		return reject()
	}
	w := &workshop{orders: make(chan craftOrder)}
	for i := 5; i < len(b); i += 8 {
		v := listing{int32(le.Uint32(b[i:])), int32(le.Uint32(b[i+4:]))}
		if !book[v.id] || v.price < 0 {
			return reject()
		}
		delete(book, v.id)
		w.offers = append(w.offers, v)
	}
	if err = s.rest(time.Now(), nil); err != nil {
		return err
	}
	if !s.sitting {
		return reject()
	}
	s.stall = w
	s.managing = false
	s.quote = nil
	s.publishPeer()
	return s.send(s.info(), packet{0xdb}.ints(s.actor.id).text(s.title))
}

func (s *play) shopList(id int32, v *peerView) error {
	if !s.shopIdle() || s.stall != nil || v == nil || v.shop == nil || v.dead || distance3(position(s.selected), v.point) > 150 {
		return s.send(packet{37})
	}
	s.quote = v.shop
	msg := packet{0xd9}.ints(id, v.shopMP, v.shopMax, s.count(57), int32(len(v.shop.offers)))
	for _, a := range v.shop.offers {
		msg = msg.ints(a.id, 0, a.price)
	}
	return s.send(msg)
}
func (s *play) order(b []byte) error {
	reject := func() error { return s.send(packet{37}) }
	peer, ok := s.peers[s.target]
	if !ok || !s.shopIdle() || s.stall != nil || s.sitting || s.actor == peer.actor {
		return reject()
	}
	v := peer.actor.view.Load()
	if b[0] == 0xb7 && len(b) == 1 {
		return s.shopList(s.target, v)
	}
	if (b[0] == 0xb5 && len(b) != 9) || (b[0] == 0xb6 && len(b) != 13) || v == nil || v.dead || v.shop == nil || v.shop != s.quote || distance3(position(s.selected), v.point) > 150 || int32(le.Uint32(b[1:])) != s.target {
		return reject()
	}
	a, ok := v.shop.find(int32(le.Uint32(b[5:])))
	if !ok {
		return reject()
	}
	info := func(mp int32) packet { return packet{0xda}.ints(s.target, a.id, mp, v.shopMax, -1) }
	if b[0] == 0xb5 {
		return s.send(info(v.shopMP))
	}
	if s.count(57) < a.price {
		return s.send(packet{0x64}.ints(279, 0), packet{37})
	}
	r := s.game.recipes[a.id]
	o := craftOrder{a.id, s.selected.Name, make(chan int32), make(chan int32)}
	select {
	case v.shop.orders <- o:
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-time.After(time.Second):
		return reject()
	}
	// After acceptance, finish the handoff even if either client disconnects.
	if code := <-o.ready; code < 0 {
		return reject()
	} else if code == 24 {
		return s.send(packet{0x64}.ints(24, 0), packet{37})
	}
	outcome, err := s.settleOrder(peer.actor, a, r)
	o.result <- outcome
	var left int32
	if outcome >= 0 {
		left = <-o.result
	}
	if err != nil {
		return s.exchangeResult(err)
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err = s.loadBags(ctx); err != nil {
		return err
	}
	return s.send(s.bag().list(0), s.info(), info(left), orderMessage(v.name, r.Output, a.price, outcome, false))
}
func (s *play) serveOrder() error {
	if s.stall == nil {
		return nil
	}
	if !s.shopIdle() || !s.sitting {
		return s.closeShop()
	}
	if s.bazaar.stock != nil {
		select {
		case req := <-s.bazaar.stock.requests:
			if err := s.fillStock(req); !errors.Is(err, errRefused) {
				return err
			}
			return nil
		default:
		}
	}
	select {
	case o := <-s.stall.orders:
		a, ok := s.stall.find(o.id)
		r := s.game.recipes[o.id]
		if !ok || r.Level > s.craftRank() || s.count(57) > math.MaxInt32-a.price {
			o.ready <- -1
			return nil
		}
		if s.mp < r.Cost.MP {
			o.ready <- 24
			return nil
		}
		o.ready <- 0
		outcome := <-o.result
		if outcome < 0 {
			return nil
		}
		s.mp -= r.Cost.MP
		if s.worldBot {
			s.bazaar.sale(r.ID)
		}
		o.result <- s.mp
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		if err := s.loadBags(ctx); err != nil {
			return err
		}
		s.publishPeer()
		return s.send(s.bag().list(0), s.mana(), orderMessage(o.customer, r.Output, a.price, outcome, true))
	default:
		return nil
	}
}
func orderMessage(name string, item craftItem, price, outcome int32, seller bool) packet {
	id := int32(1146)
	if seller {
		id--
	}
	if outcome == 0 {
		id += 4
	} else if item.Count > 1 {
		return packet{0x64}.ints(id+2, 4, 0).text(name).ints(1, item.Count, 3, item.ID, 1, price)
	}
	return packet{0x64}.ints(id, 3, 0).text(name).ints(3, item.ID, 1, price)
}

func (s *play) settleOrder(seller *participant, a listing, r craftRecipe) (int32, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return -1, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	ids, err := q.LockWorkshopParticipants(ctx, storage.LockWorkshopParticipantsParams{BuyerID: s.actor.id, BuyerName: s.user, SellerID: seller.id, SellerName: seller.owner})
	if err != nil {
		return -1, err
	}
	if len(ids) != 2 {
		return -1, errRefused
	}
	_, err = q.LockWorkshopRecipe(ctx, storage.LockWorkshopRecipeParams{CharacterID: seller.id, RecipeID: r.ID, MinRank: r.Level})
	if errors.Is(err, sql.ErrNoRows) {
		return -1, errRefused
	}
	if err != nil {
		return -1, err
	}
	if a.price > 0 {
		if err = s.spend(ctx, q, s.findItem(57), a.price); err != nil {
			return -1, err
		}
		if _, err = q.PickInterludeAdena(ctx, storage.PickInterludeAdenaParams{OwnerName: seller.owner, ObjectID: seller.id, Amount: a.price}); err != nil {
			return -1, err
		}
	}
	if err = s.payRecipe(ctx, q, r); err != nil {
		return -1, err
	}
	var outcome int32
	if r.Chance == 100 || s.pathRoll(100) < int(r.Chance) {
		if err = s.give(ctx, q, r.Output.ID, r.Output.Count); err != nil {
			return -1, err
		}
		outcome = 1
	}
	if seller.mapBot && s.game.server.ID == 1 && a.price > 0 {
		if err = q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: seller.id, Kind: "craft", Product: r.ID, UnitPrice: a.price, Quantity: 1, Rate: 100}); err != nil {
			return -1, err
		}
	}
	if err = tx.Commit(); err != nil {
		return -1, err
	}
	return outcome, nil
}
