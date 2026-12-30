package bartz

import "time"

// Mode mirrors Population.cap, bots.fixed and bots.scheduled. The 1000-bot
// preset uses the day plan for decision frequency instead of logging out.
type Mode struct {
	Limit            int
	Fixed, Scheduled bool
	fullRoster       bool // Full preset selected before chronicle filtering.
}

func (m Mode) Full() bool { return (m.Limit == RosterSize || m.fullRoster) && !m.Fixed && !m.Scheduled }

// Batch is the number of admissions per pass. Use zero for unknown memory use.
func (m Mode) Batch(memoryRatio float64) int {
	switch {
	case !m.Full():
		return 8
	case memoryRatio > .92:
		return 1
	case memoryRatio > .78:
		return 4
	default:
		return 12
	}
}

// State describes one bot at the start of a pass. HP is a fraction.
type State struct {
	Online, Party, Dead, Combat, Casting, Attacking, Threatened          bool
	Raid, Bazaar, Expedition, ClanQuest, Front, HuntWaiting, HuntPending bool
	Client, Hidden, Teleporting, Instance, Duel, Olympiad                bool
	Transaction, Request, Craft, Store, CommandChannel, PartyInvite      bool
	Traveling, AwayFromTown                                              bool
	HP                                                                   float64
}

// Delay applies only to WANDER decisions, after supplies and field defense.
func (m Mode) Delay(index, tick, kind int, due bool, s State) bool {
	if !s.Online || s.Party || s.Dead || s.Combat || s.Casting || s.Attacking ||
		s.Raid || s.Bazaar || s.Expedition || s.ClanQuest || s.Front || s.HuntWaiting || s.HuntPending {
		return false
	}
	if !m.Full() {
		return (tick+index)%2 == 0
	}
	if s.HP < .90 || s.Threatened {
		return false
	}
	period := 4
	if due {
		if kind == 0 {
			return false
		}
		period = 2
	} else if kind >= 0 && kind < 4 {
		period = [...]int{2, 3, 5, 8}[kind]
	}
	return (tick+index)%period != 0
}

// Rally matches Rhythm.rally, including the Java short-circuit draw order.
func (p *DayPlan) Rally(minute int64, circle, willingness int) bool {
	if circle == 0 {
		return false
	}
	day := minute / 1440
	if minute%1440 < 0 {
		day--
	}
	r := splitRandom(p.seed + uint64(day)*31)
	if r.nextInt(100) >= min(87, willingness+18) {
		return false
	}
	start := 1140 + (circle%7+7)%7*15
	elapsed := int(minute-day*1440) - start
	return elapsed >= r.nextInt(21) && elapsed < 65+r.nextInt(36)
}

func (s State) protected() bool {
	return !s.Online || s.Client || s.Hidden || s.Teleporting || s.Dead || s.Instance ||
		s.Front || s.Expedition || s.ClanQuest || s.Duel || s.Olympiad || s.Transaction ||
		s.Request || s.Craft || s.Casting || s.Store || s.Party && (s.CommandChannel || s.PartyInvite)
}

// Changes proposes actions by roster index. The world owner must recheck
// safety, persist and execute each departure, then refresh State for Step.
type Changes struct {
	Expected                                int
	Login, LeaveParty, ReturnToTown, Logout []int
}

// Sessions belongs to one fixed roster and its single scheduler.
type Sessions struct {
	mode    Mode
	cursor  int
	retry   map[int]int64
	leaving map[int]bool
}

// Failed postpones a failed scheduled login for three local minutes.
func (s *Sessions) Failed(index int, minute int64) {
	if s.retry == nil {
		s.retry = make(map[int]int64)
	}
	s.retry[index] = minute + 3
}

func (s *Sessions) Winding(index int) bool { return s.leaving[index] }

// Step implements SoloBots.loadBots/pulse and Rhythm.tick. Arrival must be
// a stable permutation; due includes both DayPlan.Due and any rally.
func (s *Sessions) Step(m Mode, minute int64, memoryRatio float64, arrival []int, due []bool, states []State) Changes {
	var c Changes
	n := m.Limit
	if n <= 0 || n > 1000 || len(arrival) != n || len(states) != n || len(due) != n {
		return c
	}
	if s.mode.Limit != 0 && s.mode != m {
		*s = Sessions{}
	}
	s.mode = m
	batch := m.Batch(memoryRatio)
	if m.Fixed {
		c.Expected = n
		if s.cursor == 0 {
			batch = 100
		}
		end := min(n, s.cursor+batch)
		c.Login = append(c.Login, arrival[s.cursor:end]...)
		s.cursor = end
		return c
	}
	if s.leaving == nil {
		s.leaving = make(map[int]bool)
	}
	for i, st := range states {
		if st.Online {
			delete(s.retry, i)
		}
		if m.Full() || due[i] {
			c.Expected++
			delete(s.leaving, i)
			continue
		}
		if !st.Online {
			delete(s.leaving, i)
			continue
		}
		if len(c.Logout) >= batch {
			continue
		}
		if st.Bazaar || st.Store {
			s.leaving[i] = true
			continue
		}
		if st.protected() {
			continue
		}
		s.leaving[i] = true
		switch {
		case st.Combat || st.Attacking || st.Threatened:
			continue
		case st.Party:
			c.LeaveParty = append(c.LeaveParty, i)
		case st.Traveling:
			continue
		case st.AwayFromTown:
			c.ReturnToTown = append(c.ReturnToTown, i)
		default:
			c.Logout = append(c.Logout, i)
		}
	}
	for scanned := 0; scanned < n && len(c.Login) < batch; scanned++ {
		i := arrival[s.cursor]
		s.cursor = (s.cursor + 1) % n
		if i < 0 || i >= n || !m.Full() && !due[i] || states[i].Online {
			continue
		}
		if until, ok := s.retry[i]; ok && until > minute {
			continue
		}
		c.Login = append(c.Login, i)
	}
	return c
}

// Pacer implements BotPace without starting an additional goroutine.
type Pacer struct {
	start  time.Time
	cpu    time.Duration
	period int64
}

// Wait takes cumulative process CPU time (-1 if unavailable) and wall time
// at the end of the current pass. Disk waits do not count as CPU load.
func (p *Pacer) Wait(m Mode, took time.Duration, now time.Time, cpu time.Duration, cores int) time.Duration {
	period := int64(2000)
	if m.Full() {
		if p.period == 0 {
			p.period = 3500
		}
		elapsed := now.Sub(p.start)
		if p.start.IsZero() || elapsed >= 10*time.Second {
			if !p.start.IsZero() && p.cpu >= 0 && cpu >= p.cpu && cores > 0 {
				pct := 100 * float64(cpu-p.cpu) / float64(elapsed) / float64(cores)
				switch {
				case pct > 5.1:
					p.period = min(4600, p.period+int64(min(500, 150+(pct-5.1)*240)))
				case pct < 4.6:
					p.period = max(2000, p.period-int64(min(300, 100+(4.6-pct)*180)))
				}
			}
			p.start, p.cpu = now, cpu
		}
		period = p.period
	}
	return time.Duration(max(350, period-took.Milliseconds())) * time.Millisecond
}

// NextWake follows BotPace.later. Pulse spells first, then wait for either
// an inbox poll (poll=true, repeat with remaining time) or the full pass.
func NextWake(left time.Duration, spellsActive bool) (wait time.Duration, poll bool) {
	if left <= 240*time.Millisecond {
		return max(0, left), false
	}
	if spellsActive {
		return 185 * time.Millisecond, true
	}
	return min(350*time.Millisecond, left.Truncate(time.Millisecond)), true
}
