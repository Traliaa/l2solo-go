package main

import (
	"context"
	"fmt"
	"github.com/spf13/cobra"
	"log/slog"
	"sort"
	"time"
)

// Each shard gets one turn per second. A courier walks out, collects a parcel and returns.
type courier struct {
	position, destination int
	returning             bool
}
type simulation struct {
	agents    [3000]courier
	turn      int
	Delivered uint64
	Active    int
	TickUS    int64
	Revision  int64
}

func (s *simulation) step(n int) {
	start := time.Now()
	s.Active = n
	for i := s.turn; i < n; i += 10 {
		c := &s.agents[i]
		if c.returning {
			c.position--
			if c.position == 0 {
				s.Delivered++
				c.returning = false
			}
		} else {
			if c.destination == 0 {
				c.destination = 3 + i%13
			}
			c.position++
			if c.position == c.destination {
				c.returning = true
			}
		}
	}
	s.turn = (s.turn + 1) % 10
	s.TickUS = time.Since(start).Microseconds()
}
func (a *console) run(ctx context.Context) {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c, cancel := context.WithTimeout(ctx, 2*time.Second)
				row, err := a.q.Current(c)
				cancel()
				if err == nil {
					a.settings.Store(&row)
				} else if ctx.Err() == nil {
					slog.Warn("settings refresh failed")
				}
			}
		}
	}()
	defer func() { <-finished }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var s simulation
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cfg := a.settings.Load()
			s.Revision = cfg.Revision
			if a.enabled && !cfg.Paused {
				s.step(int(cfg.Agents))
			} else {
				s.Active = 0
				s.TickUS = 0
			}
			a.live.Store(&snapshot{s.Active, s.Delivered, s.TickUS, s.Revision})
		}
	}
}
func benchmark(_ *cobra.Command, _ []string) {
	for _, n := range []int{100, 500, 1000, 1700, 3000} {
		var s simulation
		times := make([]int, 10000)
		for i := range times {
			start := time.Now()
			s.step(n)
			times[i] = int(time.Since(start))
		}
		sort.Ints(times)
		fmt.Printf("agents=%d ticks=10000 p50=%dns p95=%dns p99=%dns delivered=%d\n", n, times[4999], times[9499], times[9899], s.Delivered)
	}
}
