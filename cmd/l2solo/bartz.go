package main

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"l2solo/internal/bots/bartz"
)

func bartzCommand() *cobra.Command {
	var mode bartz.Mode
	var seed, queue int64
	var start string
	var minutes int
	c := &cobra.Command{Use: "bartz", Short: "Simulate HF5 bot sessions offline (CSV)", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		now := time.Now().Truncate(time.Minute)
		if start != "" {
			t, err := time.Parse(time.RFC3339, start)
			if err != nil {
				return err
			}
			now = t.Truncate(time.Minute)
		}
		if minutes < 1 || minutes > 10080 {
			return fmt.Errorf("minutes must be in 1..10080")
		}
		s, err := bartz.NewScheduler(mode, seed, queue)
		if err != nil {
			return err
		}
		w := cmd.OutOrStdout()
		if _, err = fmt.Fprintln(w, "minute,expected,online,login,logout,solo_decisions"); err != nil {
			return err
		}
		world := make([]bartz.Snapshot, mode.Limit)
		var pace bartz.Pacer
		online, tick := 0, 0
		next := now
		for range minutes {
			end := now.Add(time.Minute)
			joined, left, decisions, expected := 0, 0, 0, 0
			for next.Before(end) {
				if err := cmd.Context().Err(); err != nil {
					return err
				}
				change, err := s.Step(next, 0, world)
				if err != nil {
					return err
				}
				expected = change.Expected
				for _, i := range change.Logout {
					world[i] = bartz.Snapshot{}
				}
				for _, i := range change.Login {
					world[i].State = bartz.State{Online: true, HP: 1}
				}
				joined += len(change.Login)
				left += len(change.Logout)
				for i, v := range world {
					if v.Online && s.Profile(i).Duty == "WANDER" && !s.Delay(i, tick, v.State) {
						decisions++
					}
				}
				tick++
				next = next.Add(pace.Wait(mode, 0, next, -1, 0))
			}
			online += joined - left
			if _, err = fmt.Fprintf(w, "%s,%d,%d,%d,%d,%d\n", now.Format(time.RFC3339), expected, online, joined, left, decisions); err != nil {
				return err
			}
			now = end
		}
		return nil
	}}
	f := c.Flags()
	f.IntVar(&mode.Limit, "limit", 1000, "population size")
	f.BoolVar(&mode.Scheduled, "scheduled", false, "use timed sessions even at 1000")
	f.BoolVar(&mode.Fixed, "fixed", false, "use fixed team assignments")
	f.Int64Var(&seed, "seed", 1, "persistent world seed")
	f.Int64Var(&queue, "queue", 2, "arrival shuffle seed")
	f.StringVar(&start, "start", "", "start time (RFC3339, defaults to local time)")
	f.IntVar(&minutes, "minutes", 10, "simulation length in minutes")
	return c
}
