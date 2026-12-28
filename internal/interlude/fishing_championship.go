// Adapted from 0.1.27 FishingChampionshipManager, Fisherman and RequestExFishRanking.
// One locked row covers the five current records, five winners and the minute snapshot.
package interlude

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/storage"
)

var championshipPrizes = [5]int32{800000, 500000, 300000, 200000, 100000}

type fishingRecord struct {
	Name    string
	Length  float64
	Claimed bool
}
type fishingContest struct {
	End                        time.Time
	Current, Winners, Snapshot []fishingRecord
	Refresh                    time.Time
}

func (f *fishingData) loadContest(dir string) error {
	f.pages = map[string]string{}
	f.contest = true
	if value, ok := os.LookupEnv("CT0_FISH_CHAMPIONSHIP"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("CT0_FISH_CHAMPIONSHIP: %w", err)
		}
		f.contest = enabled
	}
	for _, name := range []string{"fish_event001", "fish_event002", "fish_event003", "fish_event_reward001", "no_fish_event001", "no_fish_event_reward001"} {
		if !f.contest && name != "no_fish_event001" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, "html/fisherman/championship", name+".htm"))
		if err != nil {
			return err
		}
		if len(raw) == 0 || len(raw) > 7500 {
			return fmt.Errorf("invalid fishing page %s", name)
		}
		f.pages[name] = string(raw)
	}
	return nil
}

func fishLength(lure int32, draw func(int) int) float64 {
	v := float64(60+draw(30)) + float64(draw(1001))/1000
	if lure >= 8484 && lure <= 8486 {
		v += float64(draw(3001)) / 1000
	}
	return v
}
func fishNumber(n float64) string {
	v := strconv.FormatFloat(n, 'f', -1, 64)
	if !strings.Contains(v, ".") {
		v += ".0"
	}
	return v
}
func sortFish(rows []fishingRecord) {
	slices.SortStableFunc(rows, func(a, b fishingRecord) int { return cmp.Compare(b.Length, a.Length) })
}
func (c *fishingContest) record(name string, length float64) bool {
	low := 0
	for i, r := range c.Current {
		if strings.EqualFold(name, r.Name) {
			if length <= r.Length {
				return false
			}
			c.Current[i].Length = length
			return true
		}
		if r.Length < c.Current[low].Length {
			low = i
		}
	}
	if len(c.Current) >= 5 {
		if length <= c.Current[low].Length {
			return false
		}
		c.Current = slices.Delete(c.Current, low, low+1)
	}
	c.Current = append(c.Current, fishingRecord{Name: name, Length: length})
	return true
}

// Calendar.add(DAY_OF_MONTH,6) then DAY_OF_WEEK=3 in the verified
// Monday-first calendar. Java retains the millisecond part of the deadline.
func nextContestEnd(base time.Time) time.Time {
	days := (int(time.Tuesday) - int(base.Weekday()) + 7) % 7
	if days == 0 {
		days = 7
	}
	ms := base.Nanosecond() / 1_000_000
	return time.Date(base.Year(), base.Month(), base.Day()+days, 19, 0, 0, ms*1_000_000, base.Location())
}

func (c *fishingContest) finish(base time.Time) {
	c.Winners = c.Current
	sortFish(c.Winners)
	c.Current = nil
	c.Snapshot = nil
	c.Refresh = time.Time{}
	c.End = nextContestEnd(base)
}

func (c *fishingContest) advance(now time.Time) {
	if c.End.IsZero() {
		c.finish(now)
		return
	}
	// A live timer is anchored to the previous scheduled deadline, not
	// when the process got CPU time. Convert the stored offset back to local
	// calendar time before crossing a daylight-saving boundary.
	for !now.Before(c.End) {
		c.finish(c.End.In(now.Location()))
	}
}

func (c *fishingContest) restore(now time.Time) {
	c.Snapshot = nil
	c.Refresh = time.Time{}
	if !now.Before(c.End) {
		// The Java constructor completes exactly one overdue event on startup.
		c.finish(now)
	}
}

func updateContest(ctx context.Context, q *storage.Queries, now time.Time, apply func(*fishingContest) error) error {
	return editContest(ctx, q, func(c *fishingContest) error {
		c.advance(now)
		return apply(c)
	})
}

func editContest(ctx context.Context, q *storage.Queries, apply func(*fishingContest) error) error {
	raw, err := q.LockFishingChampionship(ctx)
	if err != nil {
		return err
	}
	var c fishingContest
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if len(c.Current) > 5 || len(c.Winners) > 5 || len(c.Snapshot) > 5 {
		return fmt.Errorf("invalid fishing standings")
	}
	before, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err = apply(&c); err != nil {
		return err
	}
	raw, err = json.Marshal(&c)
	if err != nil {
		return err
	}
	if bytes.Equal(before, raw) {
		return nil
	}
	return q.SaveFishingChampionship(ctx, raw)
}

func (g *Game) syncContest(parent context.Context, startup bool) (time.Time, error) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var end time.Time
	err = editContest(ctx, g.q.WithTx(tx), func(c *fishingContest) error {
		now := time.Now()
		if startup {
			c.restore(now)
		} else {
			c.advance(now)
		}
		end = c.End
		return nil
	})
	if err != nil {
		return time.Time{}, err
	}
	return end, tx.Commit()
}

func (g *Game) startContest(parent context.Context) error {
	end, err := g.syncContest(parent, true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	g.stopContest = func() { cancel(); <-done }
	go func() {
		defer close(done)
		timer := time.NewTimer(time.Until(end))
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				next, err := g.syncContest(ctx, false)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					slog.Warn("fishing championship rollover failed, retrying")
					timer.Reset(5 * time.Second)
					continue
				}
				slog.Info("fishing championship scheduled", "next_end", next)
				timer.Reset(time.Until(next))
			}
		}
	}()
	return nil
}

func (c *fishingContest) render(page string, rows []fishingRecord, now time.Time) string {
	var table strings.Builder
	for i, tag := range []string{"First", "Two", "Three", "Four", "Five"} {
		name, size := "None", "0"
		if i < len(rows) {
			name = html.EscapeString(rows[i].Name)
			size = fishNumber(rows[i].Length)
		}
		fmt.Fprintf(&table, "<tr><td width=70 align=center>%d</td><td width=110 align=center>%s</td><td width=80 align=center>%s</td></tr>", i+1, name, size)
		page = strings.ReplaceAll(page, "%prize"+tag+"%", strconv.Itoa(int(championshipPrizes[i])))
	}
	return strings.NewReplacer("%TABLE%", table.String(), "%refresh%", strconv.Itoa(int(c.End.Sub(now)/time.Minute)), "%prizeItem%", "Adena").Replace(page)
}

func (s *play) fishingBoard(n *npc, claim bool, now time.Time) error {
	f := s.anglingData()
	if f == nil {
		return s.send(packet{37})
	}
	if !f.contest {
		if n == nil {
			return nil
		}
		return s.showPage(n, f.pages["no_fish_event001"])
	}
	var page string
	paid := false
	// Opening the scoreboard must not reload the character inventory.
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	err = updateContest(ctx, q, now, func(c *fishingContest) error {
		switch {
		case n == nil:
			if !now.Before(c.Refresh) {
				sortFish(c.Current)
				c.Snapshot = slices.Clone(c.Current)
				c.Refresh = now.Add(time.Minute)
				page = f.pages["fish_event003"]
			} else {
				page = c.render(f.pages["fish_event002"], c.Snapshot, now)
			}
		case claim:
			page = f.pages["no_fish_event_reward001"]
			for i, r := range c.Winners {
				if r.Name == s.selected.Name && !r.Claimed {
					if err := s.give(ctx, q, 57, championshipPrizes[i]); err != nil {
						return err
					}
					c.Winners[i].Claimed = true
					paid = true
					page = f.pages["fish_event_reward001"]
					break
				}
			}
		default:
			page = c.render(f.pages["fish_event001"], c.Winners, now)
		}
		return nil
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if n == nil {
		return s.send(packet{15}.ints(0).text(page).ints(0))
	}
	if paid {
		if err = s.loadBags(ctx); err != nil {
			return err
		}
		if err := s.send(s.bag().list(0), s.info()); err != nil {
			return err
		}
	}
	return s.showPage(n, page)
}
