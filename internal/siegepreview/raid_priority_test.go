package siegepreview

import (
	"context"
	"testing"
	"time"
)

func TestPriorityBudget(t *testing.T) {
	s := PoolStats{Workers: 3}
	if s.MarchBudget() != 4 {
		t.Fatal(s)
	}
	s.Active, s.Queued = 3, 1
	if s.MarchBudget() != 2 {
		t.Fatal(s)
	}
	s.Queued = 128
	if s.MarchBudget() != 1 {
		t.Fatal(s)
	}

	p := &RoutePool{burst: 8, queue: []routeJob{{priority: CombatRoute}, {priority: MarchRoute}}}
	if p.eligible(time.Now()) != 1 {
		t.Fatal("starved march")
	}
}

func TestPriorityTownWake(t *testing.T) {
	pool := NewRoutePool(1, 4)
	defer pool.Close()
	f := &blockedRoute{pool: pool, started: make(chan Point, 4), release: make(chan struct{})}
	close(f.release)
	pool.mu.Lock()
	pool.townWork = 80 * time.Millisecond
	pool.window = time.Now()
	pool.mu.Unlock()
	f.PollRoute(Point{}, Point{X: 1}, 80, TownRoute)
	f.PollRoute(Point{}, Point{X: 2}, 80, CombatRoute)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := pool.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	if s := pool.Stats(); s.Combat != 1 || s.BudgetDeferrals != 1 || s.Completed != 2 {
		t.Fatal(s)
	}
	if first := <-f.started; first.X != 2 {
		t.Fatal(first)
	}
}

func TestPriorityPromotion(t *testing.T) {
	pool := NewRoutePool(1, 2)
	defer pool.Close()
	f := &blockedRoute{pool: pool, started: make(chan Point, 4), release: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	f.PollRoute(Point{}, Point{X: 1}, 80, MarchRoute)
	select {
	case <-f.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	f.PollRoute(Point{}, Point{X: 2}, 80, ForgeRoute)
	f.PollRoute(Point{}, Point{X: 3}, 80, TownRoute)
	f.PollRoute(Point{}, Point{X: 3}, 80, CombatRoute)
	close(f.release)
	if err := pool.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	if s := pool.Stats(); s.Promoted != 1 || s.Combat != 1 || s.Completed != 3 {
		t.Fatal(s)
	}
	if first := <-f.started; first.X != 3 {
		t.Fatal(first)
	}
}

type detourFloor struct {
	ground
	calls int
}

func (f *detourFloor) Straight(a, b Point) bool { return b.Y == 0 }
func (f *detourFloor) PollCombat(a, b Point) ([]Point, RouteState) {
	f.calls++
	if f.calls == 1 {
		return nil, RouteSubmitted
	}
	return []Point{{X: 60}}, RouteReady
}
func TestPriorityCombat(t *testing.T) {
	f := &detourFloor{}
	e := encounter{geo: f}
	for range 10000 {
		if _, ok := advance(e.movementSurface("pursue"), Point{}, Point{X: 70}, 90); !ok {
			t.Fatal("direct")
		}
	}
	if f.calls != 0 {
		t.Fatal("queued direct moves")
	}
	goal := Point{Y: 100}
	if _, ok := advance(e.movementSurface("escape"), Point{}, goal, 90); ok {
		t.Fatal("moved before ready")
	}
	q, ok := advance(e.movementSurface("escape"), Point{}, goal, 90)
	if !ok || q.X != 60 || e.march.stats.CombatSearches != 1 || e.march.stats.CombatDeferred != 1 {
		t.Fatal(q, e.march.stats)
	}
}
