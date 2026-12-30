package interlude

import (
	"runtime/metrics"

	"l2solo/internal/bots/bartz"
)

// The provisioned identities form a contiguous prefix. Only the admission
// budget changes. In particular, never shuffle slots or defer a reduction.
func admissionTarget(count, target int, enabled bool, pressure func() float64) int {
	if !enabled || target > bartz.RosterSize || count >= target {
		return min(target, count+18)
	}
	mode := bartz.Mode{Limit: target}
	ratio := 0.0
	if mode.Full() {
		ratio = pressure()
	}
	return min(target, count+mode.Batch(ratio))
}

// Use the runtime's soft memory limit and its accounting of physical Go
// memory. With no configured limit the ratio is effectively zero.
func memoryPressure() float64 {
	samples := []metrics.Sample{
		{Name: "/gc/gomemlimit:bytes"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(samples)
	limit, total, released := samples[0].Value.Uint64(), samples[1].Value.Uint64(), samples[2].Value.Uint64()
	if limit == 0 {
		return 1
	}
	return float64(total-min(total, released)) / float64(limit)
}
