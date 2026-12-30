// CT0 NPC transactions. Prices and templates are always server-side.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"l2solo/internal/storage"
)

var errRefused = errors.New("invalid or stale CT0 exchange")

func (s *play) findItem(id int32) *held {
	for i, v := range s.bag() {
		if v.ItemID == id && v.EquippedSlot < 0 {
			return &s.bag()[i]
		}
	}
	return nil
}
func (s *play) count(id int32) int32 {
	if v := s.findItem(id); v != nil {
		return v.Quantity
	}
	return 0
}

func (s *play) spend(ctx context.Context, q *storage.Queries, v *held, amount int32) error {
	return s.spendExceptControl(ctx, q, v, amount, false)
}
func (s *play) spendExceptControl(ctx context.Context, q *storage.Queries, v *held, amount int32, endingPenance bool) error {
	if v != nil && s.game != nil && s.game.gludio != nil && s.game.petFor(v.ItemID) != nil {
		rows, e := q.PetGear(ctx, v.ObjectID)
		if e != nil {
			return e
		}
		if len(rows) > 0 {
			return errRefused
		}
	}
	if v == nil || s.petControl != 0 && v.ObjectID == s.petControl && (!endingPenance || v.ItemID != manacles || !s.sinEater()) || amount <= 0 || v.Quantity < amount || v.EquippedSlot >= 0 {
		return errRefused
	}
	var n int64
	var err error
	if amount == v.Quantity {
		n, err = q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, ObjectID_2: v.ObjectID, ItemID: v.ItemID, Quantity: v.Quantity})
	} else {
		n, err = q.SpendStack(ctx, storage.SpendStackParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, ObjectID_2: v.ObjectID, ItemID: v.ItemID, Quantity: v.Quantity, Amount: amount})
	}
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

// Buying more arrows must grow the equipped stack. Selling and spending
// still use findItem, which excludes equipped gear.
func (s *play) receivingStack(id int32) *held {
	b := s.bag()
	for i := range b {
		v := &b[i]
		if v.ItemID == id && v.EquippedSlot == 8 && (v.def.arrow || v.def.lure) {
			return v
		}
	}
	return s.findItem(id)
}

func (s *play) give(ctx context.Context, q *storage.Queries, id, amount int32) error {
	return s.giveWithReceipt(ctx, q, id, amount, nil)
}

func (s *play) giveWithReceipt(ctx context.Context, q *storage.Queries, id, amount int32, receipt *storage.InterludeItem) error {
	def, ok := s.game.defs[id]
	if !ok || amount <= 0 || (!def.stackable && amount != 1) {
		return errRefused
	}
	if v := s.receivingStack(id); def.stackable && v != nil {
		if v.Quantity > math.MaxInt32-amount {
			return errRefused
		}
		_, err := q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, ObjectID: v.ObjectID, ItemID: id, Amount: amount})
		return err
	}
	if id == 57 {
		_, err := q.PickInterludeAdena(ctx, storage.PickInterludeAdenaParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, Amount: amount})
		return err
	}
	row, err := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, TemplateID: id, Amount: amount})
	if err == nil && receipt != nil {
		*receipt = row
	}
	return err
}

func (s *play) exchange(fn func(context.Context, *storage.Queries) error) error {
	return s.exchangeTx(func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error { return fn(ctx, q) })
}
func (s *play) exchangeTx(fn func(context.Context, *storage.Queries, *sql.Tx) error) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.commitExchange(ctx, fn); err != nil {
		return err
	}
	return s.loadBags(ctx)
}

func (s *play) commitExchange(ctx context.Context, fn func(context.Context, *storage.Queries, *sql.Tx) error) error {
	_, err := s.tryExchange(ctx, fn)
	return err
}

// rolledBack is true only for rejection in the callback followed by a
// successful rollback. Even a server error from Commit is never classified.
func (s *play) tryExchange(ctx context.Context, fn func(context.Context, *storage.Queries, *sql.Tx) error) (rolledBack bool, err error) {
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	committing := false
	defer func() {
		if !committing {
			rolledBack = tx.Rollback() == nil
		}
	}()
	err = fn(ctx, s.game.q.WithTx(tx), tx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, errRefused
	}
	if err != nil {
		return false, err
	}
	committing = true
	return false, tx.Commit()
}

func (s *play) exchangeResult(err error) error {
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	if err != nil {
		return err
	}
	return s.send(s.bag().list(0), s.info())
}
