package interlude

import (
	"context"
	"maps"
	"math"
	"os"

	"l2solo/internal/storage"
)

func (s *play) stallAuditEnabled() bool {
	return s.worldBot && !s.qaPilot && !s.localMapBot && s.store != nil && s.store.requests != nil &&
		bartzStallsEnabled(s.game) && os.Getenv("L2SOLO_BARTZ_STALL_AUDIT") == "1"
}

// Stall.execute checks both sides of the payment. CT0 may assign new
// object IDs on delivery, so group quantities by template and enchant.
type stallAsset struct{ item, enchant int32 }
type stallTotals map[stallAsset]int64

func countStallAssets(items bag) stallTotals {
	m := make(stallTotals, len(items))
	for _, h := range items {
		m[stallAsset{h.ItemID, h.EnchantLevel}] += int64(h.Quantity)
	}
	return m
}

type stallAudit struct {
	seller, buyer stallTotals
}

func (a *stallAudit) expect(seller, buyer bag, goods, pay []goodsLine) error {
	if len(goods) == 0 || len(pay) != 1 || pay[0].item != 57 || pay[0].enchant != 0 {
		return errRefused
	}
	a.seller, a.buyer = countStallAssets(seller), countStallAssets(buyer)
	var cost int64
	for _, row := range goods {
		if row.item <= 0 || row.item == 57 || row.qty <= 0 || row.price <= 0 || row.enchant < 0 {
			return errRefused
		}
		amount := int64(row.qty) * int64(row.price)
		if amount > math.MaxInt32-cost {
			return errRefused
		}
		cost += amount
		key := stallAsset{row.item, row.enchant}
		if !transferStallAsset(a.seller, a.buyer, key, int64(row.qty)) {
			return errRefused
		}
	}
	if int64(pay[0].qty) != cost || !transferStallAsset(a.buyer, a.seller, stallAsset{item: 57}, cost) {
		return errRefused
	}
	return nil
}

func transferStallAsset(from, to stallTotals, k stallAsset, n int64) bool {
	if from[k] < n || to[k] > math.MaxInt32-n {
		return false
	}
	from[k] -= n
	if from[k] == 0 {
		delete(from, k)
	}
	to[k] += n
	return true
}

func (a *stallAudit) matches(seller, buyer bag) bool {
	return maps.Equal(a.seller, countStallAssets(seller)) && maps.Equal(a.buyer, countStallAssets(buyer))
}

// Both bags are already locked by exchangeGoods. Verify the persisted
// rows in that transaction before recording a price or publishing a bag.
func (a *stallAudit) verify(ctx context.Context, q *storage.Queries, seller, buyer *play) error {
	if !a.matches(seller.bag(), buyer.bag()) {
		return errRefused
	}
	if err := seller.lockGoods(ctx, q); err != nil {
		return err
	}
	return buyer.lockGoods(ctx, q)
}
