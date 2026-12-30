package interlude

import (
	"context"
	"database/sql"
	"time"

	"l2solo/internal/storage"
)

// ClanFund.keep and ClanLife.upgrade. The only CT0 rank with both
// a working clan warehouse and an adena payment is 1 -> 2.
func (l *play) clanShortfall() int32 {
	c := clanRaiseCosts[1]
	v := l.findItem(57)
	if l.actor.clan.rank != 1 || l.selected.Sp < c.sp || v == nil || v.CharacterID != l.actor.id || v.Quantity <= 0 || v.EquippedSlot != -1 || v.EnchantLevel != 0 {
		return 0
	}
	need := c.count + max(18000, 700*l.base().level) - v.Quantity
	if need <= 0 || need > 250000 {
		return 0
	}
	return need
}

func (w *worldTrio) tryBartzClanTreasury(now time.Time) (*huntingParty, error) {
	return w.clanPlan(now, clanTreasuryFlag, &w.clanPlans.treasury, w.sponsorClanRank)
}

func (w *worldTrio) sponsorClanRank(p *huntingParty, l *play, now time.Time) (bool, error) {
	need := l.clanShortfall()
	if need == 0 || !l.bartzClanIdle(now) {
		return false, nil
	}
	keeper, master := l.bartzFundKeeper(), l.bartzClanMaster()
	if keeper == nil || master == nil {
		return false, nil
	}
	defer func() { l.page, l.pageSource = "", nil }()
	if ok, err := l.bartzWarehouseMenu(keeper, "WithdrawC", now); !ok || err != nil {
		return false, err
	}
	if id, err := l.warehouseAccess(keeper, true, true); err != nil || id != l.actor.id {
		return false, nil
	}
	if err := l.visitCourse(master, dialog(master.data.ID), now); err != nil {
		return false, err
	}
	if l.pageSource != master || l.target != master.id || !hasBypass(l.page, "ClanRaise 1") {
		return false, nil
	}
	cost := clanRaiseCosts[1]
	var sp int32
	err := l.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		owner, err := l.warehouseOwner(ctx, tx, true, true)
		if err != nil {
			return err
		}
		if owner != l.actor.id {
			return errRefused
		}
		if err = p.verifyBartzClan(ctx, q, l); err != nil {
			return err
		}
		if err = l.lockGoods(ctx, q); err != nil {
			return err
		}
		stored, err := l.warehouseStored(ctx, tx, true, owner)
		if err != nil {
			return err
		}
		if w.bartzClanParty(p, now, false) != l || l.bartzFundKeeper() != keeper || l.bartzClanMaster() != master || l.clanShortfall() != need {
			return errRefused
		}
		left, err := l.planClanPayment(stored, need)
		if err != nil {
			return err
		}
		// The withdrawal is applied directly to the purchase in this
		// transaction. No intermediate credit can ever be spent elsewhere.
		side := warehouseSide{stored: true, clan: true, owner: owner}
		if err = side.write(ctx, tx, q, stored, left); err != nil {
			return err
		}
		if _, err = q.RaiseClan(ctx, storage.RaiseClanParams{Leader: owner, Rank: 1}); err != nil {
			return err
		}
		sp, err = q.PayClanSP(ctx, storage.PayClanSPParams{ObjectID: owner, Cost: cost.sp})
		if err != nil {
			return err
		}
		return l.spend(ctx, q, l.findItem(57), cost.count-need)
	})
	if err != nil {
		return false, err
	}
	l.applyClanSP(sp)
	if err = l.resumeClan(); err != nil {
		return false, err
	}
	l.publishPeer()
	l.publishBartzClanRank(l.actor.clan)
	l.clanGrowth.next = now.Add(time.Minute)
	return true, nil
}

func (l *play) planClanPayment(stored bag, need int32) (bag, error) {
	var coin *held
	for i := range stored {
		if stored[i].ItemID == 57 {
			if coin != nil {
				return nil, errRefused
			}
			coin = &stored[i]
		}
	}
	if need <= 0 || need != l.clanShortfall() || coin == nil || coin.Quantity < 50000+need {
		return nil, errRefused
	}
	b := l.base()
	from, to, err := l.warehousePlan(true, true, l.actor.id, []warehouseMove{{coin.ObjectID, need}}, bag{*coin}, stored, l.bag(), warehouseCapacity(true, true, b.race == 4), b.maxLoad)
	if err != nil {
		return nil, err
	}
	wallet := l.findItem(57)
	for _, v := range to {
		if v.ObjectID == wallet.ObjectID && v.Quantity == wallet.Quantity+need {
			return from, nil
		}
	}
	return nil, errRefused
}
