// Package bartz models bot activity from Bartz-1000.
package bartz

import (
	"math/bits"
	"sync"
	"time"
)

// Bartz-1000/bots/DayPlan.java. The daily budget is in minutes.
var activityKinds = [...]struct {
	name            string
	low, high, skip int
}{
	{"intensive", 600, 960, 2},
	{"active", 300, 540, 6},
	{"regular", 120, 300, 12},
	{"casual", 25, 100, 26},
	{"merchant", 300, 600, 7},
}

// Kind maps a zero-based rank in a population of 1000 to an activity profile.
func Kind(rank int) int {
	switch {
	case rank < 150:
		return 0
	case rank < 450:
		return 1
	case rank < 800:
		return 2
	case rank < 950:
		return 3
	default:
		return 4
	}
}

func KindName(kind int) string {
	if kind < 0 || kind >= len(activityKinds) {
		return ""
	}
	return activityKinds[kind].name
}

// Minute uses the local calendar fields like LocalDateTime, including on DST days.
func Minute(now time.Time) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, now.Hour(), now.Minute(), 0, 0, time.UTC).Unix() / 60
}

const goldenGamma uint64 = 0x9e3779b97f4a7c15

// Match java.util.SplittableRandom.nextInt(bound) for positive Java int bounds.
type splitRandom uint64

func (r *splitRandom) nextInt(bound int) int {
	for {
		*r += splitRandom(goldenGamma)
		z := uint64(*r)
		z = (z ^ (z >> 33)) * 0x62a9d9ed799705f5
		z = (z ^ (z >> 28)) * 0xcb24d0a5c88c35b3
		if bound&(bound-1) == 0 {
			return int(z>>32) & (bound - 1)
		}
		u := int(z >> 33)
		v := u % bound
		if u-v <= (1<<31)-bound {
			return v
		}
	}
}

type sessionWindow struct{ from, until int64 }

// DayPlan caches up to four sessions each for today and yesterday.
type DayPlan struct {
	seed         uint64
	kind, anchor int
	mu           sync.Mutex
	day          int64
	slots        [8]sessionWindow
	count        int
}

// NewDayPlan returns nil for an unknown activity kind.
func NewDayPlan(world int64, index, kind int) *DayPlan {
	if KindName(kind) == "" {
		return nil
	}
	seed := uint64(world) + goldenGamma*uint64(int32(index)+1)
	r := splitRandom(seed)
	anchor := 100
	switch shift := r.nextInt(100); {
	case shift < 55:
		anchor = 1200
	case shift < 76:
		anchor = 860
	case shift < 90:
		anchor = 530
	}
	return &DayPlan{seed: seed, kind: kind, anchor: anchor + r.nextInt(271) - 135, day: -1 << 63}
}

func (p *DayPlan) build(day int64) {
	r := splitRandom(p.seed ^ bits.RotateLeft64(uint64(day)*0xd1342543de82ef95, 17))
	profile := activityKinds[p.kind]
	if r.nextInt(100) < profile.skip {
		return
	}
	total := profile.low + r.nextInt(profile.high-profile.low+1)
	n := 2
	switch {
	case p.kind == 0:
		n = 4
	case p.kind == 3:
		n = 1
	case total >= 300:
		n = 3
	}
	gap := 12 + r.nextInt(34)
	start := p.anchor + r.nextInt(87) - 43 - (total+gap*(n-1))/2
	t := day*1440 + int64((start+1440)%1440)
	for ; n > 0; n-- {
		length := total
		if n > 1 {
			length = total/n + r.nextInt(29) - 14
		}
		p.slots[p.count] = sessionWindow{t, t + int64(length)}
		p.count++
		total -= length
		t += int64(length + gap)
	}
}

// Due reports whether a session includes the given local minute.
func (p *DayPlan) Due(minute int64) bool {
	day := minute / 1440
	if minute%1440 < 0 {
		day--
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if day != p.day {
		p.day, p.count = day, 0
		p.build(day - 1)
		p.build(day)
	}
	for _, w := range p.slots[:p.count] {
		if w.from <= minute && minute < w.until {
			return true
		}
	}
	return false
}
