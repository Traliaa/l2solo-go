package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"time"

	"l2solo/internal/storage"
)

type warehouseMove struct{ object, amount int32 }

var (
	errWarehouseClan   = errors.New("warehouse clan membership required")
	errWarehouseLeader = errors.New("warehouse clan leader required")
	errWarehouseFee    = errors.New("insufficient adena for warehouse fee")
	errWarehouseFull   = errors.New("warehouse capacity or inventory load exceeded")
)

// CT0 Player.ini overrides the Java clan default (150). The inventory
// maximum for a GM also defines MAX_ITEM_IN_PACKET.
const warehouseMaxMoves = 250

func warehouseCapacity(clan, withdraw, dwarf bool) int {
	if clan && !withdraw {
		return 200
	}
	limit := 100
	if withdraw {
		limit = 80
	}
	if dwarf {
		limit += 20
	}
	return limit
}

// The XML-only loader does not retain is_depositable in itemDef. These are
// CT0 0.1.27 items with is_depositable=false excluding is_questitem=true.
// The operator catalog, when present, supplies the flag directly.
func (g *Game) warehouseDepositable(id int32) bool {
	if g.catalog != nil {
		item, ok := g.catalog.Lookup(id)
		if !ok || item.ID != id {
			return false
		}
		for _, attr := range item.Sets {
			if attr.Key == "is_depositable" && attr.Value != "true" {
				return false
			}
		}
		return true
	}
	switch id {
	case 2915, 3471, 3499, 4037, 4665, 5009, 5249, 5900, 6651, 6673, 6842, 8190, 8689:
		return false
	}
	for _, r := range [...][2]int32{
		{3023, 3025}, {3433, 3436}, {3832, 3847}, {4219, 4223}, {4394, 4400},
		{4425, 4426}, {4443, 4444}, {6611, 6621}, {7063, 7066}, {7080, 7112},
		{7677, 7679}, {8030, 8033}, {8035, 8055}, {8600, 8614},
	} {
		if id >= r[0] && id <= r[1] {
			return false
		}
	}
	return true
}

func (s *play) warehouseAllowed(h held, clan bool) bool {
	id := h.ItemID
	d, ok := s.game.defs[id]
	if !ok || id <= 0 || h.ObjectID <= 0 || h.EquippedSlot != -1 || h.Quantity <= 0 ||
		d.weight < 0 || d.category == 3 || d.temporary || len(d.herb) != 0 || clan && d.noTrade ||
		!d.stackable && h.Quantity != 1 || h.EnchantLevel < 0 || h.EnchantLevel > 16 ||
		h.EnchantLevel != 0 && (d.stackable || d.enchant == nil) || id == 57 && !d.stackable {
		return false
	}
	if h.ObjectID == s.petControl || h.ObjectID == s.enchantObject || id == collarID || id == manacles ||
		id >= 3500 && id <= 3502 || id >= 4422 && id <= 4424 || d.etcType == "PET_COLLAR" || s.game.petFor(id) != nil {
		return false
	}
	return s.game.warehouseDepositable(id)
}

func (s *play) warehouseReady() bool {
	if s.game == nil || s.game.db == nil || s.game.q == nil || s.game.kits == nil || s.user == "" || !s.marketReadyPlayer() ||
		s.storeMenu != 0 || s.enchantObject != 0 || s.seat != nil {
		return false
	}
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	return s.actor.deal == nil
}

// Lock the character before item rows. The clan parent
// serializes even two deposits into an empty warehouse. No cached clan
// membership or officer flag can authorize a transfer.
func (s *play) warehouseOwner(ctx context.Context, tx *sql.Tx, clan, withdraw bool) (int32, error) {
	id := s.selected.ObjectID
	var owner int32
	err := tx.QueryRowContext(ctx, `SELECT c.object_id FROM interlude_characters c
JOIN interlude_bags b ON b.character_id=c.object_id
WHERE c.object_id=$1 AND c.owner_name=$2 AND c.class_id=$3 FOR UPDATE OF c,b`,
		id, s.user, s.selected.ClassID).Scan(&owner)
	if err != nil || !clan {
		return owner, err
	}
	// Migration 069 grants row locking via warehouse_lock only. Keep
	// concurrent joins and leaves of unrelated players independent.
	err = tx.QueryRowContext(ctx, `SELECT c.leader FROM interlude_clans c
JOIN interlude_members m ON m.clan=c.leader WHERE m.member=$1 AND c.rank>=1 FOR UPDATE OF c,m`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errWarehouseClan
	}
	if err != nil {
		return 0, err
	}
	if withdraw && owner != id {
		return 0, errWarehouseLeader
	}
	return owner, nil
}

func warehouseKeys(clan bool, owner int32) (int32, int32) {
	if clan {
		return 0, owner
	}
	return owner, 0
}

func (s *play) warehouseStored(ctx context.Context, tx *sql.Tx, clan bool, owner int32) (bag, error) {
	character, guild := warehouseKeys(clan, owner)
	rows, err := tx.QueryContext(ctx, `SELECT object_id,item_id,quantity,enchant_level
FROM interlude_warehouse_items
WHERE (character_id=NULLIF($1::integer,0) AND clan_id IS NULL) OR (clan_id=NULLIF($2::integer,0) AND character_id IS NULL)
ORDER BY object_id FOR UPDATE`, character, guild)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var items bag
	for rows.Next() {
		var h held
		if err := rows.Scan(&h.ObjectID, &h.ItemID, &h.Quantity, &h.EnchantLevel); err != nil {
			return nil, err
		}
		h.CharacterID, h.EquippedSlot = owner, -1
		h.def = s.game.defs[h.ItemID]
		items = append(items, h)
	}
	return items, rows.Err()
}

func (s *play) warehouseRows(clan, withdraw bool) (bag, error) {
	if !s.warehouseReady() {
		return nil, errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	owner, err := s.warehouseOwner(ctx, tx, clan, withdraw)
	if err != nil {
		return nil, err
	}
	items := s.bag()
	if withdraw {
		items, err = s.warehouseStored(ctx, tx, clan, owner)
	} else {
		err = s.lockGoods(ctx, s.game.q.WithTx(tx))
	}
	if err != nil {
		return nil, err
	}
	out := make(bag, 0, len(items))
	for _, h := range items {
		if s.warehouseAllowed(h, clan) {
			h.CharacterID = owner
			out = append(out, h)
		}
	}
	return out, nil
}

// Plan on copies. Source entries remain in order, with zero quantity
// marking deletion. A new split stack has no ID until the database assigns it.
func (s *play) warehousePlan(clan, withdraw bool, owner int32, moves []warehouseMove, offered, source, dest bag, slots int, maxLoad int32) (bag, bag, error) {
	if owner <= 0 || len(moves) == 0 || len(moves) > warehouseMaxMoves {
		return nil, nil, errRefused
	}
	quotes := make(map[int32]held, len(offered))
	for _, h := range offered {
		if clan && h.CharacterID != owner {
			return nil, nil, errWarehouseClan
		}
		if _, dup := quotes[h.ObjectID]; dup || h.CharacterID != owner {
			return nil, nil, errRefused
		}
		quotes[h.ObjectID] = h
	}
	from, to := slices.Clone(source), slices.Clone(dest)
	indices := make(map[int32]int, len(from))
	coins := -1
	for i, h := range from {
		if _, dup := indices[h.ObjectID]; dup {
			return nil, nil, errRefused
		}
		indices[h.ObjectID] = i
		if h.ItemID == 57 && !withdraw {
			if coins >= 0 || !s.warehouseAllowed(h, clan) {
				return nil, nil, errRefused
			}
			coins = i
		}
	}
	if !withdraw {
		fee := int32(len(moves)) * 30
		if coins < 0 || from[coins].Quantity < fee {
			return nil, nil, errWarehouseFee
		}
		from[coins].Quantity -= fee
	}
	remaining := int64(maxLoad)
	stacks := make(map[int32]int)
	for i, h := range to {
		if _, collision := indices[h.ObjectID]; collision {
			return nil, nil, errRefused
		}
		if withdraw {
			if h.def.weight < 0 || h.Quantity <= 0 {
				return nil, nil, errRefused
			}
			remaining -= int64(h.Quantity) * int64(h.def.weight)
			if remaining < 0 {
				return nil, nil, errWarehouseFull
			}
		}
		if h.def.stackable {
			if _, exists := stacks[h.ItemID]; !exists || h.EquippedSlot == 8 {
				stacks[h.ItemID] = i
			}
		}
	}
	for _, m := range moves {
		i, exists := indices[m.object]
		quote, ok := quotes[m.object]
		if !exists || !ok || m.amount <= 0 {
			return nil, nil, errRefused
		}
		delete(quotes, m.object)
		h := source[i]
		h.CharacterID = owner
		if h.InterludeItem != quote.InterludeItem || !s.warehouseAllowed(h, clan) || h.def.price != quote.def.price || s.game.defs[h.ItemID].price != quote.def.price {
			return nil, nil, errRefused
		}
		if m.amount > from[i].Quantity {
			if m.amount <= h.Quantity && i == coins {
				return nil, nil, errWarehouseFee
			}
			return nil, nil, errRefused
		}
		if withdraw {
			remaining -= int64(m.amount) * int64(h.def.weight)
			if remaining < 0 {
				return nil, nil, errWarehouseFull
			}
		}
		from[i].Quantity -= m.amount
		if j, merge := stacks[h.ItemID]; merge && h.def.stackable {
			equippedAmmo := withdraw && to[j].EquippedSlot == 8 && (h.def.arrow || h.def.lure)
			if to[j].EquippedSlot != -1 && !equippedAmmo {
				return nil, nil, errRefused
			}
			if to[j].EnchantLevel != 0 || to[j].Quantity <= 0 || to[j].Quantity > math.MaxInt32-m.amount {
				return nil, nil, errWarehouseFull
			}
			to[j].Quantity += m.amount
			continue
		}
		if len(to) >= slots {
			return nil, nil, errWarehouseFull
		}
		if from[i].Quantity > 0 {
			h.ObjectID = 0
		}
		h.Quantity = m.amount
		if h.def.stackable {
			stacks[h.ItemID] = len(to)
		}
		to = append(to, h)
	}
	return from, to, nil
}

// Both sides are locked and validated before the first write. Only quantity
// is updated in place. A full non-merged move reuses the deleted object's ID.
type warehouseSide struct {
	stored, clan bool
	owner        int32
}

func (side warehouseSide) write(ctx context.Context, tx *sql.Tx, q *storage.Queries, before, after bag) error {
	character, guild := warehouseKeys(side.clan, side.owner)
	for i, h := range after {
		var result sql.Result
		var err error
		switch {
		case i >= len(before):
			switch {
			case side.stored && h.ObjectID == 0:
				result, err = tx.ExecContext(ctx, `INSERT INTO interlude_warehouse_items(character_id,clan_id,item_id,quantity,enchant_level)
VALUES(NULLIF($1::integer,0),NULLIF($2::integer,0),$3,$4,$5)`, character, guild, h.ItemID, h.Quantity, h.EnchantLevel)
			case side.stored:
				result, err = tx.ExecContext(ctx, `INSERT INTO interlude_warehouse_items(character_id,clan_id,item_id,quantity,enchant_level,object_id)
VALUES(NULLIF($1::integer,0),NULLIF($2::integer,0),$3,$4,$5,$6)`, character, guild, h.ItemID, h.Quantity, h.EnchantLevel, h.ObjectID)
			case h.ObjectID == 0:
				result, err = tx.ExecContext(ctx, `INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level)
VALUES($1,$2,$3,$4)`, character, h.ItemID, h.Quantity, h.EnchantLevel)
			default:
				result, err = tx.ExecContext(ctx, `INSERT INTO interlude_items(character_id,item_id,quantity,enchant_level,object_id)
OVERRIDING SYSTEM VALUE VALUES($1,$2,$3,$4,$5)`, character, h.ItemID, h.Quantity, h.EnchantLevel, h.ObjectID)
			}
		case h.Quantity == before[i].Quantity:
			continue
		case side.stored && h.Quantity == 0:
			result, err = tx.ExecContext(ctx, `DELETE FROM interlude_warehouse_items WHERE object_id=$1
AND character_id IS NOT DISTINCT FROM NULLIF($2::integer,0) AND clan_id IS NOT DISTINCT FROM NULLIF($3::integer,0)`, h.ObjectID, character, guild)
		case side.stored:
			result, err = tx.ExecContext(ctx, `UPDATE interlude_warehouse_items SET quantity=$4 WHERE object_id=$1
AND character_id IS NOT DISTINCT FROM NULLIF($2::integer,0) AND clan_id IS NOT DISTINCT FROM NULLIF($3::integer,0)`, h.ObjectID, character, guild, h.Quantity)
		case h.Quantity == 0:
			result, err = tx.ExecContext(ctx, `DELETE FROM interlude_items WHERE character_id=$1 AND object_id=$2 AND equipped_slot=-1`, character, h.ObjectID)
		default:
			result, err = tx.ExecContext(ctx, `UPDATE interlude_items SET quantity=$3 WHERE character_id=$1 AND object_id=$2`, character, h.ObjectID, h.Quantity)
		}
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return errRefused
		}
		if !side.stored && h.Quantity == 0 {
			if err := q.ClearItemBindings(ctx, storage.ClearItemBindingsParams{CharacterID: character, TargetID: h.ObjectID}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *play) warehouseTransfer(clan, withdraw bool, moves []warehouseMove, offered bag) error {
	return s.applyWarehouseTransfer(clan, withdraw, moves, offered, nil)
}

// The client path always uses warehouseReady. A world-loop contribution
// authorizes exactly one quoted adena deposit, never a withdrawal.
func (s *play) applyWarehouseTransfer(clan, withdraw bool, moves []warehouseMove, offered bag, fund *bartzClanPledge) error {
	ready := func() bool {
		if fund == nil {
			return s.warehouseReady()
		}
		return clan && !withdraw && s.game != nil && s.game.db != nil && s.game.q != nil && s.game.kits != nil && fund.permits(s, moves, offered)
	}
	if !ready() || len(moves) == 0 || len(moves) > warehouseMaxMoves || len(moves) > len(offered) {
		return errRefused
	}
	return s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		owner, err := s.warehouseOwner(ctx, tx, clan, withdraw)
		if err != nil {
			return err
		}
		if err := s.lockGoods(ctx, q); err != nil {
			return err
		}
		stored, err := s.warehouseStored(ctx, tx, clan, owner)
		if err != nil {
			return err
		}
		if fund != nil {
			if err := fund.checkLocked(ctx, q, owner, stored, moves[0].amount); err != nil {
				return err
			}
		}
		source, dest := s.bag(), stored
		src := warehouseSide{owner: s.selected.ObjectID}
		dst := warehouseSide{stored: true, clan: clan, owner: owner}
		if withdraw {
			source, dest = dest, source
			src, dst = dst, src
		}
		t := s.base()
		slots := warehouseCapacity(clan, withdraw, t.race == 4)
		from, to, err := s.warehousePlan(clan, withdraw, owner, moves, offered, source, dest, slots, t.maxLoad)
		if err != nil {
			return err
		}
		if !withdraw {
			for i, h := range from {
				if h.Quantity == source[i].Quantity {
					continue
				}
				linked, err := q.MarketPetControl(ctx, h.ObjectID)
				if err != nil {
					return err
				}
				if linked {
					return errRefused
				}
			}
		}
		if !ready() {
			return errRefused
		}
		if err := src.write(ctx, tx, q, source, from); err != nil {
			return err
		}
		return dst.write(ctx, tx, q, dest, to)
	})
}
