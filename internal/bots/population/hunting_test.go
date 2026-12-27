package population

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"testing"

	"l2solo/internal/botconfig"
)

func TestHuntReference(t *testing.T) {
	f, err := os.Open("testdata/hunt.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	for i := 0; ; i++ {
		var c struct {
			Kind, Name              string
			H                       Hunter
			V                       Recovery
			M                       Mob
			Grounds                 []Ground
			Needs, Over, Seated, OK bool
			Spot, Route             string
			Score                   float64
		}
		err := d.Decode(&c)
		if err == io.EOF {
			if i != 45 {
				t.Fatalf("got %d reference cases", i)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Run(c.Kind+"/"+c.Name, func(t *testing.T) {
			switch c.Kind {
			case "rest":
				needs, over, seated := c.H.NeedsRest(c.V), c.H.RestOver(c.V), c.H.RestSeated(c.V)
				if needs != c.Needs || over != c.Over || seated != c.Seated {
					t.Fatalf("needs/over/seated %v %v %v want %v %v %v", needs, over, seated, c.Needs, c.Over, c.Seated)
				}
			case "target":
				got, ok := c.H.BestTarget([]Mob{c.M}, HuntOptions{})
				if ok != c.OK || float64(got.Score) != c.Score {
					t.Fatalf("%+v want eligible %t score %v", got, c.OK, c.Score)
				}
			case "ground":
				got, ok := c.H.BestGround(c.Grounds)
				if ok != c.OK || got.ID != c.Spot || got.Route != c.Route || math.Abs(got.Score-c.Score) > 1e-8 {
					t.Fatalf("%+v want %q %q %v", got, c.Spot, c.Route, c.Score)
				}
			default:
				t.Fatal(c.Kind)
			}
		})
	}
}

func TestSoloHuntSequence(t *testing.T) {
	h := Hunter{ID: 42, Level: 10, Role: "mage", Persona: &Traits{Caution: 1}}
	v := HuntView{Recovery: Recovery{HP: 100, MaxHP: 100, MP: 15, MaxMP: 100, Seated: Regen{4, 2}, Standing: Regen{2, 4}}}
	good := Matchup{Eligible: true}
	v.Grounds = []Ground{{ID: "field", MinLevel: 10, MaxLevel: 11, Density: 10, Matchup: good}}
	check := func(want Intent) {
		t.Helper()
		if got := h.DecideHunt(v); got != want {
			t.Fatalf("%+v want %+v", got, want)
		}
	}
	check(Intent{Action: "rest"})
	v.Recovery.Resting = true
	v.Recovery.MP = 97
	check(Intent{Action: "rest"})
	v.Recovery.MP = 98
	check(Intent{Action: "travel", SpotID: "field", Route: "starter_local"})
	v.Recovery.Resting = false
	h.CurrentSpot = "field"
	check(Intent{Action: "search", SpotID: "field", Route: "starter_local"})
	mob := Mob{ID: 5, Level: 10, Attackable: true, SpotID: "field", Matchup: good, NeedsRecovery: true}
	v.Targets = []Mob{mob}
	check(Intent{Action: "rest", Whole: true})
	v.Recovery.Resting = true
	v.Recovery.Whole = true
	v.Recovery.MP = 99
	check(Intent{Action: "rest", Whole: true})
	v.Recovery.MP = 100
	v.Targets[0].NeedsRecovery = false
	check(Intent{Action: "hunt", TargetID: 5})
	v.Targets[0].Dead = true
	v.Grounds = nil
	check(Intent{Action: "wait"})
}

func TestTargetOrdering(t *testing.T) {
	h := Hunter{Level: 40, CurrentSpot: "a"}
	first := Mob{ID: 1, Level: 40, SpotID: "a", Matchup: Matchup{Eligible: true}, Attackable: true}
	other := first
	other.ID = 2
	other.TemplateID = 4
	opts := HuntOptions{}
	check := func(id int64) {
		t.Helper()
		got, _ := h.BestTarget([]Mob{first, other}, opts)
		if got.ID != id {
			t.Fatalf("got %+v want %d", got, id)
		}
	}
	check(1)
	other.Distance = 1000
	opts.PlannedTemplate = 4
	check(2)
	other.NeedsRecovery = true
	check(1)
	first.Claimed = true
	opts.FreeOnly = true
	check(2)
	other.Level = 25
	check(0)
	opts.AllowEasier = true
	check(2)
	other.Level = 20
	opts.DeferredOccupation = true
	check(0)
	other.Matchup.SurvivalKnown = true
	check(2)
}

func TestManaRecovery(t *testing.T) {
	v := Recovery{HP: 100, MP: 10, MaxHP: 100, MaxMP: 100}
	for _, h := range []Hunter{{Role: "buffer", ClassID: 49}, {Role: "dps", SelfHealWithMP: true}} {
		if !h.NeedsRest(v) || h.RestOver(v) {
			t.Fatal(h)
		}
	}
	if (Hunter{Role: "buffer", ClassID: 21}).NeedsRest(v) {
		t.Fatal("non-caster buffer")
	}
}

func TestGroundLookReference(t *testing.T) {
	f, err := os.Open("testdata/stay.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	decoder := json.NewDecoder(f)
	for n := 0; ; n++ {
		var c struct {
			Name   string
			Survey Survey
			MP     float64
			Turns  []struct {
				Action string
				Replan bool
				Scans  int
			}
		}
		err := decoder.Decode(&c)
		if err == io.EOF {
			if n != 6 {
				t.Fatal(n)
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Run(c.Name, func(t *testing.T) {
			h := Hunter{ID: 3, CurrentSpot: "field", Level: 40, Role: "mage"}
			v := HuntView{Stay: &Stay{}, Survey: c.Survey, Recovery: Recovery{HP: 100, MaxHP: 100, MP: c.MP, MaxMP: 100}}
			if len(c.Turns) != 7 {
				t.Fatal("missing turns")
			}
			for i, want := range c.Turns {
				got := h.DecideHunt(v)
				if got.Action != want.Action || got.Replan != want.Replan || v.Stay.EmptyScans != want.Scans {
					t.Fatalf("turn %d got %+v stay %+v want %+v", i, got, v.Stay, want)
				}
			}
			v.Targets = []Mob{{ID: 12, Attackable: true, Matchup: Matchup{Eligible: true}}}
			if h.DecideHunt(v).Action != "hunt" || *v.Stay != (Stay{}) {
				t.Fatal("streak not cleared")
			}
		})
	}
}

// Carry the actual seed output through the decision API using synthetic,
// server-approved grounds. No game data or model is required.
func TestStarterWaveHunts(t *testing.T) {
	spots := starterFixture()
	plan, err := SeedFromProfile(botconfig.Defaults()).Plan(spots, nil, 1700000000000)
	if err != nil || len(plan.Recruits) != 150 {
		t.Fatal(err, len(plan.Recruits))
	}
	view := HuntView{Recovery: Recovery{HP: 100, MaxHP: 100, MP: 100, MaxMP: 100}}
	for _, spot := range spots {
		view.Grounds = append(view.Grounds, Ground{ID: spot.ID, Center: spot.Center, MinLevel: 1, MaxLevel: 3, Density: 10,
			LocalRegions: []string{spot.ID}, Matchup: Matchup{Eligible: true}})
	}
	for _, r := range plan.Recruits {
		h := Hunter{ID: r.Index, Level: 1, ClassID: r.ClassID, Role: r.Role, Region: r.Region, Persona: &r.Traits}
		v := view
		if a := h.DecideHunt(v); a.Action != "travel" || a.SpotID != r.Region {
			t.Fatalf("index %d chose %+v", r.Index, a)
		}
		h.CurrentSpot = r.Region
		v.Targets = []Mob{{ID: 1, Level: 1, Attackable: true, SpotID: r.Region, Matchup: Matchup{Eligible: true}}}
		if a := h.DecideHunt(v); a.Action != "hunt" {
			t.Fatal(a)
		}
		v.Recovery.HP = 30
		if a := h.DecideHunt(v); a.Action != "rest" {
			t.Fatal(a)
		}
		v.Recovery.Resting = true
		v.Recovery.HP = 100
		if a := h.DecideHunt(v); a.Action != "hunt" {
			t.Fatal(a)
		}
	}
}
