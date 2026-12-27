package siegepreview

import (
	"context"
	"runtime"
	"slices"
	"sync"
)

type RouteState uint8

const (
	RouteReady RouteState = iota
	RouteSubmitted
	RoutePending
	RouteBusy
	RouteClosed
)

type asyncNavigator interface {
	PollRoute(from, to Point, radius float64, urgent bool) ([]Point, RouteState)
}

type routeKey struct {
	questLeg
	geometry string
}
type routeJob struct {
	key    routeKey
	nav    QuestNavigator
	urgent bool
}
type PoolStats struct {
	Workers, Active, Peak, Queued, Submitted, Completed, Preempted, Rejected, Hits int
}

// RoutePool belongs to one immutable data pack. Only the simulation
// goroutine installs paths. Workers never hold a pointer to a World.
type RoutePool struct {
	mu      sync.Mutex
	wake    *sync.Cond
	wg      sync.WaitGroup
	stop    chan struct{}
	idle    chan struct{}
	closed  bool
	limit   int
	queue   []routeJob
	pending map[routeKey]bool
	ready   map[routeKey][]Point
	ring    [256]routeKey
	next    int
	stats   PoolStats
}

func NewRoutePool(workers, limit int) *RoutePool {
	if workers <= 0 {
		workers = 4
	}
	workers = min(workers, 4, max(1, runtime.GOMAXPROCS(0)-1))
	if limit <= 0 {
		limit = 128
	}
	p := &RoutePool{limit: limit, stop: make(chan struct{}), idle: make(chan struct{}), pending: map[routeKey]bool{}, ready: map[routeKey][]Point{}}
	close(p.idle)
	p.wake = sync.NewCond(&p.mu)
	p.stats.Workers = workers
	for range workers {
		p.wg.Go(p.run)
	}
	return p
}
func (p *RoutePool) Done() <-chan struct{} { return p.stop }
func (p *RoutePool) Stats() PoolStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.stats
	s.Queued = len(p.queue)
	return s
}

// WaitIdle is a barrier for offline tests only.
func (p *RoutePool) WaitIdle(ctx context.Context) error {
	p.mu.Lock()
	idle := p.idle
	p.mu.Unlock()
	select {
	case <-idle:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *RoutePool) Close() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.stop)
		if len(p.pending) > 0 {
			close(p.idle)
		}
		p.queue = nil
		clear(p.pending)
		clear(p.ready)
		p.wake.Broadcast()
	}
	p.mu.Unlock()
	p.wg.Wait()
}

// Poll accepts a frozen navigator. Returned turns are shared and immutable.
// A nil ready result is a completed negative search, never backpressure.
func (p *RoutePool) Poll(nav QuestNavigator, geometry string, from, to Point, radius float64, urgent bool) ([]Point, RouteState) {
	key := routeKey{questLeg{from, to, radius}, geometry}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, RouteClosed
	}
	if path, ok := p.ready[key]; ok {
		p.stats.Hits++
		return path, RouteReady
	}
	if p.pending[key] {
		return nil, RoutePending
	}
	if len(p.pending) == 0 {
		p.idle = make(chan struct{})
	}
	n := len(p.queue)
	if n >= p.limit {
		if !urgent || p.queue[n-1].urgent {
			p.stats.Rejected++
			return nil, RouteBusy
		}
		delete(p.pending, p.queue[n-1].key)
		n--
		p.queue = p.queue[:n]
		p.stats.Preempted++
	}
	if urgent {
		for n > 0 && !p.queue[n-1].urgent {
			n--
		}
	}
	p.queue = slices.Insert(p.queue, n, routeJob{key, nav, urgent})
	p.pending[key] = true
	p.stats.Submitted++
	p.wake.Signal()
	return nil, RouteSubmitted
}

func (p *RoutePool) run() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		for len(p.queue) == 0 && !p.closed {
			p.wake.Wait()
		}
		if p.closed {
			return
		}
		job := p.queue[0]
		p.queue = slices.Delete(p.queue, 0, 1)
		p.stats.Active++
		p.stats.Peak = max(p.stats.Peak, p.stats.Active)
		p.mu.Unlock()
		k := job.key
		path := job.nav.QuestRoute(k.From, k.To, k.Radius)
		p.mu.Lock()
		p.stats.Active--
		if p.closed {
			return
		}
		p.stats.Completed++
		delete(p.pending, k)
		if len(p.pending) == 0 {
			close(p.idle)
		}
		if len(p.ready) == len(p.ring) {
			delete(p.ready, p.ring[p.next])
		}
		p.ready[k] = path
		p.ring[p.next] = k
		p.next = (p.next + 1) % len(p.ring)
	}
}
