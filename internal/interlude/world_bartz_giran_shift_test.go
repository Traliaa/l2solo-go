package interlude

import (
	"testing"
	"time"
)

func TestBartzGiranShift(t *testing.T) {
	for _, tt := range []struct {
		name           string
		smith, high    bool
		duration, rest time.Duration
	}{
		{"ordinary min", false, false, 9 * time.Minute, 12 * time.Minute},
		{"ordinary max", false, true, 14 * time.Minute, 18 * time.Minute},
		{"merchant min", true, false, 14 * time.Minute, 12 * time.Minute},
		{"merchant max", true, true, 19 * time.Minute, 18 * time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, s, _ := stallWorld(t, 80)
			t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "1")
			t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
			if tt.smith {
				w.g.classes[57] = w.g.classes[0]
				s.selected.ClassID = 57
				s.learned = []skillDefinition{{ID: 172, DisplayLevel: 1}}
				s.botBook = []int32{99}
			}
			draws := 0
			s.pathDraw = func(n int) int {
				draws++
				if tt.high {
					return n - 1
				}
				return 0
			}
			pulse := func(at time.Time) {
				t.Helper()
				if err := w.market(at); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now()
			pulse(now)
			until := now.Add(tt.duration)
			a := w.giranStalls.after[s.actor.id]
			if s.store == nil || w.giranStalls.active[s] != until || a == nil || w.giranStalls.shifts[s] != s.store.requests {
				t.Fatal("opening", s.store, w.giranStalls.active[s].Sub(now))
			}
			first := s.store
			pulse(until.Add(-time.Millisecond))
			pulse(until)
			pulse(until.Add(time.Minute - time.Millisecond))
			if s.store != first || draws != 1 || w.giranStalls.active[s] != until || w.giranStalls.after[s.actor.id] != a {
				t.Fatal("deadline or book changed", draws)
			}
			end := until.Add(time.Minute)
			pulse(end)
			if s.store != nil || draws != 2 || a.result != giranExpired || len(w.giranStalls.active)+len(w.giranStalls.shifts) != 0 ||
				s.bazaar.reopen.Sub(end) != tt.rest {
				t.Fatal("hard cap or rest", draws, a, s.bazaar.reopen.Sub(end))
			}
			pulse(end.Add(tt.rest - time.Second))
			if s.store != nil {
				t.Fatal("early opening")
			}
			pulse(end.Add(tt.rest + 3*time.Second))
			if s.store == nil || s.store.requests == first.requests || draws != 3 {
				t.Fatal("new shift", s.store, draws)
			}
		})
	}
}

func TestBartzGiranShiftNoCustomer(t *testing.T) {
	w, s, b := stallWorld(t, 3)
	t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "1")
	b.selected.PosX = s.selected.PosX + 321
	b.publishPeer()
	now := time.Now()
	if err := w.market(now); err != nil || s.store == nil || s.store.mode != 3 {
		t.Fatal("bid", err)
	}
	until := w.giranStalls.active[s]
	w.peerTrade.pending = &peerTransfer{seller: b}
	if err := w.bartzStalls(until); err != nil || s.store != nil || s.count(1060) != 3 || s.count(57) != 50000 {
		t.Fatal("unwarranted extension", err)
	}
}

func TestBartzGiranShiftBusy(t *testing.T) {
	w, s, _ := stallWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "1")
	if err := w.market(time.Now()); err != nil || s.store == nil {
		t.Fatal(err)
	}
	until := w.giranStalls.active[s]
	// A buffered test inbox makes readiness deterministic. Production uses
	// a rendezvous channel and the same select/one-receipt path.
	v := *s.store
	v.requests = make(chan goodsRequest, 1)
	s.store = &v
	s.publishPeer()
	w.giranStalls.shifts[s] = v.requests
	reply := make(chan error, 1)
	v.requests <- goodsRequest{result: reply}
	w.peerTrade.pending = &peerTransfer{}
	if err := w.bartzStalls(until); err != nil || len(v.requests) != 1 {
		t.Fatal("lost waiting order", err)
	}
	w.peerTrade.pending = nil
	if err := w.bartzStalls(until.Add(time.Second)); err != nil || len(reply) != 1 || <-reply != errRefused || len(v.requests) != 0 {
		t.Fatal("unanswered or repeated order", err)
	}
	w.peerTrade.pending = &peerTransfer{seller: s}
	if err := w.bartzStalls(until.Add(time.Minute)); err != nil || s.store == nil {
		t.Fatal("interrupted settlement", err)
	}
	w.peerTrade.pending = nil
	v.requests <- goodsRequest{result: reply}
	if err := w.bartzStalls(until.Add(time.Minute)); err != nil || s.store != nil || len(reply) != 1 || <-reply != errRefused {
		t.Fatal("closed with blocked customer", err)
	}
}

func TestBartzGiranShiftExits(t *testing.T) {
	for _, mode := range []string{"disabled", "danger", "sellout"} {
		t.Run(mode, func(t *testing.T) {
			w, s, _ := stallWorld(t, 80)
			t.Setenv("L2SOLO_BARTZ_GIRAN_AFTER", "1")
			t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "1")
			if mode == "disabled" {
				t.Setenv("L2SOLO_BARTZ_GIRAN_SHIFT", "")
			}
			now := time.Now()
			if err := w.market(now); err != nil || s.store == nil {
				t.Fatal(err)
			}
			until := w.giranStalls.active[s]
			switch mode {
			case "disabled":
				if until.Sub(now) != 5*time.Minute || len(w.giranStalls.shifts) != 0 {
					t.Fatal("default deadline")
				}
				if err := w.market(until); err != nil || s.bazaar.reopen.Sub(until) != 2*time.Minute {
					t.Fatal("default cooldown", err)
				}
			case "danger":
				s.health = .5 * s.base().hp
				if err := w.market(until); err != nil || w.giranStalls.after[s.actor.id].result != giranInterrupted {
					t.Fatal("unsafe extension", err)
				}
			case "sellout":
				o := stallOrder{world: w, quote: s.store, goods: s.store.lines, result: make(chan error, 1)}
				if err := o.finish(s, peerReceipt{paid: true, seller: s.goodsSnapshot().bag()}, now); err != nil {
					t.Fatal(err)
				}
				if err := w.market(now.Add(time.Second)); err != nil || s.bazaar.reopen.Sub(now) != 30*time.Second {
					t.Fatal("sellout delay overwritten", err)
				}
			}
			if s.store != nil || len(w.giranStalls.shifts) != 0 {
				t.Fatal("stale shift")
			}
		})
	}
}
