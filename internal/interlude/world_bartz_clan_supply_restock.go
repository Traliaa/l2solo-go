package interlude

import (
	"context"
	"database/sql"
	"time"

	"l2solo/internal/storage"
)

const clanRestockFlag = "L2SOLO_BARTZ_CLAN_RESTOCK"

// Only settled ledger demand can trigger a donation. Without the ledger
// there is no way to distinguish a clan issue from a donor's own stock.
func (w *worldTrio) tryBartzClanRestock(now time.Time) (*huntingParty, error) {
	if !w.bartzClanWorkEnabled(clanRestockFlag) || !w.bartzClanWorkEnabled(clanSupplyFlag) {
		return nil, nil
	}
	return w.clanPlan(now.Truncate(time.Microsecond), clanLedgerFlag, &w.clanPlans.restock, w.restockClan)
}

// Keep enough for three full withdrawals and at least 100 weapon uses.
// For potions, reserve 60 doses. Never spend the donor's living allowance.
func (m *bartzSupplyMove) donationLimit(v held) int32 {
	b := m.mate
	if v.CharacterID != b.actor.id || b.count(57) < max(18000, 700*b.base().level)+30 || !b.warehouseAllowed(v, true) {
		return 0
	}
	unit := b.supplyUnit(v.ItemID)
	if unit <= 0 {
		return 0
	}
	_, limit := supplyBounds(v.ItemID)
	keep := 3 * limit
	if v.ItemID != clanPotion {
		keep = max(keep, 100*unit)
	}
	if v.Quantity <= keep {
		return 0
	}
	return min(limit, v.Quantity-keep)
}

func (w *worldTrio) restockClan(p *huntingParty, l *play, now time.Time) (bool, error) {
	n := l.bartzFundKeeper()
	if n == nil || l.actor.clan.rank < 1 {
		return false, nil
	}
	for _, b := range p.members {
		if b == l || b.actor.clan.rank < 1 || !peerNear(l, b) || b.bartzFundKeeper() != n {
			continue
		}
		m := bartzSupplyMove{ledger: true, restock: true, party: p, lead: l, mate: b, keeper: n, now: now}
		for _, v := range b.bag() {
			if now.Before(w.peerTrade.bought[[2]int32{b.actor.id, v.ItemID}]) || m.donationLimit(v) == 0 {
				continue
			}
			// One keeper visit for the donor. Recheck the entire inventory and
			// choose the item only after both bags and the warehouse are locked.
			ok, err := m.transfer(w)
			if ok || err != nil && !goodsRejected(err) {
				return ok, err
			}
			break
		}
	}
	return false, nil
}

// Ignore open returns. Count only net consumption by the other recipient
// in this exact bot clan, and block any issue of the same stack forever.
// A recent issue of this item to the donor also blocks replacement stacks.
func (m *bartzSupplyMove) restockDemand(ctx context.Context, tx *sql.Tx, v held) (int64, error) {
	ids, names := m.party.supplyMembers(), m.party.supplyOwners()
	// Only the third member can create demand for this donor. Use the
	// (actor, issued_at) key instead of searching other clans' history.
	var recipient *play
	for _, s := range m.party.members {
		if s != m.lead && s != m.mate {
			recipient = s
		}
	}
	if recipient == nil {
		return 0, errRefused
	}
	var demand int64
	err := tx.QueryRowContext(ctx, `
 SELECT COALESCE(sum(issued-returned),0)
 FROM public.bot_clan_issues
 WHERE leader=$1 AND clan_name=$2 AND member_1=$3 AND member_2=$4 AND member_3=$5
 AND owner_1=$6 AND owner_2=$7 AND owner_3=$8
 AND actor=$15 AND owner_name=$16 AND item_id=$10 AND issued_at BETWEEN $11 AND $12
 AND (returned>0 OR issued_at<=$13)
 AND NOT EXISTS (
   SELECT 1 FROM public.bot_clan_issues d
   WHERE d.actor=$9 AND d.item_id=$10 AND (d.object_id=$14 OR d.issued_at>=$11)
 )`, m.lead.actor.id, m.lead.actor.clan.name, ids[0], ids[1], ids[2], names[0], names[1], names[2],
		m.mate.actor.id, v.ItemID, m.now.Add(-24*time.Hour), m.now, m.now.Add(-30*time.Minute), v.ObjectID,
		recipient.actor.id, recipient.user).Scan(&demand)
	return demand, err
}

func (m *bartzSupplyMove) restockAmount(v held, stored bag, demand int64) int32 {
	if demand <= 0 {
		return 0
	}
	b := m.mate
	limit := m.donationLimit(v)
	if limit <= 0 {
		return 0
	}
	if h, ok := b.supplyStackFor(b.bag(), b.actor.id, v.ItemID); !ok || h == nil || h.InterludeItem != v.InterludeItem {
		return 0
	}
	current, ok := b.supplyStackFor(stored, m.lead.actor.id, v.ItemID)
	if !ok {
		return 0
	}
	reserve, batch := supplyBounds(v.ItemID)
	target := reserve + int32(min(demand, int64(batch)))
	if current != nil {
		target -= current.Quantity
	}
	if target <= 0 {
		return 0
	}
	amount := min(target, limit)
	unit := b.supplyUnit(v.ItemID)
	return amount - amount%unit
}

func (m *bartzSupplyMove) restockDeposit(ctx context.Context, tx *sql.Tx, q *storage.Queries, z *play, stored bag, w *worldTrio) error {
	for _, v := range z.bag() {
		if m.now.Before(w.peerTrade.bought[[2]int32{m.mate.actor.id, v.ItemID}]) || m.donationLimit(v) == 0 {
			continue
		}
		demand, err := m.restockDemand(ctx, tx, v)
		if err != nil {
			return err
		}
		amount := m.restockAmount(v, stored, demand)
		if amount <= 0 {
			continue
		}
		m.item, m.back = v.ItemID, amount
		// Reuse DepositC's standard fee, capacity and pet checks. A contribution
		// never closes an issue or changes the clan's adena stack.
		return m.deposit(ctx, tx, q, z, stored)
	}
	return errRefused
}
