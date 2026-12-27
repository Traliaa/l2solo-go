package population

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"l2solo/internal/botconfig"
)

type snapshot struct {
	Cold []Cold
	Hot  []struct {
		Hot
		Age int64
	}
	Refuse   []int64
	attempts []string
	now      time.Time
}

func (w *snapshot) Near(p Player, r float64, n int) []Cold {
	var list []Cold
	for _, c := range w.Cold {
		if c.At.distance(p.At) <= r {
			list = append(list, c)
		}
	}
	slices.SortFunc(list, func(a, b Cold) int {
		return cmp.Or(cmp.Compare(a.At.distance(p.At), b.At.distance(p.At)), cmp.Compare(a.ID, b.ID))
	})
	return list[:min(n, len(list))]
}
func (w *snapshot) HotBots() []Hot {
	var bots []Hot
	for _, row := range w.Hot {
		h := row.Hot
		if row.Age > 0 {
			h.Since = w.now.Add(-time.Duration(row.Age) * time.Millisecond)
		}
		bots = append(bots, h)
	}
	return bots
}
func (w *snapshot) Activate(c Cold, _ Player, plan string) bool {
	w.attempts = append(w.attempts, fmt.Sprintf("hot:%d:%s", c.ID, plan))
	return !slices.Contains(w.Refuse, c.ID)
}
func (w *snapshot) Cool(h Hot) bool {
	w.attempts = append(w.attempts, fmt.Sprintf("cold:%d", h.ID))
	return !slices.Contains(w.Refuse, h.ID)
}

func TestOriginalScans(t *testing.T) {
	f, err := os.Open("testdata/scans.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	decoder := json.NewDecoder(f)
	for i := 0; ; i++ {
		var tc struct {
			snapshot
			Name         string
			Players      []int32
			Limit, Batch int
			Radius       float64
			Want         struct {
				Result
				Attempts []string
			}
		}
		err := decoder.Decode(&tc)
		if err == io.EOF {
			if i != 9 {
				t.Fatal("missing reference cases", i)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Run(tc.Name, func(t *testing.T) {
			tc.now = time.UnixMilli(1000000)
			p := FromProfile(botconfig.Defaults())
			p.MaxActivations = cmp.Or(tc.Limit, p.MaxActivations)
			p.CooldownBatch = cmp.Or(tc.Batch, p.CooldownBatch)
			p.Radius = cmp.Or(tc.Radius, p.Radius)
			var players []Player
			for i, x := range tc.Players {
				players = append(players, Player{int64(i + 1), Point{x, 0}})
			}
			got := new(Scanner).Scan(tc.now, p, players, &tc.snapshot)
			want := tc.Want
			if !slices.Equal(tc.attempts, want.Attempts) || !slices.Equal(got.Activated, want.Activated) ||
				!slices.Equal(got.Cooled, want.Cooled) || got.More != want.More || !maps.Equal(got.Held, want.Held) {
				t.Fatalf("got %+v calls %v, want %+v", got, tc.attempts, want)
			}
		})
	}
}

type solo struct {
	cold    Cold
	hot     *Hot
	now     time.Time
	reject  bool
	reenter func()
}

func (w *solo) Near(Player, float64, int) []Cold {
	if w.hot != nil {
		return nil
	}
	return []Cold{w.cold}
}
func (w *solo) HotBots() []Hot {
	if w.hot == nil {
		return nil
	}
	return []Hot{*w.hot}
}
func (w *solo) Activate(c Cold, _ Player, plan string) bool {
	if w.reenter != nil {
		w.reenter()
	}
	w.hot = &Hot{ID: c.ID, At: c.At, Since: w.now, Plan: plan}
	return true
}
func (w *solo) Cool(h Hot) bool {
	if w.reject {
		return false
	}
	w.cold.At = h.At
	w.hot = nil
	return true
}

func TestSoloRoundTrip(t *testing.T) {
	v := botconfig.Defaults()
	v["BotPopulation.activationRadius"] = "5000"
	v["BotPopulation.maxActivationsPerScan"] = "1"
	v["AI.enabled"] = "false"
	p := FromProfile(v)
	if p.MaxActivations != 1 || p.Radius != 5000 {
		t.Fatal(p)
	}
	w := &solo{cold: Cold{ID: 42, At: Point{3000, 4000}}, now: time.Unix(2000, 0)}
	players := []Player{{ID: 1}}
	var s Scanner
	tick := func() Result { return s.Scan(w.now, p, players, w) }
	w.reenter = func() {
		if !tick().Busy {
			t.Fatal("overlapping scan")
		}
	}
	if !slices.Equal(tick().Activated, []int64{42}) {
		t.Fatal("activation")
	}
	players = nil
	w.now = w.now.Add(120*time.Second - time.Millisecond)
	if len(tick().Cooled) != 0 {
		t.Fatal("early cooldown")
	}
	w.now = w.now.Add(time.Millisecond)
	w.reject = true
	if len(tick().Cooled) != 0 || w.hot == nil {
		t.Fatal("lost actor after rejected handoff")
	}
	w.reject = false
	if !slices.Equal(tick().Cooled, []int64{42}) || w.hot != nil {
		t.Fatal("handoff retry")
	}
	players = []Player{{ID: 1}}
	if !slices.Equal(tick().Activated, []int64{42}) {
		t.Fatal("reactivation")
	}
}

func TestSoloBoundary(t *testing.T) {
	v := botconfig.Defaults()
	v["BotPopulation.enabled"] = "false"
	var s Scanner
	s.Scan(time.Time{}, FromProfile(v), nil, nil)
	w := &snapshot{Cold: []Cold{{ID: 1, Grouped: true}, {ID: 2, Encounter: true}, {ID: 3, FloorBlocked: true}}}
	for _, h := range []Hot{{ID: 4, Grouped: true}, {ID: 5, Encounter: true}} {
		w.Hot = append(w.Hot, struct {
			Hot
			Age int64
		}{h, 0})
	}
	s.Scan(time.Time{}, FromProfile(botconfig.Defaults()), []Player{{ID: 1}}, w)
	if len(w.attempts) > 0 {
		t.Fatal(w.attempts)
	}
}
