package bartz

import (
	_ "embed"
	"fmt"
	"strings"
	"time"
)

//go:embed roster.txt
var roster string

// Scheduler is owned by a single world loop. Indices always refer to the
// original roster, including when the login queue is reshuffled.
type Scheduler struct {
	mode     Mode
	profiles []Profile
	plans    []*DayPlan
	order    []int
	due      []bool
	states   []State
	minute   int64
	started  bool
	sessions Sessions
}

func NewScheduler(mode Mode, worldSeed, arrivalSeed int64) (*Scheduler, error) {
	if mode.Limit < 1 || mode.Limit > RosterSize || mode.Fixed && mode.Scheduled {
		return nil, fmt.Errorf("require 1..%d bots and at most one of fixed and scheduled", RosterSize)
	}
	profiles, err := LoadPopulation(strings.NewReader(roster), worldSeed, mode.Limit, mode.Fixed)
	if err != nil {
		return nil, err
	}
	s := &Scheduler{
		mode: mode, profiles: profiles, order: ArrivalOrder(mode.Limit, mode.Fixed, arrivalSeed),
		due: make([]bool, mode.Limit), states: make([]State, mode.Limit),
	}
	for i, p := range profiles {
		s.plans = append(s.plans, NewDayPlan(worldSeed, i, p.Kind))
	}
	return s, nil
}

type Snapshot struct {
	State
	Circle, Willingness int
}

func (s *Scheduler) Profile(i int) Profile { return s.profiles[i] }

// Step proposes transitions only. The caller supplies authoritative state
// each pass, even after a failed or deferred departure.
func (s *Scheduler) Step(now time.Time, memoryRatio float64, world []Snapshot) (Changes, error) {
	if len(world) != s.mode.Limit {
		return Changes{}, fmt.Errorf("expected %d Bartz slots, got %d", s.mode.Limit, len(world))
	}
	minute := Minute(now)
	for i, v := range world {
		s.states[i] = v.State
		if !s.started || minute != s.minute {
			p := s.plans[i]
			s.due[i] = s.mode.Fixed || p.Due(minute) || p.Rally(minute, v.Circle, v.Willingness)
		}
	}
	s.started, s.minute = true, minute
	return s.sessions.Step(s.mode, minute, memoryRatio, s.order, s.due, s.states), nil
}

func (s *Scheduler) Failed(i int, now time.Time) { s.sessions.Failed(i, Minute(now)) }
func (s *Scheduler) Winding(i int) bool          { return s.sessions.Winding(i) }
func (s *Scheduler) Delay(i, tick int, state State) bool {
	p := s.profiles[i]
	return p.Duty == "WANDER" && s.mode.Delay(i, tick, p.Kind, s.due[i], state)
}
