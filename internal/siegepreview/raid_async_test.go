package siegepreview

import (
	"context"
	"testing"
	"time"
)

type blockedRoute struct {
	ground
	pool    *RoutePool
	started chan Point
	release chan struct{}
}

func (f *blockedRoute) QuestRoute(_, b Point, _ float64) []Point {
	f.started <- b
	select {
	case <-f.pool.Done():
		return nil
	case <-f.release:
		return []Point{b}
	}
}
func (f *blockedRoute) PollRoute(a, b Point, r float64, priority RoutePriority) ([]Point, RouteState) {
	return f.pool.Poll(f, "a", a, b, r, priority)
}

func TestAsyncShutdown(t *testing.T) {
	pool := NewRoutePool(3, 4)
	defer pool.Close()
	f := &blockedRoute{pool: pool, started: make(chan Point, 4), release: make(chan struct{})}
	workers := pool.Stats().Workers
	for i := range workers + 1 {
		f.PollRoute(Point{}, Point{X: float64(i)}, 80, MarchRoute)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for range workers {
		select {
		case <-f.started:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if s := pool.Stats(); s.Active != workers || s.Queued != 1 {
		t.Fatal(s)
	}
	pool.Close()
	if s := pool.Stats(); s.Active != 0 || s.Queued != 0 || s.Completed != 0 {
		t.Fatal(s)
	}
}

func TestAsyncPressure(t *testing.T) {
	pool := NewRoutePool(1, 1)
	defer pool.Close()
	f := &blockedRoute{pool: pool, started: make(chan Point, 4), release: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ask := func(x float64, priority RoutePriority, want RouteState) {
		t.Helper()
		_, state := f.PollRoute(Point{}, Point{X: x}, 80, priority)
		if state != want {
			t.Fatalf("goal %g state %d want %d", x, state, want)
		}
	}
	ask(1, MarchRoute, RouteSubmitted)
	select {
	case <-f.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	ask(1, MarchRoute, RoutePending)
	ask(2, MarchRoute, RouteSubmitted)
	ask(3, MarchRoute, RouteBusy)
	ask(3, ForgeRoute, RouteSubmitted)
	close(f.release)
	if err := pool.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	ask(3, MarchRoute, RouteReady)
	ask(1, MarchRoute, RouteReady)
	if s := pool.Stats(); s.Preempted != 1 || s.Rejected != 1 || s.Completed != 2 || s.Peak != 1 {
		t.Fatal(s)
	}
	ask(2, MarchRoute, RouteSubmitted)
	if _, state := pool.Poll(f, "b", Point{}, Point{X: 1}, 80, MarchRoute); state == RouteReady {
		t.Fatal("stale geometry")
	}
	pool.Close()
	ask(1, MarchRoute, RouteClosed)
}

func TestAsyncMarch(t *testing.T) {
	pool := NewRoutePool(1, 8)
	defer pool.Close()
	f := &blockedRoute{pool: pool, started: make(chan Point, 4), release: make(chan struct{})}
	e := encounter{geo: f, at: 1000}
	goal := Point{X: 240}
	a, b := &QuestPath{Goal: goal}, &QuestPath{Goal: goal}
	for _, p := range []*QuestPath{a, b} {
		pos := Point{}
		if p == b {
			pos.Y = 3
		}
		if e.planMarch(f, p.leg(pos), p) || p.WaitSince != 1000 || p.Retry != 0 {
			t.Fatal(p)
		}
	}
	if !a.Leading || b.Leading || pool.Stats().Submitted != 1 {
		t.Fatal(a, b)
	}
	close(f.release)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := pool.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	e = encounter{geo: f, at: 2000}
	b.Goal.X++
	if !e.planMarch(f, a.leg(Point{}), a) || a.WaitSince != 0 || a.Steps[0] != goal {
		t.Fatal(a)
	}
	if e.planMarch(f, b.leg(Point{}), b) || len(b.Steps) != 0 {
		t.Fatal("installed stale goal")
	}
}
