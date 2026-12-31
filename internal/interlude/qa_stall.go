package interlude

import "time"

// Movement during a pursuit is expected. Measure improvement toward the
// same object separately from idle scans and refusals.
type qaPursuit struct {
	target      int32
	best        float64
	since, last time.Time
}

func (w *qaPursuit) sample(now time.Time, target int32, distance float64) {
	if target == 0 {
		*w = qaPursuit{}
		return
	}
	if target != w.target || now.Before(w.last) || now.Sub(w.last) > 2*time.Second || distance+40 < w.best {
		*w = qaPursuit{target: target, best: distance, since: now}
	}
	w.last = now
}

func (w qaPursuit) confirmed(now time.Time, target int32, attempt int) bool {
	return target != 0 && target == w.target && now.Equal(w.last) && now.Sub(w.since) >= time.Minute &&
		attempt > 0 && attempt < qaLimit
}

// A long tick gap, any accepted action or a displacement breaks the evidence
// chain. Only the normal no_progress deadline may trigger a new selection.
type qaStall struct {
	since, last, empty time.Time
	rejected           int32
	refusals           int
}

func (w *qaStall) sample(now time.Time, idle bool, focus, rejected int32) {
	if !idle || now.Sub(w.last) > 2*time.Second || now.Before(w.last) {
		*w = qaStall{}
	}
	if !idle {
		return
	}
	if w.since.IsZero() {
		w.since = now
	}
	w.last = now
	if focus != 0 {
		w.empty = time.Time{}
	} else if w.empty.IsZero() {
		w.empty = now
	}
	if rejected != 0 {
		if w.rejected != rejected {
			w.rejected, w.refusals = rejected, 0
		}
		w.refusals++
	}
}

func (w qaStall) confirmed(now time.Time, focus int32, attempt int) bool {
	if attempt < 1 || attempt >= qaLimit || !w.last.Equal(now) || w.since.IsZero() || now.Sub(w.since) < time.Minute {
		return false
	}
	if focus == 0 && !w.empty.IsZero() && now.Sub(w.empty) >= time.Minute {
		return true
	}
	return w.refusals >= 2 && (focus == 0 || focus == w.rejected)
}
