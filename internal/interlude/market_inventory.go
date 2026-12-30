package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/storage"
)

// Object IDs and quantities come from an offer, all other properties from
// the server. No pet ownership or equipment state can be lost on transfer.
type goodsLine struct{ object, item, qty, price, enchant int32 }

func (s *play) marketItem(object int32, qty int32, op byte) *held {
	for i := range s.bag() {
		h := &s.bag()[i]
		if h.ObjectID != object {
			continue
		}
		d, id := h.def, h.ItemID
		if qty <= 0 || qty > h.Quantity || (!d.stackable && (qty != 1 || h.Quantity != 1)) || (h.EquippedSlot >= 0 && op != 0x72) || d.category == 3 || len(d.herb) > 0 || h.ObjectID == s.petControl || id == collarID || id == manacles || id >= 3500 && id <= 3502 || id >= 4422 && id <= 4424 || s.game.petFor(id) != nil || d.etcType == "PET_COLLAR" {
			return nil
		}
		switch op {
		case 0x59, 0x72:
			if d.noDestroy || id == 57 {
				return nil
			}
		case 0x12:
			if d.noDrop || d.noTrade || h.EnchantLevel != 0 {
				return nil
			}
		default:
			if d.noTrade {
				return nil
			}
		}
		return h
	}
	return nil
}

func (s *play) takeGoods(ctx context.Context, q *storage.Queries, h *held, qty int32) error {
	// A control object with dependent rows would cascade-delete the pet.
	linked, err := q.MarketPetControl(ctx, h.ObjectID)
	if err != nil {
		return err
	}
	if linked {
		return errRefused
	}
	if err := s.spend(ctx, q, h, qty); err != nil {
		return err
	}
	if h.Quantity == qty {
		return q.ClearItemBindings(ctx, storage.ClearItemBindingsParams{CharacterID: s.selected.ObjectID, TargetID: h.ObjectID})
	}
	return nil
}

var destroyDiagnostics = rate.NewLimiter(2, 8)

func (s *play) rejectInventory(b packet, reason string) error {
	if len(b) == 0 || b[0] != 0x59 {
		return s.send(packet{37})
	}
	if destroyDiagnostics.Allow() {
		slog.Info("CT0 destroy refused", "server", s.game.server.ID, "length", len(b), "reason", reason)
	}
	msg := int32(98)
	switch reason {
	case "trade", "store", "workshop":
		msg = 1065
	case "quantity":
		msg = 163
	}
	return s.send(packet{0x64}.ints(msg, 0), packet{37})
}

func (s *play) removeGoods(b packet) error {
	fail := func(reason string) error { return s.rejectInventory(b, reason) }
	if len(b) == 0 {
		return fail("length")
	}
	switch b[0] {
	case 0x12:
		if len(b) != 21 || !s.shopIdle() || s.sitting {
			return fail("drop")
		}
	case 0x59:
		// RequestDestroyItem is exactly two int32 fields after the opcode.
		if len(b) != 9 {
			return fail("length")
		}
		if !s.ownsCharacter() {
			return fail("owner")
		}
		// Destroying a bag item is not a shop operation. Walking, sitting
		// and a completed cast's recovery do not reserve inventory.
		if s.auto != nil || len(s.pending) != 0 || s.fishingSession != nil || s.controlled(time.Now(), false) {
			return fail("busy")
		}
		if s.managing || s.storeMenu != 0 {
			return fail("store")
		}
	default:
		return fail("opcode")
	}
	if s.actor.match.Load() != nil || s.mount != 0 || s.stall != nil || s.store != nil || s.worldBot || s.localMapBot {
		return fail("state")
	}
	qty := int32(le.Uint32(b[5:]))
	if qty <= 0 {
		return fail("quantity")
	}
	object := int32(le.Uint32(b[1:]))
	h := s.marketItem(object, qty, b[0])
	if h == nil {
		for _, v := range s.bag() {
			if v.ObjectID != object {
				continue
			}
			if qty > v.Quantity || !v.def.stackable && qty != 1 {
				return fail("quantity")
			}
			if v.EquippedSlot >= 0 {
				return fail("equipped")
			}
			return fail("protected")
		}
		return fail("missing")
	}
	var drops []*pile
	if b[0] == 0x12 {
		// Never teleport an item to coordinates supplied by the client.
		v := &pile{token: newDropToken(), saved: true, item: h.ItemID, count: qty, point: position(s.selected), at: time.Now(), duration: 10 * time.Minute}
		if h.def.stackable {
			v.stack = 1
		}
		drops = []*pile{v}
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	stale := false
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := s.lockGoods(ctx, q); err != nil {
			stale = errors.Is(err, errRefused)
			return err
		}
		if err := s.takeGoods(ctx, q, h, qty); err != nil {
			return err
		}
		return saveKillDrops(ctx, q, drops)
	})
	if err != nil {
		if b[0] == 0x59 && goodsRejected(err) {
			if stale {
				// Refresh on mismatch, never replay a destructive request.
				if e := s.reloadGoods(); e != nil {
					return e
				}
				return fail("stale_bag")
			}
			return fail("protected")
		}
		if b[0] == 0x59 && destroyDiagnostics.Allow() {
			slog.Warn("CT0 destroy transaction failed", "server", s.game.server.ID)
		}
		return s.exchangeResult(err)
	}
	if drops == nil {
		err = s.destroyUpdate(*h, qty)
		if err != nil && destroyDiagnostics.Allow() {
			slog.Warn("CT0 destroy refresh failed after commit", "server", s.game.server.ID)
		}
		return err
	}
	// A committed drop must be visible even if the subsequent bag refresh fails.
	s.game.ground.publish(drops)
	if err = s.reloadGoods(); err != nil {
		return err
	}
	return s.syncLoot(time.Now())
}

func (s *play) destroyUpdate(item held, qty int32) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.loadBags(ctx); err != nil {
		return err
	}
	item.Quantity -= qty
	change := uint16(2)
	if item.Quantity == 0 {
		change = 3
	}
	update := item.appendInventoryItem(packet{0x27}.short(1).short(change))
	_, load, _ := s.attributes()
	msg := packet{0x64}.ints(302, 1, 3, item.ItemID)
	if qty > 1 {
		msg = packet{0x64}.ints(301, 2, 3, item.ItemID, 1, qty)
	}
	if err := s.send(update, packet{0x0e}.ints(s.selected.ObjectID, 1, 14, load), msg); err != nil {
		return err
	}
	// Keep the full refresh for encumbrance, bindings and concurrent grants.
	return s.goodsUpdate()
}

func (s *play) goodsUpdate() error {
	bar, err := s.shortcutInit(s.ctx)
	if err != nil {
		return err
	}
	return s.send(s.bag().list(0), s.info(), bar)
}

func (s *play) lockGoods(ctx context.Context, q *storage.Queries) error {
	rows, err := q.LockMarketBag(ctx, s.selected.ObjectID)
	if err != nil {
		return err
	}
	if len(rows) != len(s.bag()) {
		return errRefused
	}
	live := make(map[int32]storage.InterludeItem, len(rows))
	for _, h := range s.bag() {
		live[h.ObjectID] = h.InterludeItem
	}
	for _, row := range rows {
		if row != live[row.ObjectID] {
			return errRefused
		}
	}
	return nil
}

// Debit both inventories before crediting either. Use private bag slices:
// an aborted transaction must never change a live session.
func (s *play) goodsSnapshot() *play {
	c := *s.selected
	return &play{game: s.game, user: s.user, selected: &c, life: life{petControl: s.petControl}, bags: map[int32]bag{c.ObjectID: append(bag(nil), s.bag()...)}}
}

func (s *play) debitGoods(ctx context.Context, q *storage.Queries, lines []goodsLine) error {
	used := map[int32]bool{}
	for _, line := range lines {
		h := s.marketItem(line.object, line.qty, 0)
		if h == nil || used[line.object] || h.ItemID != line.item || h.EnchantLevel != line.enchant {
			return errRefused
		}
		used[line.object] = true
		if err := s.takeGoods(ctx, q, h, line.qty); err != nil {
			return err
		}
		h.Quantity -= line.qty
	}
	left := s.bag()[:0]
	for _, v := range s.bag() {
		if v.Quantity > 0 {
			left = append(left, v)
		}
	}
	s.bags[s.selected.ObjectID] = left
	return nil
}

func (s *play) creditGoods(ctx context.Context, q *storage.Queries, lines []goodsLine, limit int32) error {
	id := s.selected.ObjectID
	for _, line := range lines {
		d, ok := s.game.defs[line.item]
		if !ok || !fitsLootWeight(s.bag(), limit, d, line.qty) {
			return errRefused
		}
		if h := s.receivingStack(line.item); h != nil && d.stackable {
			if h.Quantity > math.MaxInt32-line.qty {
				return errRefused
			}
			if err := s.give(ctx, q, line.item, line.qty); err != nil {
				return err
			}
			h.Quantity += line.qty
			continue
		}
		if len(s.bag()) >= 100 {
			return errRefused
		}
		row, err := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: s.user, ObjectID: id, TemplateID: line.item, Amount: line.qty})
		if err != nil {
			return err
		}
		if line.enchant != 0 {
			if d.stackable || d.enchant == nil || line.qty != 1 {
				return errRefused
			}
			n, e := q.SetEnchant(ctx, storage.SetEnchantParams{CharacterID: id, ObjectID: row.ObjectID, Level: line.enchant})
			if e != nil {
				return e
			}
			if n != 1 {
				return errRefused
			}
			row.EnchantLevel = line.enchant
		}
		s.bags[id] = append(s.bag(), held{row, d})
	}
	return nil
}

func (s *play) settleGoods(other *play, own, theirs []goodsLine, otherLimit int32) error {
	a, b := s.goodsSnapshot(), other
	if a.game != b.game || a.selected.ObjectID == b.selected.ObjectID || len(own)+len(theirs) == 0 {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := exchangeGoods(ctx, s.game.q.WithTx(tx), a, b, own, theirs, s.base().maxLoad, otherLimit); err != nil {
		return err
	}
	return tx.Commit()
}

// Both the player protocol and the world bot loop supply private snapshots.
// The caller owns the transaction and publishes bags only after commit.
func exchangeGoods(ctx context.Context, q *storage.Queries, a, b *play, own, theirs []goodsLine, ownLimit, otherLimit int32) error {
	ids, err := q.LockMarketPair(ctx, storage.LockMarketPairParams{CustomerID: a.selected.ObjectID, CustomerName: a.user, MerchantID: b.selected.ObjectID, MerchantName: b.user})
	if err != nil {
		return err
	}
	if len(ids) != 2 {
		return errRefused
	}
	for _, p := range []*play{a, b} {
		if err = p.lockGoods(ctx, q); err != nil {
			return err
		}
	}
	for _, side := range []struct {
		p     *play
		lines []goodsLine
	}{{a, own}, {b, theirs}} {
		if err = side.p.debitGoods(ctx, q, side.lines); err != nil {
			return err
		}
	}
	if err = a.creditGoods(ctx, q, theirs, ownLimit); err != nil {
		return err
	}
	if err = b.creditGoods(ctx, q, own, otherLimit); err != nil {
		return err
	}
	return nil
}

func (s *play) reloadGoods() error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.loadBags(ctx); err != nil {
		return err
	}
	return s.goodsUpdate()
}

func goodsRejected(err error) bool {
	return errors.Is(err, errRefused) || errors.Is(err, sql.ErrNoRows)
}
