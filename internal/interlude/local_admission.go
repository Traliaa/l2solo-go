//go:build localdev && botworldtest

package interlude

import (
	"log/slog"
	"slices"
	"time"

	pop "l2solo/internal/bots/population"
)

// Existing fixture characters are already provisioned. Stage the starter
// reserve separately, without creating accounts or changing character data.
type managedReserve struct {
	since     time.Time
	admitted  map[int64]pop.Member
	players   []point
	remaining int
}

func (w *localWorld) beginScan(now time.Time) {
	b := w.behavior
	r := &b.reserve
	// PopulationService permits the first intact party even over budget.
	r.remaining = max(3, b.scan.MaxActivations)
	r.players = r.players[:0]
	g := w.game
	g.mu.Lock()
	for a := range g.chat {
		if a.events.Load() != nil || a.master != nil {
			continue
		}
		if v := a.here.Load(); v != nil {
			r.players = append(r.players, v.point)
		}
	}
	g.mu.Unlock()
	if r.since.IsZero() {
		r.since = now
		r.admitted = map[int64]pop.Member{}
	}
	w.population.retry = time.Time{}
}

func starterRegion(class int) string {
	switch class {
	case 0, 10:
		return "human"
	case 18, 25:
		return "elf"
	case 31, 38:
		return "dark_elf"
	case 44, 49:
		return "orc"
	case 53:
		return "dwarf"
	}
	return ""
}

// PopulationSeedPlanner.seedBatchSize never splits a cohort. The configured
// size is a floor, so reducing it cannot cancel a wave halfway through.
func (b *managedBehavior) stage(pool []localCandidate, now time.Time) {
	r := &b.reserve
	if now.Sub(r.since) < b.delay {
		return
	}
	r.since = now
	states := make([]pop.Member, 0, len(r.admitted))
	for _, c := range pool {
		if m, ok := r.admitted[c.ID]; ok {
			m.Level = c.Level
			r.admitted[c.ID] = m
		}
	}
	for _, m := range r.admitted {
		states = append(states, m)
	}
	plan, err := b.seed.Plan(nil, states, now.UnixMilli())
	if err != nil || plan.Needed == 0 {
		return
	}
	budget := min(max(b.batch, plan.Needed), b.seed.Limit-plan.Existing)
	for _, m := range states {
		plan.Targets[m.Region]--
	}
	for _, c := range pool {
		if budget <= 0 {
			break
		}
		region := starterRegion(c.ClassID)
		if c.Level != 1 || plan.Targets[region] <= 0 {
			continue
		}
		if _, ok := r.admitted[c.ID]; ok {
			continue
		}
		r.admitted[c.ID] = pop.Member{Account: c.user, Region: region, Level: c.Level, ClassID: c.ClassID, Wave: plan.Wave}
		plan.Targets[region]--
		budget--
	}
}

func (b *managedBehavior) eligible(c *localCandidate) bool {
	if c.Level == 1 && starterRegion(c.ClassID) != "" {
		if _, ok := b.reserve.admitted[c.ID]; !ok {
			return false
		}
	}
	// No observer is the isolated autonomous hunt mode. With an observer,
	// use the C4 horizontal activation radius for new sessions only.
	if len(b.reserve.players) == 0 {
		return b.resolver
	}
	return slices.ContainsFunc(b.reserve.players, func(at point) bool { return distance2(c.at, at) <= b.scan.Radius })
}

func (w *localWorld) filterReserve(now time.Time) {
	if w.behavior == nil {
		return
	}
	b := w.behavior
	pool := w.population.candidates
	b.stage(pool, now)
	if b.raids && b.resolver && len(pool) >= 9 {
		for _, n := range b.bosses {
			if n.raid.down.Load() {
				continue
			}
			if ids := b.raidShortlist(pool, int(n.data.Level)); len(ids) > 0 {
				slog.Debug("local raid roster requires nine-member admission", "boss", n.data.ID, "candidates", len(ids))
				break
			}
		}
	}
	w.population.candidates = slices.DeleteFunc(pool, func(c localCandidate) bool { return !b.eligible(&c) })
}

// OpportunisticRaidPolicy: build a cold shortlist only. A proposal is not
// permission to pull. The session runner supports three members and cannot
// certify nine sets of supplies, buffs and gear.
func (b *managedBehavior) raidShortlist(pool []localCandidate, boss int) []int64 {
	if !b.raids || !b.resolver || len(pool) < 9 || b.seed.Limit < 9 {
		return nil
	}
	for low := max(20, boss-2); low <= boss+7; low++ {
		need := map[string]int{"tank": 1, "healer": 2, "dps": 6}
		var ids []int64
		for _, c := range pool {
			if c.Level < low || c.Level > min(low+7, boss+7) || starterRegion(c.ClassID) != "" || need[c.Role] == 0 {
				continue
			}
			need[c.Role]--
			ids = append(ids, c.ID)
			if len(ids) == 9 {
				return ids
			}
		}
	}
	return nil
}
