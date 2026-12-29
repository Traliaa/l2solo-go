//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"l2solo/internal/storage"
)

// Cursors are shared across membership changes. TryLock avoids waiting for
// another picker while the pulse already owns database locks.
type pickupResult struct {
	xid     string
	journal lootIntent
	staged  bool
	coins   map[*play]storage.InterludeItem
	goods   []pendingPickup
	refused map[*pile]bool
	cursors map[*lootCursor]int
	players map[int32]*play
	changes []storage.InterludeItem
}

func (b *pickupResult) unlock() {
	for c := range b.cursors {
		c.mu.Unlock()
	}
}
func (b *pickupResult) publish(g *Game) {
	for c, next := range b.cursors {
		c.index = next
	}
	for _, row := range b.changes {
		s := b.players[row.CharacterID]
		items := s.bag()
		i := slices.IndexFunc(items, func(v held) bool { return v.ObjectID == row.ObjectID })
		if i >= 0 {
			items[i].InterludeItem = row
		} else {
			s.bags[row.CharacterID] = append(items, held{row, g.defs[row.ItemID]})
		}
	}
}

type goodsChange struct {
	Owner  int32 `json:"owner"`
	Item   int32 `json:"item"`
	Object int32 `json:"object"`
	Before int32 `json:"prior"`
	After  int32 `json:"qty"`
}

// Work against the transaction's inventory, including potions and coins
// already written this pulse. New slots have object ID zero until INSERT.
func (b *pickupResult) writeGoods(ctx context.Context, tx *sql.Tx, g *Game) error {
	if len(b.goods) == 0 {
		return nil
	}
	b.players = map[int32]*play{}
	b.cursors = map[*lootCursor]int{}
	b.refused = map[*pile]bool{}
	owners := []storage.PickInterludeAdenaParams{}
	for _, p := range b.goods {
		c := p.roster.cursor
		if _, ok := b.cursors[c]; !ok {
			if !c.mu.TryLock() {
				b.refused[p.drop] = true
				continue
			}
			b.cursors[c] = c.index
		}
		for i, s := range p.recipients {
			if s == nil {
				continue
			}
			id := s.selected.ObjectID
			if s.actor != p.roster.members[i] || id != s.actor.id || b.players[id] != nil && b.players[id] != s {
				return errors.New("invalid loot participant")
			}
			if b.players[id] == nil {
				b.players[id] = s
				owners = append(owners, storage.PickInterludeAdenaParams{ObjectID: id, OwnerName: s.user})
			}
		}
	}
	if len(owners) == 0 {
		return nil
	}
	raw, err := json.Marshal(owners)
	if err != nil {
		return err
	}
	if err = b.lockOwners(ctx, tx, raw, len(owners)); err != nil {
		return err
	}
	roster := map[int32]*lootRecipient{}
	for id, s := range b.players {
		roster[id] = &lootRecipient{a: s.actor}
	}
	before := map[int32]int32{}
	rows, err := tx.QueryContext(ctx, `/* PartyGoodsBags */ SELECT i.character_id,i.object_id,i.item_id,i.quantity,i.equipped_slot
 FROM interlude_items i JOIN jsonb_to_recordset($1::jsonb) b(object_id int) ON i.character_id=b.object_id
 ORDER BY i.character_id,i.object_id`, raw)
	if err != nil {
		return err
	}
	defer func(r *sql.Rows) { _ = r.Close() }(rows)
	for rows.Next() {
		var h held
		if err = rows.Scan(&h.CharacterID, &h.ObjectID, &h.ItemID, &h.Quantity, &h.EquippedSlot); err != nil {
			return err
		}
		before[h.ObjectID] = h.Quantity
		m := roster[h.CharacterID]
		m.items = append(m.items, h)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, p := range b.goods {
		if !b.refused[p.drop] && !b.allocate(p, roster, g.defs[p.drop.item]) {
			b.refused[p.drop] = true
		}
	}
	var changes []goodsChange
	for id, m := range roster {
		for _, v := range m.items {
			if old := before[v.ObjectID]; old != v.Quantity {
				changes = append(changes, goodsChange{id, v.ItemID, v.ObjectID, old, v.Quantity})
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	b.journal.Goods = changes
	for id, s := range b.players {
		b.journal.Owners = append(b.journal.Owners, storage.PickInterludeAdenaParams{ObjectID: id, OwnerName: s.user})
	}
	return b.applyGoods(ctx, tx, changes)
}
func (b *pickupResult) applyGoods(ctx context.Context, tx *sql.Tx, changes []goodsChange) error {
	raw, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `/* PartyGoodsWrite */
 WITH incoming AS (SELECT * FROM jsonb_to_recordset($1::jsonb) AS x(owner int,item int,object int,prior int,qty int)),
 updated AS (
 UPDATE interlude_items i SET quantity=x.qty FROM incoming x
 WHERE i.object_id=x.object AND i.character_id=x.owner AND i.item_id=x.item
 AND i.equipped_slot=-1 AND i.quantity=x.prior AND x.qty>x.prior RETURNING i.*),
 added AS (
 INSERT INTO interlude_items(character_id,item_id,quantity)
 SELECT owner,item,qty FROM incoming WHERE object=0 AND qty>0 RETURNING *)
 SELECT character_id,object_id,item_id,quantity,equipped_slot,enchant_level FROM updated
 UNION ALL SELECT character_id,object_id,item_id,quantity,equipped_slot,enchant_level FROM added`, raw)
	if err != nil {
		return err
	}
	defer func(r *sql.Rows) { _ = r.Close() }(rows)
	for rows.Next() {
		var v storage.InterludeItem
		if err = rows.Scan(&v.CharacterID, &v.ObjectID, &v.ItemID, &v.Quantity, &v.EquippedSlot, &v.EnchantLevel); err != nil {
			return err
		}
		b.changes = append(b.changes, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(b.changes) != len(changes) {
		return errors.New("incomplete party loot write")
	}
	return nil
}

// A material pile or a group of distinct equipment objects goes to a
// single recipient. Refusal must not consume a slot or move the cursor.
func (b *pickupResult) allocate(p pendingPickup, roster map[int32]*lootRecipient, d itemDef) bool {
	r, v := p.roster, p.drop
	group := make([]*lootRecipient, 0, len(p.recipients))
	for _, s := range p.recipients {
		if s != nil {
			group = append(group, roster[s.actor.id])
		} else if r.mode > 2 {
			group = append(group, nil)
		}
	}
	cursor := b.cursors[r.cursor]
	for m, n := range partyAllocation(group, roster[p.s.actor.id], r.mode, &cursor, v.item, v.count, d, false, p.s.pathRoll) {
		if m == nil || n != v.count {
			return false
		}
		if d.stackable {
			for i, h := range m.items {
				if h.ItemID == v.item && h.EquippedSlot < 0 {
					if h.Quantity > math.MaxInt32-n {
						return false
					}
					m.items[i].Quantity += n
					b.cursors[r.cursor] = cursor
					return true
				}
			}
		}
		slots, qty := n, int32(1)
		if d.stackable {
			slots, qty = 1, n
		}
		if int(slots) > 100-len(m.items) {
			return false
		}
		for range slots {
			m.items = append(m.items, held{InterludeItem: storage.InterludeItem{ItemID: v.item, Quantity: qty, EquippedSlot: -1}})
		}
		b.cursors[r.cursor] = cursor
		return true
	}
	return false
}

// Record the transaction ID with the ordered character locks, without
// a separate round trip on the normal path.
func (b *pickupResult) lockOwners(ctx context.Context, tx *sql.Tx, raw []byte, count int) error {
	var locked int
	err := tx.QueryRowContext(ctx, `/* PartyCoinGoodsLocks */ SELECT count(*),pg_current_xact_id()::text FROM (
 SELECT c.object_id FROM interlude_characters c
 JOIN jsonb_to_recordset($1::jsonb) b(object_id int,owner_name text) ON c.object_id=b.object_id AND c.owner_name=b.owner_name
 ORDER BY c.object_id FOR UPDATE OF c) locked`, raw).Scan(&locked, &b.xid)
	if err != nil {
		return err
	}
	if locked != count {
		return errors.New("pickup recipient changed")
	}
	return nil
}
