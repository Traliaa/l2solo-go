package siegepreview

import (
	"cmp"
	"math"
	"slices"
)

// The index is transient. The authoritative encounter roster defines the
// tie order even when a query crosses cells or an actor changes cells.
type combatCell struct{ x, y int }

func cellAt(p Point) combatCell {
	return combatCell{int(math.Floor(p.X / 1024)), int(math.Floor(p.Y / 1024))}
}

type combatGrid struct {
	cells map[combatCell][]*combatant
	npcs  []*combatant
	clans map[int64][]*combatant
}
type AIStats struct {
	Queries, Candidates, Scans, Deferred int
}

func (e *encounter) indexCombat() {
	g := &combatGrid{cells: map[combatCell][]*combatant{}, clans: map[int64][]*combatant{}}
	for i, c := range e.all {
		c.ordinal = i
		if c.id < 0 {
			g.npcs = append(g.npcs, c)
		}
		k := cellAt(c.Actor.Position)
		g.cells[k] = append(g.cells[k], c)
		g.clans[c.clan] = append(g.clans[c.clan], c)
	}
	e.grid = g
}

func (e *encounter) place(c *combatant, q Point) {
	old, next := cellAt(c.Actor.Position), cellAt(q)
	c.Actor.Position = q
	if e.grid == nil || old == next {
		return
	}
	bucket := e.grid.cells[old]
	if i := slices.Index(bucket, c); i >= 0 {
		e.grid.cells[old] = slices.Delete(bucket, i, i+1)
		e.grid.cells[next] = append(e.grid.cells[next], c)
	}
}

// A small group of guards inside a crowd needs no scan of player cells.
func (e *encounter) areaNPCs(center Point, r float64) []*combatant {
	if e.grid != nil && len(e.grid.npcs) <= 128 {
		e.ai.Queries++
		e.ai.Candidates += len(e.grid.npcs)
		return e.grid.npcs
	}
	return e.nearby(center, r)
}

func (e *encounter) clanRoster(c *combatant) []*combatant {
	if e.grid == nil {
		return e.all
	}
	return e.grid.clans[c.clan]
}

// Only the broad phase is planar. Callers retain their own height, range,
// line of sight, party and invulnerability tests.
func (e *encounter) nearby(center Point, r float64) []*combatant {
	return e.nearbyInto(nil, center, r)
}

func (e *encounter) nearbyInto(dst []*combatant, center Point, r float64) []*combatant {
	e.ai.Queries++
	if e.grid == nil || !(r >= 0 && r <= 8192) {
		e.ai.Candidates += len(e.all)
		return e.all
	}
	lo := cellAt(Point{X: center.X - r, Y: center.Y - r})
	hi := cellAt(Point{X: center.X + r, Y: center.Y + r})
	// Count first so a crowded query spanning multiple cells can reuse
	// the roster without first copying nearly all of it.
	count := 0
	for x := lo.x; x <= hi.x; x++ {
		for y := lo.y; y <= hi.y; y++ {
			count += len(e.grid.cells[combatCell{x, y}])
		}
	}
	e.ai.Candidates += count
	if count == len(e.all) {
		return e.all
	}
	out := slices.Grow(dst[:0], count)
	for x := lo.x; x <= hi.x; x++ {
		for y := lo.y; y <= hi.y; y++ {
			bucket := e.grid.cells[combatCell{x, y}]
			out = append(out, bucket...)
		}
	}
	slices.SortFunc(out, func(a, b *combatant) int { return cmp.Compare(a.ordinal, b.ordinal) })
	return out
}

// HotActorLodPolicy keeps combat at full rate. Stagger only empty ambient
// scans on large rosters. Persist the deadline, not the grid, in snapshots.
func (e *encounter) ambient(c *combatant) bool {
	return len(e.all) >= 256 && c.id > 0 && c.member.Bot && c.raid == nil && c.questTarget == nil && c.epic == nil &&
		c.Casting == nil && c.Raising == 0 && !c.recent(e.at, 15000) &&
		(c.LastVictim == 0 || e.at-c.LastStrike > 15000) && (c.Focus == 0 || c.FocusUntil < e.at)
}
func (e *encounter) deferScan(c *combatant) bool {
	if !e.ambient(c) {
		c.NextScan = 0
		return false
	}
	if c.NextScan > e.at {
		e.ai.Deferred++
		return true
	}
	return false
}
func (e *encounter) emptyScan(c *combatant) {
	if !e.ambient(c) {
		return
	}
	const interval = 3000
	phase := (c.id % 3) * 1000
	c.NextScan = e.at + interval - (e.at%interval-phase+interval)%interval
}
