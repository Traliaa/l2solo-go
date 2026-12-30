package bartz

import (
	"testing"
	"time"
)

func TestBartzRosterSchedule(t *testing.T) {
	s, err := NewScheduler(Mode{Limit: 1000, Scheduled: true}, -333, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{488, 620, 380, 638, 434, 519, 367, 392, 501, 863} {
		if s.Profile(i).Kind != 4 {
			t.Fatalf("merchant slot %d", i)
		}
	}
	now := time.Date(2026, 12, 30, 23, 58, 0, 0, time.UTC)
	world := make([]Snapshot, 1000)
	if _, err = s.Step(now, 0, world[:999]); err == nil {
		t.Fatal("short snapshot accepted")
	}
	online := 0
	departures := 0
	for tick := range 1800 {
		c, err := s.Step(now, 0, world)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range c.Login {
			if world[i].Online || !s.due[i] {
				t.Fatalf("invalid admission %d", i)
			}
			world[i].State = State{Online: true, HP: 1}
			online++
		}
		for _, i := range c.Logout {
			if !world[i].Online || s.due[i] {
				t.Fatalf("invalid departure %d", i)
			}
			world[i] = Snapshot{}
			online--
			departures++
		}
		if tick > 125 && online != c.Expected {
			t.Fatalf("tick %d online %d want %d", tick, online, c.Expected)
		}
		now = now.Add(2 * time.Second)
	}
	if departures == 0 {
		t.Fatal("no departures")
	}
}
