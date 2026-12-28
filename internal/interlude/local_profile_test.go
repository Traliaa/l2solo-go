//go:build localdev && botworldtest

package interlude

import (
	"context"
	"os"
	"runtime/pprof"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type huntProfile struct {
	huntQueryTime
	commits, commitNS, lootNS atomic.Int64
}
type sqlPhase struct{}

func (p *huntProfile) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	var phase byte
	switch {
	case strings.EqualFold(d.SQL, "commit"):
		phase = 1
	case strings.Contains(d.SQL, "PickInterludeAdenaBatch"):
		phase = 2
	}
	return p.huntQueryTime.TraceQueryStart(context.WithValue(ctx, sqlPhase{}, phase), c, d)
}
func (p *huntProfile) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	dt := time.Since(ctx.Value(huntQueryStart{}).(time.Time)).Nanoseconds()
	switch ctx.Value(sqlPhase{}).(byte) {
	case 1:
		p.commits.Add(1)
		p.commitNS.Add(dt)
	case 2:
		p.lootNS.Add(dt)
	}
	p.huntQueryTime.TraceQueryEnd(ctx, c, d)
}

func (p *huntProfile) begin(t *testing.T) func() {
	t.Helper()
	p.queries.Store(0)
	p.ns.Store(0)
	p.commits.Store(0)
	p.commitNS.Store(0)
	p.lootNS.Store(0)
	if path := os.Getenv("TEST_BOT_CPU"); path != "" {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if err = pprof.StartCPUProfile(f); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		return func() {
			pprof.StopCPUProfile()
			if err := f.Close(); err != nil {
				t.Error(err)
			}
		}
	}
	return func() {}
}
func (p *huntProfile) report(t *testing.T, times, other []time.Duration) {
	var sum time.Duration
	for _, v := range times {
		sum += v
	}
	slices.Sort(other)
	t.Logf("profile ticks=%d total_ms=%d queries=%d commits=%d sql_ms=%d commit_ms=%d adena_query_ms=%d outside_sql_p95_ms=%.3f", len(times), sum.Milliseconds(), p.queries.Load(), p.commits.Load(), p.elapsed().Milliseconds(), p.commitNS.Load()/1e6, p.lootNS.Load()/1e6, float64(other[len(other)*95/100-1])/1e6)
}
