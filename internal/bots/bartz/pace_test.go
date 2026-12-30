package bartz

import (
	"slices"
	"testing"
	"time"
)

func TestOnlinePace(t *testing.T) {
	full := Mode{Limit: 1000}
	for ratio, want := range map[float64]int{.78: 12, .781: 4, .92: 4, .921: 1} {
		if got := full.Batch(ratio); got != want {
			t.Errorf("memory %v: got %d, want %d", ratio, got, want)
		}
	}
	solo := State{Online: true, HP: .90}
	for _, mode := range []Mode{{Limit: 999}, {Limit: 1000, Fixed: true}, {Limit: 1000, Scheduled: true}} {
		if mode.Full() || mode.Batch(1) != 8 || !mode.Delay(1, 1, 1, true, solo) || mode.Delay(1, 2, 1, true, solo) {
			t.Errorf("unexpected scheduled pace %+v", mode)
		}
	}
	for kind, period := range []int{2, 3, 5, 8, 4} {
		for tick := 0; tick < 40; tick++ {
			if full.Delay(3, tick, kind, false, solo) != ((3+tick)%period != 0) ||
				full.Delay(3, tick, kind, true, solo) != (kind != 0 && (3+tick)%2 != 0) {
				t.Fatalf("kind %d tick %d", kind, tick)
			}
		}
	}
	for _, st := range []State{{Party: true}, {Combat: true}, {Threatened: true}, {Casting: true}, {HuntPending: true}, {Expedition: true}} {
		st.Online, st.HP = true, 1
		if full.Delay(0, 1, 3, false, st) {
			t.Errorf("urgent delay %+v", st)
		}
	}
	solo.HP = .89
	if full.Delay(0, 1, 3, false, solo) {
		t.Error("delayed low health")
	}
}

func TestScheduledSessions(t *testing.T) {
	var s Sessions
	arrival := []int{4, 2, 0, 3, 1}
	due := []bool{false, true, true, false, true}
	states := []State{{Online: true, Combat: true}, {}, {}, {Online: true, Instance: true}, {}}
	step := func(minute int64) Changes { return s.Step(Mode{Limit: 5}, minute, 0, arrival, due, states) }
	c := step(100)
	if c.Expected != 3 || !slices.Equal(c.Login, []int{4, 2, 1}) || len(c.Logout) > 0 || !s.Winding(0) || s.Winding(3) {
		t.Fatalf("initial pass %+v", c)
	}
	states[4].Online, states[1].Online = true, true
	s.Failed(2, 100)
	states[0] = State{Online: true, Party: true, AwayFromTown: true}
	if c = step(102); len(c.Login) > 0 || !slices.Equal(c.LeaveParty, []int{0}) {
		t.Fatalf("party exit %+v", c)
	}
	states[0].Party = false
	if c = step(103); !slices.Equal(c.Login, []int{2}) || !slices.Equal(c.ReturnToTown, []int{0}) {
		t.Fatalf("retry %+v", c)
	}
	states[0].AwayFromTown = false
	if c = step(104); !slices.Equal(c.Logout, []int{0}) {
		t.Fatalf("logout %+v", c)
	}
	due[0] = true
	if c = step(105); len(c.Logout) > 0 || s.Winding(0) {
		t.Fatalf("renewal %+v", c)
	}
}

func TestSessionQueue(t *testing.T) {
	order := make([]int, 1000)
	for i := range order {
		order[i] = len(order) - 1 - i
	}
	states := make([]State, 1000)
	states[0].Online = true
	due := make([]bool, 1000)
	for _, fixed := range []bool{false, true} {
		var s Sessions
		mode := Mode{Limit: 1000, Fixed: fixed}
		first, next := 12, 1
		if fixed {
			first, next = 100, 8
		}
		a := s.Step(mode, 0, 0, order, due, states)
		b := s.Step(mode, 1, .95, order, due, states)
		if len(a.Logout) > 0 || a.Expected != 1000 || !slices.Equal(a.Login, order[:first]) || !slices.Equal(b.Login, order[first:first+next]) {
			t.Fatalf("fixed %v: %+v %+v", fixed, a, b)
		}
	}
}

func TestRallyWindow(t *testing.T) {
	p := NewDayPlan(44, 0, 0)
	count := 0
	for day := int64(-10); day < 10; day++ {
		start := day*1440 + 1155
		if p.Rally(start-1, 1, 88) || p.Rally(start+100, 1, 88) || p.Rally(start+30, 0, 88) {
			t.Fatal("rally outside window")
		}
		if p.Rally(start+30, 1, 88) {
			count++
		}
	}
	if count == 0 || count == 20 {
		t.Fatalf("unexpected attendance %d", count)
	}
}

func TestPacer(t *testing.T) {
	var p Pacer
	full := Mode{Limit: 1000}
	now := time.Unix(1, 0)
	for _, tc := range []struct{ sec, cpu, want int }{{0, 0, 3500}, {9, 2000, 3500}, {10, 2000, 4000}, {20, 2000, 3700}, {30, 3000, 3700}, {40, -1, 3700}} {
		got := p.Wait(full, 0, now.Add(time.Duration(tc.sec)*time.Second), time.Duration(tc.cpu)*time.Millisecond, 2)
		if got != time.Duration(tc.want)*time.Millisecond {
			t.Errorf("second %d: %v", tc.sec, got)
		}
	}
	if p.Wait(Mode{}, 3*time.Second, now, 0, 1) != 350*time.Millisecond {
		t.Fatal("minimum wait")
	}
	for _, tc := range []struct {
		left, want   int
		spells, poll bool
	}{{-1, 0, false, false}, {240, 240, true, false}, {241, 185, true, true}, {900, 350, false, true}} {
		got, poll := NextWake(time.Duration(tc.left)*time.Millisecond, tc.spells)
		if got != time.Duration(tc.want)*time.Millisecond || poll != tc.poll {
			t.Errorf("wake %+v: %v %v", tc, got, poll)
		}
	}
}
