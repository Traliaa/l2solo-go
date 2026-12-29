package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
	"l2solo/internal/storage"
)

func (g *Game) readPetBag(ctx context.Context, q *db.Queries, control int32) (petBag, error) {
	rows, err := q.PetBag(ctx, control)
	if err != nil {
		return nil, err
	}
	items := make(petBag, 0, len(rows))
	for _, r := range rows {
		d, ok := g.defs[r.ItemID]
		if !ok {
			return nil, errors.New("missing pet item definition")
		}
		items = append(items, held{storage.InterludeItem{ObjectID: r.ObjectID, ItemID: r.ItemID, Quantity: r.Quantity, EquippedSlot: r.Slot}, d})
	}
	return items, nil
}

func (s *play) loadPetBag(ctx context.Context) error {
	items, err := s.game.readPetBag(ctx, db.New(s.game.db), s.petControl)
	if err == nil {
		for _, i := range items {
			if i.EquippedSlot >= 0 && (i.EquippedSlot != i.def.slot || i.Quantity != 1 || !s.pet.template.accepts(i.def)) {
				return errors.New("invalid stored pet equipment")
			}
		}
		if s.career.pet.ready == nil {
			if err = s.loadPetTimers(ctx); err != nil {
				return err
			}
		}
		s.career.pet.bag = items
		s.markPetContents(s.petControl, len(items) > 0)
	}
	return err
}

func resizePetItem(ctx context.Context, q *db.Queries, control int32, i held, delta int32) error {
	size := int64(i.Quantity) + int64(delta)
	var n int64
	var err error
	switch {
	case size < 0 || size > math.MaxInt32:
		return errRefused
	case size == 0:
		n, err = q.RemovePetStack(ctx, db.RemovePetStackParams{ControlID: control, ObjectID: i.ObjectID, Quantity: i.Quantity})
	default:
		n, err = q.ResizePetStack(ctx, db.ResizePetStackParams{ControlID: control, ObjectID: i.ObjectID, Quantity: i.Quantity, Amount: int32(size)})
	}
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

func (s *play) careerInventoryRequest(b []byte) error {
	if s.career == nil || s.pet.id == 0 || !s.ownsCharacter() || s.duelControlItem() == nil {
		return s.send(packet{37})
	}
	if len(b) < 5 {
		return errPacket
	}
	id := int32(le.Uint32(b[1:]))
	if id <= 0 {
		return s.send(packet{37})
	}
	if b[0] == 0x8f {
		if len(b) != 5 {
			return errPacket
		}
		a := &s.career.attack
		if s.petDead() || s.career.pet.fed <= 0 || s.seen[id] == nil || !a.hit.IsZero() {
			return s.send(packet{37})
		}
		*a = duelAttack{pickup: s.seen[id], ready: a.ready, pet: s.pet.id}
		return s.duelTick(s.commandTime())
	}
	if b[0] == 0x8a {
		if s.petDead() || s.health <= 0 {
			return s.send(packet{37})
		}
		for _, v := range s.career.pet.bag {
			if v.ObjectID == id && v.def.petSpecies != "" {
				return s.togglePetGear(v)
			}
		}
		return s.feedPet(id, false)
	}
	if b[0] == 0x8b && len(b) != 9 || b[0] == 0x8c && len(b) != 13 {
		return errPacket
	}
	amount := int32(le.Uint32(b[5:]))
	if amount <= 0 {
		return s.send(packet{37})
	}
	refusal := packet{37}
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		q := db.New(tx)
		inventory := storage.New(tx)
		items, err := s.game.readPetBag(ctx, q, r.ControlID)
		if err != nil {
			return err
		}
		if b[0] == 0x8c {
			for _, v := range items {
				if v.ObjectID != id {
					continue
				}
				if err = resizePetItem(ctx, q, r.ControlID, v, -amount); err != nil {
					return err
				}
				return s.give(ctx, inventory, v.ItemID, amount)
			}
			return errRefused
		}
		if r.Hp == 0 {
			refusal = packet{0x64}.ints(590, 0)
			return errRefused
		}
		for _, v := range s.bag() {
			if v.ObjectID != id {
				continue
			}
			if v.def.petRestricted || v.def.category == 3 || v.EquippedSlot != -1 || v.Quantity < amount || s.game.petFor(v.ItemID) != nil || v.def.handler == "SummonItems" {
				refusal = packet{0x64}.ints(544, 0)
				return errRefused
			}
			if !items.fits(v.ItemID, v.def) {
				refusal = packet{0x64}.ints(545, 0)
				return errRefused
			}
			if items.weight()+int64(v.def.weight)*int64(amount) > int64(s.pet.template.stats["load"]) {
				refusal = packet{0x64}.ints(546, 0)
				return errRefused
			}
			if err = s.spend(ctx, inventory, &v, amount); err != nil {
				return err
			}
			return items.add(ctx, q, r.ControlID, v.ItemID, v.def, amount)
		}
		return errRefused
	})
	if errors.Is(err, errRefused) || errors.Is(err, sql.ErrNoRows) {
		return s.send(refusal)
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err = s.loadBags(ctx); err != nil {
		return err
	}
	if err = s.loadPetBag(ctx); err != nil {
		return err
	}
	s.publishPeer()
	return s.send(s.bag().list(0), s.career.pet.bag.list(), s.currentPetInfo(), s.info())
}

// Pet.deleteMe returns every item before destroying the control object.
// Use the same transaction for online decay and an offline timer after restart.
func (g *Game) releasePet(ctx context.Context, owner wolfOwner, control, item int32, now time.Time) error {
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	petDB := db.New(tx)
	row, err := petDB.ActivePet(ctx, owner.character)
	if err != nil {
		return err
	}
	if row.OwnerName != owner.user || row.ControlID != control || row.ItemID != item || row.Hp != 0 || row.UntilMs >= now.UnixMilli() {
		return errRefused
	}
	items, err := g.readPetBag(ctx, petDB, control)
	if err != nil {
		return err
	}
	q := g.q.WithTx(tx)
	if len(items) > 0 {
		if _, err = q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: owner.user, ObjectID: owner.character}); err != nil {
			return err
		}
		existing, err := q.ListInterludeItems(ctx, owner.user)
		if err != nil {
			return err
		}
		b := make(bag, 0, len(existing))
		for _, v := range existing {
			if v.CharacterID == owner.character {
				b = append(b, held{v, g.defs[v.ItemID]})
			}
		}
		session := &play{game: g, user: owner.user, selected: &character{ObjectID: owner.character}, bags: map[int32]bag{owner.character: b}}
		for _, v := range items {
			if err = session.give(ctx, q, v.ItemID, v.Quantity); err != nil {
				return err
			}
		}
	}
	changed, err := q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: owner.user, ObjectID: owner.character, ObjectID_2: control, ItemID: item, Quantity: 1})
	if err != nil {
		return err
	}
	if changed != 1 {
		return errRefused
	}
	return tx.Commit()
}

func (b petBag) fits(id int32, d itemDef) bool {
	if len(b) < 12 {
		return true
	}
	for _, i := range b {
		if i.ItemID == id && d.stackable {
			return true
		}
	}
	return false
}
func (b petBag) add(ctx context.Context, q *db.Queries, control, id int32, d itemDef, amount int32) error {
	if amount <= 0 || !d.stackable && amount != 1 {
		return errRefused
	}
	for _, i := range b {
		if i.ItemID == id && d.stackable {
			return resizePetItem(ctx, q, control, i, amount)
		}
	}
	if len(b) >= 12 {
		return errRefused
	}
	_, err := q.AddPetItem(ctx, db.AddPetItemParams{ControlID: control, ItemID: id, Quantity: amount})
	return err
}
