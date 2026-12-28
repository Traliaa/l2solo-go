package siegepreview

import (
	"context"
	"runtime"
	"slices"
	"sync"
	"time"
)

type RouteState uint8

const (
	RouteReady RouteState = iota
	RouteSubmitted
	RoutePending
	RouteBusy
	RouteClosed
)

type RoutePriority int

const (
	TownRoute   RoutePriority = 10
	MarchRoute  RoutePriority = 50
	ForgeRoute  RoutePriority = 90
	CombatRoute RoutePriority = 100
)

type asyncNavigator interface {
	PollRoute(from, to Point, radius float64, priority RoutePriority) ([]Point, RouteState)
}

type routeKey struct {
	questLeg
	geometry string
}
type routeJob struct {
	key      routeKey
	nav      QuestNavigator
	priority RoutePriority
}
type PoolStats struct {
	Promoted, Combat, BudgetDeferrals                                              int
	Workers, Active, Peak, Queued, Submitted, Completed, Preempted, Rejected, Hits int
}

// RoutePool belongs to one immutable data pack. Only the simulation
// goroutine installs paths. Workers never hold a pointer to a World.
type RoutePool struct {
	mu       sync.Mutex
	wake     *sync.Cond
	wg       sync.WaitGroup
	stop     chan struct{}
	idle     chan struct{}
	closed   bool
	limit    int
	queue    []routeJob
	pending  map[routeKey]RoutePriority
	ready    map[routeKey][]Point
	ring     [256]routeKey
	next     int
	stats    PoolStats
	window   time.Time
	townWork time.Duration
	timer    *time.Timer
	burst    int
}

func NewRoutePool(workers, limit int) *RoutePool {
	if workers <= 0 {
		workers = 4
	}
	workers = min(workers, 4, max(1, runtime.GOMAXPROCS(0)-1))
	if limit <= 0 {
		limit = 128
	}
	p := &RoutePool{limit: limit, stop: make(chan struct{}), idle: make(chan struct{}), pending: map[routeKey]RoutePriority{}, ready: map[routeKey][]Point{}}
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
		if p.timer != nil {
			p.timer.Stop()
		}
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
func (p *RoutePool) Poll(nav QuestNavigator, geometry string, from, to Point, radius float64, priority RoutePriority) ([]Point, RouteState) {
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
	if current, exists := p.pending[key]; exists {
		if current >= priority {
			return nil, RoutePending
		}
		p.pending[key] = priority
		// Promote a queued duplicate without restarting a running search.
		for i, job := range p.queue {
			if job.key == key && job.priority < priority {
				p.queue = slices.Delete(p.queue, i, i+1)
				job.priority = priority
				p.enqueue(job)
				p.stats.Promoted++
				break
			}
		}
		return nil, RoutePending
	}
	if len(p.pending) == 0 {
		p.idle = make(chan struct{})
	}
	n := len(p.queue)
	if n >= p.limit {
		if priority <= p.queue[n-1].priority {
			p.stats.Rejected++
			return nil, RouteBusy
		}
		delete(p.pending, p.queue[n-1].key)
		n--
		p.queue = p.queue[:n]
		p.stats.Preempted++
	}
	p.enqueue(routeJob{key, nav, priority})
	p.pending[key] = priority
	p.stats.Submitted++
	return nil, RouteSubmitted
}

func (p *RoutePool) enqueue(job routeJob) {
	n := len(p.queue)
	for n > 0 && p.queue[n-1].priority < job.priority {
		n--
	}
	p.queue = slices.Insert(p.queue, n, job)
	p.wake.Signal()
}

// Aim for one running and one waiting wave. Keep one admission for
// old requests, even under pressure. Local combat bypasses this limit.
func (s PoolStats) MarchBudget() int {
	return max(1, min(walkSearchLimit, 2*s.Workers-s.Active-s.Queued))
}

// PathfindingWorkerPool limits completed town work to 80 ms per second.
// A running search can overshoot. Wake sleeping workers even without a poll.
func (p *RoutePool) eligible(now time.Time) int {
	if now.Sub(p.window) >= time.Second {
		p.window = now
		p.townWork = 0
	}
	if len(p.queue) == 0 {
		return -1
	}
	if p.queue[0].priority == TownRoute && p.townWork >= 80*time.Millisecond {
		if p.timer == nil {
			p.stats.BudgetDeferrals++
			p.timer = time.AfterFunc(time.Second-now.Sub(p.window), func() {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.timer = nil
				p.wake.Broadcast()
			})
		}
		return -1
	}
	// One eligible lower-priority job after eight consecutive combat jobs.
	if p.burst >= 8 {
		for i, j := range p.queue {
			if j.priority < CombatRoute && (j.priority != TownRoute || p.townWork < 80*time.Millisecond) {
				return i
			}
		}
	}
	return 0
}

func (p *RoutePool) run() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		if p.closed {
			return
		}
		i := p.eligible(time.Now())
		if i < 0 {
			p.wake.Wait()
			continue
		}
		job := p.queue[i]
		p.queue = slices.Delete(p.queue, i, i+1)
		if job.priority >= CombatRoute {
			p.burst++
			p.stats.Combat++
		} else {
			p.burst = 0
		}
		p.stats.Active++
		p.stats.Peak = max(p.stats.Peak, p.stats.Active)
		p.mu.Unlock()
		k := job.key
		started := time.Now()
		path := job.nav.QuestRoute(k.From, k.To, k.Radius)
		p.mu.Lock()
		if job.priority == TownRoute {
			p.townWork += time.Since(started)
		}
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
