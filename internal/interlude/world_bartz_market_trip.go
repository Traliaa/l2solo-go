package interlude

import (
	"math"
	"os"
	"slices"
	"time"
)

// MarketTrip.book. Reserve the actual purpose of the journey, not a
// second inventory. Only the original session can complete this trip.
type marketTrip struct {
	owner  *participant
	rows   []goodsLine
	sample int32
}

func (t *worldTrio) bookMarketTrip(s *play, j *giranJourney, rows []goodsLine, now time.Time) bool {
	if os.Getenv("L2SOLO_BARTZ_MARKET_TRIP") != "1" {
		return true
	}
	if t.qa || !bartzStallsEnabled(t.g) || os.Getenv("L2SOLO_BARTZ_GIRAN_TRAVEL") != "1" || len(rows) == 0 || len(rows) > 5 || len(j.legs) == 0 || len(j.legs) > 2 || !t.peerFree(s, now) {
		return false
	}
	b := &marketTrip{owner: s.actor, rows: slices.Clone(rows)}
	if j.mode == 3 {
		h := s.findItem(rows[0].item)
		if h == nil || len(rows) != 1 {
			return false
		}
		b.sample = h.ObjectID
	}
	j.booking = b
	return t.marketTripReady(s, j, now)
}

// Match by identity, not display order. A demand refresh may reorder
// the same lots. Never silently replace a lost lot with another object.
func (j *giranJourney) reservedLots(lines []goodsLine) bool {
	if j.booking == nil {
		return true
	}
	for _, row := range j.booking.rows {
		if !slices.Contains(lines, row) {
			return false
		}
	}
	return true
}

func (t *worldTrio) marketTripReady(s *play, j *giranJourney, now time.Time) bool {
	b := j.booking
	if b == nil {
		return true
	}
	if os.Getenv("L2SOLO_BARTZ_MARKET_TRIP") != "1" || s.actor != b.owner || !s.actor.mapBot || s.ctx == nil || s.ctx.Err() != nil ||
		s.managing || s.storeMenu != 0 || s.qaPair.restore.ObjectID != 0 || j.party.raid.travel != nil || j.party.raid.plan != nil ||
		now.Before(s.woundedUntil) || s.actor.offenseUntil.Load() > now.UnixNano() || s.giranShiftThreat() || t.peerTrade.busy(j.party) {
		return false
	}
	t.g.mu.Lock()
	busy := s.actor.deal != nil || now.Before(s.actor.clanInvite.until) || s.actor.invite != nil && now.Before(s.actor.invite.until)
	t.g.mu.Unlock()
	if busy {
		return false
	}
	funds := int64(s.giranFunds())
	wallet := int64(s.count(57))
	level := s.base().level
	for _, leg := range j.legs {
		n := leg.gate
		if n == nil || n.data == nil || n.destroyed.Load() || n.data.Type != "Teleporter" || !slices.Contains(t.campus.gates, n) ||
			!hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
			return false
		}
		menu := t.g.gates[n.data.ID]
		if leg.index < 0 || leg.index >= len(menu) || menu[leg.index] != leg.dest || !leg.dest.allowed(level) {
			return false
		}
		// An active subclass pays even at level 40. Ignore temporary discounts.
		if level > 40 || s.activeSlot > 0 {
			funds -= int64(leg.dest.Fee)
			wallet -= int64(leg.dest.Fee)
		}
	}
	if funds < 0 {
		return false
	}
	var due int64
	for _, row := range b.rows {
		if row.item <= 0 || row.item == 57 || row.qty <= 0 || row.price <= 0 {
			return false
		}
		due += int64(row.price) * int64(row.qty)
		if due > math.MaxInt32 {
			return false
		}
		id, n := row.object, row.qty
		if j.mode == 3 {
			id, n = b.sample, 1
		}
		h := s.marketItem(id, n, 0)
		if h == nil || h.ItemID != row.item || h.CharacterID != s.actor.id || h.EnchantLevel != row.enchant {
			return false
		}
	}
	switch j.mode {
	case 1:
		return wallet+due <= math.MaxInt32
	case 3:
		return due <= funds && due <= (wallet-5000)/3
	}
	return false
}
