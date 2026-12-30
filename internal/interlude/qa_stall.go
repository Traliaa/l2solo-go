package interlude

import "time"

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
	if attempt < 1 || attempt >= qaLimit || w.last != now || w.since.IsZero() || now.Sub(w.since) < time.Minute {
		return false
	}
	if focus == 0 && !w.empty.IsZero() && now.Sub(w.empty) >= time.Minute {
		return true
	}
	return w.refusals >= 2 && (focus == 0 || focus == w.rejected)
}
