package interlude

import (
	"testing"
	"time"
)

func TestQAPursuitEvidence(t *testing.T) {
	start := time.Unix(1, 0)
	for _, tc := range []struct {
		name   string
		change func(*qaPursuit, time.Time)
		want   bool
	}{
		{"oscillation", func(w *qaPursuit, at time.Time) { w.sample(at, 71, 850) }, true},
		{"approach", func(w *qaPursuit, at time.Time) { w.sample(at, 71, 684) }, false},
		{"another object", func(w *qaPursuit, at time.Time) { w.sample(at, 72, 845) }, false},
		{"interruption", func(w *qaPursuit, at time.Time) { w.sample(at, 0, 0) }, false},
		{"gap", func(*qaPursuit, time.Time) {}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w qaPursuit
			for i := 0; i <= 60; i++ {
				at := start.Add(time.Duration(i) * time.Second)
				if i >= 30 && i <= 32 {
					tc.change(&w, at)
				} else {
					w.sample(at, 71, 845)
				}
				if w.confirmed(at, 71, 1) != (tc.want && i == 60) || w.confirmed(at, 71, 0) ||
					w.confirmed(at, 71, qaLimit) || w.confirmed(at, 72, 1) || w.confirmed(at.Add(time.Second), 71, 1) {
					t.Fatal(i, w)
				}
			}
		})
	}
}

func TestQARescanEvidence(t *testing.T) {
	start := time.Unix(1, 0)
	for _, tc := range []struct {
		name          string
		focus, second int32
		busy, gap     bool
		want          bool
	}{
		{"empty", 0, 0, false, false, true},
		{"one refusal", 71, 0, false, false, false},
		{"repeated refusal", 71, 71, false, false, true},
		{"different target", 72, 71, false, false, false},
		{"busy", 71, 71, true, false, false},
		{"tick gap", 71, 71, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w qaStall
			for i := 0; i <= 60; i++ {
				if tc.gap && i > 10 && i < 20 {
					continue
				}
				now := start.Add(time.Duration(i) * time.Second)
				var rejected int32
				if i == 5 && tc.focus != 0 {
					rejected = 71
				}
				if i == 55 {
					rejected = tc.second
				}
				w.sample(now, !tc.busy || i != 40, tc.focus, rejected)
				if w.confirmed(now, tc.focus, 1) != (tc.want && i == 60) {
					t.Fatal(i, w)
				}
				if w.confirmed(now, tc.focus, 0) || w.confirmed(now, tc.focus, qaLimit) {
					t.Fatal("outside budget")
				}
			}
		})
	}
}
