package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"l2solo/internal/bots/bartz"
)

func bartzCommand() *cobra.Command {
	var mode bartz.Mode
	var seed, queue int64
	var start string
	var minutes int
	var hf5Reference, profiles bool
	c := &cobra.Command{Use: "bartz", Short: "Simulate Interlude bot sessions offline (CSV)", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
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
		newScheduler := bartz.NewInterludeScheduler
		if hf5Reference {
			newScheduler = bartz.NewScheduler
		}
		s, err := newScheduler(mode, seed, queue)
		if err != nil {
			return err
		}
		w := cmd.OutOrStdout()
		if profiles {
			return writeBartzProfiles(w, s)
		}
		if _, err = fmt.Fprintln(w, "minute,expected,online,login,logout,solo_decisions"); err != nil {
			return err
		}
		world := make([]bartz.Snapshot, s.Slots())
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
	f.IntVar(&mode.Limit, "limit", bartz.RosterSize, "source slots before filtering unsupported classes")
	f.BoolVar(&hf5Reference, "hf5-reference", false, "compare with the unfiltered HF5 roster offline")
	f.BoolVar(&profiles, "profiles", false, "list original slots and Interlude class targets instead of sessions")
	f.BoolVar(&mode.Scheduled, "scheduled", false, "use timed sessions even at 1000")
	f.BoolVar(&mode.Fixed, "fixed", false, "use fixed team assignments")
	f.Int64Var(&seed, "seed", 1, "persistent world seed")
	f.Int64Var(&queue, "queue", 2, "arrival shuffle seed")
	f.StringVar(&start, "start", "", "start time (RFC3339, defaults to local time)")
	f.IntVar(&minutes, "minutes", 10, "simulation length in minutes")
	return c
}

func writeBartzProfiles(out io.Writer, s *bartz.Scheduler) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"source_index", "name", "job", "interlude_class_id", "role", "activity", "duty"}); err != nil {
		return err
	}
	for i := range s.Slots() {
		p := s.Profile(i)
		class := ""
		if id, ok := p.InterludeClassID(); ok {
			class = strconv.Itoa(id)
		}
		if err := w.Write([]string{strconv.Itoa(p.Index), p.Name, p.Job, class, p.Role, bartz.KindName(p.Kind), p.Duty}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
