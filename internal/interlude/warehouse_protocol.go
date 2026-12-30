package interlude

import (
	"errors"
	"slices"
	"time"
)

// CT0 WareHouseDepositList and WareHouseWithdrawalList. The client
// replies with object IDs and counts only. Never infer the owner from them.
type warehouseWindow struct {
	keeper            *npc
	actor             *participant
	character, clanID int32
	withdraw          bool
	until             time.Time
	offered           bag
}

func (w *warehouseWindow) list(adena int32) packet {
	op := byte(0x41)
	if w.withdraw {
		op = 0x42
	}
	kind := uint16(1)
	if w.clanID != 0 {
		kind = 2
	}
	p := packet{op}.short(kind).ints(adena).short(uint16(len(w.offered)))
	for _, v := range w.offered {
		p = p.short(v.def.kind).ints(v.ObjectID, v.ItemID, v.Quantity).short(v.def.category).short(0).ints(v.def.mask).short(uint16(v.EnchantLevel)).zero(4).ints(v.ObjectID).zero(8)
	}
	return p
}

func (s *play) warehouseNotice(text string) error {
	return s.send(packet{0x64}.ints(1983, 1, 0).text(text), packet{37})
}

func (s *play) warehouseFailure(err error) error {
	switch {
	case errors.Is(err, errWarehouseClan):
		return s.warehouseNotice("Для доступа к клановому складу нужно состоять в клане 1-го уровня или выше.")
	case errors.Is(err, errWarehouseLeader):
		return s.warehouseNotice("Забирать предметы с кланового склада может только лидер клана.")
	case errors.Is(err, errWarehouseFee):
		return s.warehouseNotice("Недостаточно аден. Вклад стоит 30 аден за каждую позицию.")
	case errors.Is(err, errWarehouseFull):
		return s.warehouseNotice("Недостаточно места на складе или в инвентаре. Проверьте также вес предметов.")
	case errors.Is(err, errRefused):
		return s.warehouseNotice("Операция недоступна. Откройте склад заново.")
	default:
		return err
	}
}

// Session state is checked before reading the list and again before
// committing. The backend checks the offered clan under its transaction lock.
func (s *play) warehouseAccess(n *npc, clan, withdraw bool) (int32, error) {
	if !s.shopIdle() || n == nil || n.data == nil || n.data.Type != "Warehouse" || n.id <= 0 || s.target != n.id || s.serviceNPC() != n {
		return 0, errRefused
	}
	if s.store != nil || s.stall != nil || s.managing || s.bazaar.visit != nil || s.enchantObject != 0 ||
		s.sitting || s.mount != 0 || s.seat != nil || s.actor.match.Load() != nil || s.arrival != nil ||
		s.picking != 0 || s.approaching != 0 || s.closingOn != nil || s.closingSpell != nil || s.shieldWalk != nil {
		return 0, errRefused
	}
	s.game.mu.Lock()
	c, trading := s.actor.clan, s.actor.deal != nil
	s.game.mu.Unlock()
	if trading {
		return 0, errRefused
	}
	if !clan {
		return 0, nil
	}
	if c.id <= 0 || c.rank < 1 {
		return 0, errWarehouseClan
	}
	if withdraw && (!c.leader || c.id != s.actor.id) {
		return 0, errWarehouseLeader
	}
	return c.id, nil
}

func (s *play) openWarehouse(n *npc, clan, withdraw bool) error {
	id, err := s.warehouseAccess(n, clan, withdraw)
	if err != nil {
		return s.warehouseFailure(err)
	}
	w := &warehouseWindow{keeper: n, actor: s.actor, character: s.selected.ObjectID, clanID: id, withdraw: withdraw}
	rows, err := s.warehouseRows(clan, withdraw)
	if err != nil {
		return s.warehouseFailure(err)
	}
	return s.presentWarehouse(w, rows)
}

func (s *play) presentWarehouse(w *warehouseWindow, rows bag) error {
	if err := s.checkWarehouse(w); err != nil {
		return s.warehouseFailure(err)
	}
	if len(rows) == 0 {
		if w.withdraw {
			return s.warehouseNotice("Склад пуст.")
		}
		return s.warehouseNotice("В инвентаре нет предметов, которые можно сдать на склад.")
	}
	// Nine header bytes and 40 per row, including the augmentation slots.
	if len(rows) > (16384-9)/40 {
		return s.warehouseFailure(errRefused)
	}
	for _, v := range rows {
		if w.clanID != 0 && v.CharacterID != w.clanID {
			return s.warehouseFailure(errWarehouseClan)
		}
		if v.ObjectID <= 0 || v.ItemID <= 0 || v.Quantity <= 0 || v.EnchantLevel < 0 || v.EnchantLevel > 65535 {
			return s.warehouseFailure(errRefused)
		}
	}
	w.offered = slices.Clone(rows)
	w.until = s.commandTime().Add(2 * time.Minute)
	if err := s.send(w.list(s.count(57)), packet{37}); err != nil {
		return err
	}
	s.npcMenu = npcMenu{warehouse: w}
	return nil
}

func (s *play) checkWarehouse(w *warehouseWindow) error {
	if w == nil || s.actor != w.actor || s.selected == nil || s.selected.ObjectID != w.character || s.page != "" || s.pageSource != nil {
		return errRefused
	}
	id, err := s.warehouseAccess(w.keeper, w.clanID != 0, w.withdraw)
	if err != nil {
		return err
	}
	if id != w.clanID {
		return errWarehouseClan
	}
	return nil
}

// SendWareHouseDepositList / SendWareHouseWithDrawList. PlayerConfig
// sets MAX_ITEM_IN_PACKET to the largest inventory (250 in CT0).
func (w *warehouseWindow) parse(b []byte) []warehouseMove {
	if len(b) < 5 || b[0] != 0x31 && b[0] != 0x32 || (b[0] == 0x32) != w.withdraw {
		return nil
	}
	size := int(le.Uint32(b[1:]))
	if size < 1 || size > 250 || size > len(w.offered) || len(b) != 5+8*size {
		return nil
	}
	available := make(map[int32]int32, len(w.offered))
	for _, v := range w.offered {
		if _, dup := available[v.ObjectID]; dup {
			return nil
		}
		available[v.ObjectID] = v.Quantity
	}
	moves := make([]warehouseMove, 0, size)
	for off := 5; off < len(b); off += 8 {
		object, amount := int32(le.Uint32(b[off:])), int32(le.Uint32(b[off+4:]))
		if object <= 0 || amount <= 0 || amount > available[object] {
			return nil
		}
		delete(available, object)
		moves = append(moves, warehouseMove{object: object, amount: amount})
	}
	return moves
}

func (s *play) answerWarehouse(w *warehouseWindow, b []byte) error {
	if w == nil || !s.commandTime().Before(w.until) {
		return s.warehouseFailure(errRefused)
	}
	if err := s.checkWarehouse(w); err != nil {
		return s.warehouseFailure(err)
	}
	moves := w.parse(b)
	if len(moves) == 0 {
		return s.warehouseFailure(errRefused)
	}
	if err := s.warehouseTransfer(w.clanID != 0, w.withdraw, moves, w.offered); err != nil {
		return s.warehouseFailure(err)
	}
	return s.exchangeResult(nil)
}
