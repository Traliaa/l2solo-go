package population

import "math"

type CastleFinance struct {
	Castle, Owner, ManagedBy, SettleAt int64
	Treasury, Tax                      int64
	Battle                             bool
}

// Settle returns a proposed state and the warehouse credit. The world must
// recheck ownership, balances and the settlement deadline in one transaction.
func (f CastleFinance) Settle(at, warehouse int64, autonomous bool) (CastleFinance, int64) {
	if f.Owner <= 0 || f.Battle || warehouse < 0 || f.ManagedBy == f.Owner && at < f.SettleAt {
		return f, 0
	}
	if !autonomous {
		f.ManagedBy = 0
		f.SettleAt = 0
		return f, 0
	}
	var amount int64
	if f.ManagedBy != f.Owner {
		f.Tax = 15
	} else {
		amount = max(0, min(f.Treasury-10000, math.MaxInt32-warehouse))
		f.Treasury -= amount
	}
	f.ManagedBy = f.Owner
	f.SettleAt = at + 60*siegeMinute
	return f, amount
}

type CastleIncome struct{ Tax, Local, Tribute int64 }

func (f CastleFinance) Income(price int64, aden CastleFinance) CastleIncome {
	if f.Owner <= 0 || price <= 0 || price > math.MaxInt32 || f.Tax < 0 || f.Tax > 100 {
		return CastleIncome{}
	}
	tax := price * f.Tax / 100
	var tribute int64
	if f.Castle != 5 && aden.Castle == 5 && aden.Owner > 0 && aden.Tax > 0 && aden.Tax <= 100 {
		tribute = tax * aden.Tax / 100
	}
	return CastleIncome{tax, max(0, min(tax-tribute, math.MaxInt32-f.Treasury)), max(0, min(tribute, math.MaxInt32-aden.Treasury))}
}
