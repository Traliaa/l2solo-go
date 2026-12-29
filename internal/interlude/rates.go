package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"math"
	"strconv"
	"sync/atomic"
	"time"
)

type rewardRates struct{ xp, sp, adena, drop float64 }
type liveRates struct{ value atomic.Pointer[rewardRates] }

func (r *liveRates) current() rewardRates {
	if v := r.value.Load(); v != nil {
		return *v
	}
	return rewardRates{1, 1, 1, 1}
}

func (r *liveRates) apply(data []byte) bool {
	var values map[string]string
	if json.Unmarshal(data, &values) != nil || values == nil {
		return false
	}
	next := rewardRates{1, 1, 1, 1}
	for key, dst := range map[string]*float64{"General.expRate": &next.xp, "General.spRate": &next.sp, "General.adenaRate": &next.adena, "General.dropChanceRate": &next.drop} {
		if raw, ok := values[key]; ok {
			n, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(n) || n < 0.01 || n > 10000 {
				return false
			}
			*dst = n
		}
	}
	r.value.Store(&next)
	return true
}

// Read only reward fields. Keep the last consistent snapshot through a DB outage.
func (g *Game) WatchRates(ctx context.Context, db *sql.DB) {
	var last int64
	failed := false
	refresh := func() {
		q, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		var rev int64
		var data []byte
		err := db.QueryRowContext(q, `SELECT revision, jsonb_strip_nulls(jsonb_build_object(
 'General.expRate',settings->'General.expRate','General.spRate',settings->'General.spRate',
 'General.adenaRate',settings->'General.adenaRate','General.dropChanceRate',settings->'General.dropChanceRate'))
 FROM bot_profile WHERE server_id=$1`, g.server.ID).Scan(&rev, &data)
		if err != nil || rev != last && !g.rates.apply(data) {
			if !failed && ctx.Err() == nil {
				slog.Warn("CT0 reward profile unavailable, keeping current rates", "server", g.server.ID)
			}
			failed = true
			return
		}
		if last != rev || failed {
			last = rev
			failed = false
			v := g.rates.current()
			slog.Info("CT0 reward rates active", "server", g.server.ID, "revision", rev, "xp", v.xp, "sp", v.sp, "adena", v.adena, "drop", v.drop)
		}
	}
	refresh()
	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				refresh()
			}
		}
	}()
}

func (r rewardRates) amount(id, count int32) int32 {
	if id != 57 {
		return count
	}
	return int32(max(1, min(math.MaxInt32, math.Round(float64(count)*r.adena))))
}
