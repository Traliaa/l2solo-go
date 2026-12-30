package interlude

import (
	"context"
	"database/sql"
	"math"
	"os"
	"slices"
	"time"
)

type giranHistory struct {
	prices  map[int32]int32
	demand  map[int32]giranDemand
	loading chan []giranFill
	cancel  context.CancelFunc
	next    time.Time
}

type giranFill struct {
	actor, item, price, units, rate int32
	at                              time.Time
	kind                            string
}

func (t *worldTrio) priceHistoryEnabled() bool {
	return !t.qa && t.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_PRICE_HISTORY") == "1"
}

func (h *giranHistory) stop() {
	if h.cancel != nil {
		h.cancel()
	}
	*h = giranHistory{}
}

// Bound work before joining characters. The observation table also
// contains craft fees and rate announcements, neither of which are fills.
func readGiranFills(ctx context.Context, db *sql.DB) []giranFill {
	rows, err := db.QueryContext(ctx, `SELECT c.owner_name,p.product,p.unit_price,p.quantity,p.rate,p.recorded_at,p.kind
FROM (SELECT actor,kind,product,unit_price,quantity,rate,recorded_at,event_id
 FROM public.bot_market_prices ORDER BY event_id DESC LIMIT 4096) p
JOIN public.interlude_characters c ON c.object_id=p.actor
WHERE p.kind IN ('ask','bid') AND p.recorded_at BETWEEN now()-interval '72 hours' AND now()
 AND (starts_with(c.owner_name,'w1_starter_') OR starts_with(c.owner_name,'world1_trio_'))
ORDER BY p.recorded_at DESC,p.event_id DESC`)
	if err != nil {
		return nil
	}
	fills := make([]giranFill, 0)
	owners := map[string]int32{}
	for rows.Next() {
		var f giranFill
		var owner string
		if err = rows.Scan(&owner, &f.item, &f.price, &f.units, &f.rate, &f.at, &f.kind); err != nil {
			break
		}
		if owners[owner] == 0 {
			owners[owner] = int32(len(owners) + 1)
		}
		f.actor = owners[owner]
		fills = append(fills, f)
	}
	if rows.Close() != nil || err != nil || rows.Err() != nil {
		return nil
	}
	return fills
}

// PriceBook.Tape: one latest vote per account and template. CT0 records
// one party, not a pair. Reject observations far from the median before
// applying bounded volume and 12-hour exponential decay.
func giranMarketStats(now time.Time, defs itemDefs, fills []giranFill) (map[int32]int32, map[int32]giranDemand) {
	latest := map[[2]int32]giranFill{}
	for _, f := range fills {
		ref := defs[f.item].price
		if f.actor <= 0 || f.item == 57 || (f.kind != "ask" && f.kind != "bid") || ref <= 0 || ref > 50000 || f.at.After(now) || now.Sub(f.at) > 72*time.Hour ||
			f.units < 1 || f.units > 100000 || f.price < giranFloor(ref) || f.price > ref || (100*f.price+ref/2)/ref != f.rate {
			continue
		}
		k := [2]int32{f.actor, f.item}
		if old, ok := latest[k]; !ok || f.at.After(old.at) {
			latest[k] = f
		}
	}
	groups := map[int32][]giranFill{}
	for _, f := range latest {
		groups[f.item] = append(groups[f.item], f)
	}
	prices := map[int32]int32{}
	demand := map[int32]giranDemand{}
	for item, group := range groups {
		if len(group) < 3 {
			continue
		}
		slices.SortFunc(group, func(a, b giranFill) int {
			if a.price == b.price {
				return int(a.actor) - int(b.actor)
			}
			return int(a.price - b.price)
		})
		median := group[len(group)/2].price
		var sum, weight float64
		var book giranDemand
		votes := 0
		for _, f := range group {
			if absDelta(f.price, median)*10 > int64(median) {
				continue
			}
			decay := math.Exp(-now.Sub(f.at).Hours() / 12)
			book.record(f, decay)
			mass := (1 + min(2, math.Log1p(float64(f.units))*.45)) * decay
			sum += float64(f.price) * mass
			weight += mass
			votes++
		}
		if votes >= 3 {
			prices[item] = int32(math.Round(sum / weight))
			demand[item] = book
		}
	}
	return prices, demand
}

func (t *worldTrio) giranPricePulse(now time.Time) {
	h := &t.peerTrade.history
	if !t.priceHistoryEnabled() {
		if h.loading != nil || h.prices != nil {
			h.stop()
		}
		return
	}
	if h.loading != nil {
		select {
		case fills := <-h.loading:
			h.cancel()
			h.loading, h.cancel = nil, nil
			h.prices, h.demand = giranMarketStats(now, t.g.defs, fills)
			h.next = now.Add(time.Minute)
			if fills == nil {
				h.next = now.Add(15 * time.Second)
			}
		default:
		}
		return
	}
	if now.Before(h.next) || t.g.db == nil {
		return
	}
	db := t.g.db
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	done := make(chan []giranFill, 1)
	h.loading, h.cancel = done, cancel
	go func() { done <- readGiranFills(ctx, db) }()
}
