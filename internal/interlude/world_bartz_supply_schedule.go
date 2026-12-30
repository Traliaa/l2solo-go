package interlude

import "time"

const (
	supplyScheduleFlag = "L2SOLO_BARTZ_SUPPLY_SCHEDULE"
	supplyBudget       = 650 * time.Millisecond
	supplyMaxDeferrals = 12
)

// SupplySchedule belongs to one world loop. Only the wait counters on
// individual work clocks survive across passes. Count eligible attempts,
// not empty pulses, disabled features or plans still on cooldown.
type bartzSupplySchedule struct {
	clock   func() time.Time
	spent   time.Duration
	overdue bool
}

func (s *bartzSupplySchedule) begin(c *bartzClanClock) bool {
	if s.spent >= supplyBudget {
		if c.deferred < supplyMaxDeferrals {
			c.deferred++
			return false
		}
		if s.overdue {
			return false
		}
		s.overdue = true
	}
	c.deferred = 0
	return true
}

// Called by defer after the complete scan, including any SQL and rollback.
// The budget is an admission threshold, never a transaction timeout.
func (s *bartzSupplySchedule) finish(start time.Time) {
	s.spent += max(0, s.clock().Sub(start))
}
