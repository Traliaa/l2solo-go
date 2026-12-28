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

type huntMinute struct {
	durations                              [600]time.Duration
	count, slow, commitBound, outsideBound int
	peak, peakSQL, peakCommit              time.Duration
}

func (m *huntMinute) add(d, sql, commit time.Duration) {
	m.durations[m.count] = d
	m.count++
	if d > 100*time.Millisecond {
		m.slow++
		if d-commit <= 100*time.Millisecond {
			m.commitBound++
		}
		if d-sql > 100*time.Millisecond {
			m.outsideBound++
		}
	}
	if d > m.peak {
		m.peak, m.peakSQL, m.peakCommit = d, sql, commit
	}
}
func (m *huntMinute) log(t *testing.T, tick int) {
	t.Helper()
	if m.count != len(m.durations) {
		t.Fatal("incomplete measurement window")
	}
	slices.Sort(m.durations[:])
	ms := func(d time.Duration) float64 { return float64(d) / 1e6 }
	t.Logf("minute=%d p95=%.3f p99=%.3f max=%.3f peak_sql=%.3f peak_commit=%.3f over100=%d commit_bound=%d outside_bound=%d", tick/600, ms(m.durations[569]), ms(m.durations[593]), ms(m.peak), ms(m.peakSQL), ms(m.peakCommit), m.slow, m.commitBound, m.outsideBound)
}

func TestHuntMinutePeak(t *testing.T) {
	var m huntMinute
	for i := range 600 {
		d, sql, commit := 100, 40, 15
		switch i {
		case 10:
			d, sql, commit = 110, 95, 90
		case 11:
			d, sql, commit = 120, 51, 45
		}
		m.add(time.Duration(d)*time.Millisecond, time.Duration(sql)*time.Millisecond, time.Duration(commit)*time.Millisecond)
	}
	m.log(t, 600)
	if m.slow != 2 || m.commitBound != 2 || m.outsideBound != 0 || m.peak != 120*time.Millisecond || m.peakSQL != 51*time.Millisecond || m.peakCommit != 45*time.Millisecond {
		t.Fatal("peak must use SQL and commit times from the same pulse")
	}
}
