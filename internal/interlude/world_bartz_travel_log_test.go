package interlude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"
)

func testBartzTravelLogStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("TEST_TRIO_TRAVEL_LOG", "1")
	t.Setenv("L2SOLO_BARTZ_TRAVEL_LOG", "1")
	testBartzRouteStorage(t, g)
}

func verifyBartzTravelLog(t *testing.T, w *worldTrio, b *raidParty, now time.Time) {
	t.Helper()
	l := &w.travelLog
	if len(l.pending) != 1 {
		t.Fatal("missing or duplicate raid trip", len(l.pending))
	}
	j := l.pending[0]
	if j.at != now || j.boss != b.boss.data.ID || j.gate != 30001 || j.index != 0 || !j.started || j.uncertain || !j.walking || j.landed != 3 {
		t.Fatal("wrong route", j)
	}
	var total int64
	for slot, s := range w.parties[0].members {
		// The calling fixture has already checked each bag and landing against SQL.
		if j.paid[slot] <= 0 || j.paid[slot] != 100000-s.count(57) {
			t.Fatal("missing or wrong fare", slot)
		}
		total += int64(j.paid[slot])
	}
	summary := flushTravelSummary(t, l)
	if summary["paid"] != 3 || summary["landed"] != 3 || summary["walking"] != 1 || summary["adena"] != total || summary["selected"] != 1 {
		t.Fatal(summary)
	}
	t.Log("verified anonymous raid travel totals against three committed CT0 fares and landings")
}

func flushTravelSummary(t *testing.T, l *bartzTravelLog) map[string]int64 {
	t.Helper()
	var buf bytes.Buffer
	l.sink = slog.NewJSONHandler(&buf, nil)
	l.flush()
	l.flush()
	l.sink = nil
	if len(l.pending) != 0 || bytes.Count(buf.Bytes(), []byte{10}) != 1 {
		t.Fatal("wanted one batch", buf.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	values := map[string]int64{}
	for key, v := range raw {
		switch key {
		case "time", "msg", "level":
		case "selected", "refused", "started", "uncertain", "paid", "landed", "walking", "adena", "boss", "gate", "normal", "dropped_total", "failures_total":
			values[key] = int64(v.(float64))
		default:
			t.Fatal("unexpected data", key)
		}
	}
	return values
}

func TestBartzTravelLogScope(t *testing.T) {
	for _, kind := range []string{"on", "off", "world", "route", "travel", "raid", "qa", "pilot", "local", "human", "guest", "already attempted", "free"} {
		t.Run(kind, func(t *testing.T) {
			w, b, _, seat := routeHunters(t)
			now := time.Now()
			t.Setenv("L2SOLO_BARTZ_RAID_ROUTE", "1")
			t.Setenv("L2SOLO_BARTZ_TRAVEL_LOG", "1")
			offer := w.raidRoute(seat, []*npc{b.boss}, now)
			if offer == nil || len(w.travelLog.pending) > 0 {
				t.Fatal("selection")
			}
			m := seat.raid.medic
			switch kind {
			case "off":
				t.Setenv("L2SOLO_BARTZ_TRAVEL_LOG", "")
			case "world":
				w.g.server.ID = 2
			case "route":
				t.Setenv("L2SOLO_BARTZ_RAID_ROUTE", "")
			case "travel":
				t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "")
			case "raid":
				t.Setenv("L2SOLO_BARTZ_RAID", "")
			case "qa":
				w.qa = true
			case "pilot":
				m.qaPilot = true
			case "local":
				m.localMapBot = true
			case "human":
				m.worldBot = false
			case "guest":
				m.actor.party.Store(&partyRoster{})
			case "already attempted":
				seat.party.raid.routeBoss = b.boss
			case "free":
				offer.dest.Fee = 0
			}
			// No database. The selected trip is refused before the first payment.
			if err := w.takeRaidRoute(offer, now); err != nil {
				t.Fatal(err)
			}
			if kind != "on" {
				if len(w.travelLog.pending) != 0 {
					t.Fatal("outside scope")
				}
				return
			}
			if len(w.travelLog.pending) != 1 || w.travelLog.pending[0].at != now {
				t.Fatal("missing journey")
			}
			out := flushTravelSummary(t, &w.travelLog)
			if out["refused"] != 1 || out["started"] != 0 || out["paid"] != 0 || out["gate"] != 30001 {
				t.Fatal(out)
			}
		})
	}
}

type rejectedTravelSummary struct{ slog.Handler }

func (rejectedTravelSummary) Handle(context.Context, slog.Record) error {
	return errors.New("unavailable")
}

func TestBartzTravelLogBatch(t *testing.T) {
	var l bartzTravelLog
	j := raidJourney{at: time.Now(), boss: 20, gate: 40, index: 2, started: true, paid: [3]int32{500, 1000}, landed: 1}
	l.append(j)
	l.append(raidJourney{at: j.at, boss: 21, started: true, uncertain: true})
	out := flushTravelSummary(t, &l)
	if out["started"] != 2 || out["paid"] != 2 || out["landed"] != 1 || out["walking"] != 0 || out["uncertain"] != 1 || out["adena"] != 1500 {
		t.Fatal(out)
	}
	if _, ok := out["boss"]; ok {
		t.Fatal("mixed batch reported one boss")
	}
	for range travelLogLimit + 2 {
		l.append(j)
	}
	if len(l.pending) != travelLogLimit || l.dropped != 2 {
		t.Fatal("queue overflow")
	}
	l.sink = rejectedTravelSummary{slog.NewJSONHandler(&bytes.Buffer{}, nil)}
	l.flush()
	l.flush()
	if l.failures != 1 || len(l.pending) != 0 {
		t.Fatal("failed batch retried")
	}
	l.append(j)
	out = flushTravelSummary(t, &l)
	if out["failures_total"] != 1 || out["dropped_total"] != 2 || out["normal"] != 2 {
		t.Fatal(out)
	}
}
