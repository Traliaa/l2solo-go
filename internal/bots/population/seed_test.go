package population

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"l2solo/internal/botconfig"
)

func starterFixture() []Spot {
	var spots []Spot
	for _, r := range regions {
		spots = append(spots, Spot{ID: r.id, Center: r.center, MinLevel: 1})
	}
	return spots
}

func record(c Recruit) []any {
	t, i := c.Traits, c.Inclinations
	return []any{c.Index, c.Region, c.SpotID, c.Race, c.ClassID, c.Role, c.Archetype, c.Drive,
		t.Sociability, t.Commitment, t.Caution, t.Ambition, t.Assertiveness, t.Empathy, t.Resilience,
		i.PVP, i.Justice, i.Speculation}
}

func TestSeedReference(t *testing.T) {
	f, err := os.Open("testdata/waves.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	decoder := json.NewDecoder(f)
	var states []Member
	next := int64(1700000000000)
	for n := 0; ; n++ {
		var want struct {
			Name, Digest                                     string
			Wave, Threshold, Existing, Target, Needed, Count int
			Targets                                          map[string]int
			Sample                                           json.RawMessage
		}
		err := decoder.Decode(&want)
		if err == io.EOF {
			if n != 18 || len(states) != 1700 {
				t.Fatal(n, len(states))
			}
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Run(want.Name, func(t *testing.T) {
			policy := SeedFromProfile(botconfig.Defaults())
			spots := starterFixture()
			first := next
			var members []Member
			switch want.Name {
			case "x10", "x50":
				first = 998
				policy.Limit, policy.PerRace = 37, 5
				policy.Multiplier, _ = strconv.Atoi(want.Name[1:])
				members = []Member{
					{Account: "bot_pop_a", ClassID: 88, Wave: 1, Region: "human", Level: 5, SpotID: "human", Archetype: "brawler"},
					{Account: "bot_pop_b", ClassID: 117, Wave: 1, Region: "dwarf", Level: 19, Activity: "merchant", Archetype: "speculator"},
					{Account: "bot_craft_a", ClassID: 118, Wave: 9, Activity: "crafting"},
					{Account: "static", ClassID: 102, SpotID: "elf", Level: 75},
				}
			case "weights":
				first = 6789
				policy.Limit = 113
				policy.ClassMix = "humanMystic:1,orcMystic:2,dwarf:3"
			case "invalid":
				first = 6789
				policy.Limit = 17
				policy.ClassMix = "noClass:3"
			case "limited":
				first = 999
				policy.Limit = 150
				spots = []Spot{spots[0], spots[0], spots[1], spots[4]}
				spots[1].ID = "aa"
				spots[2].RaidBoss = true
				spots[3].MinLevel = 2
			default:
				members = states
			}
			got, err := policy.Plan(spots, members, first)
			if err != nil {
				t.Fatal(err)
			}
			if got.FallbackMix != (want.Name == "invalid") || got.Wave != want.Wave || got.Threshold != want.Threshold || got.Existing != want.Existing || got.Target != want.Target || got.Needed != want.Needed || !maps.Equal(got.Targets, want.Targets) || len(got.Recruits) != want.Count {
				t.Fatalf("wave %d threshold %d existing %d target %d needed %d regions %v recruits %d", got.Wave, got.Threshold, got.Existing, got.Target, got.Needed, got.Targets, len(got.Recruits))
			}
			rows := make([][]any, 0, len(got.Recruits))
			for _, r := range got.Recruits {
				rows = append(rows, record(r))
				if (r.Race == 4 && r.Drive != "wealth") || (r.Race != 4 && r.Archetype == "patient_crafter") {
					t.Fatal(r)
				}
				if strings.HasPrefix(want.Name, "wave") {
					states = append(states, Member{Account: "bot_pop_" + strconv.FormatInt(r.Index, 36), ClassID: r.ClassID, Wave: got.Wave, Level: 5, SpotID: r.SpotID, Region: r.Region, Archetype: r.Archetype})
					next++
				}
			}
			data, err := json.Marshal(rows)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) > 0 {
				sample, _ := json.Marshal(rows[0])
				if string(sample) != string(want.Sample) {
					t.Errorf("first %s want %s", sample, want.Sample)
				}
			}
			if fmt.Sprintf("%x", sha256.Sum256(data)) != want.Digest {
				t.Errorf("ordered batch differs from L2Solo")
			}
		})
	}
	t.Log("base classes", summarize(states).classes, "archetypes", summarize(states).types)
}

func TestSeedRepeatAndBoundaries(t *testing.T) {
	v := botconfig.Defaults()
	v["AI.enabled"] = "false"
	v["General.progressionPreset"] = "x50"
	p := SeedFromProfile(v)
	spots := starterFixture()
	a, err := p.Plan(spots, nil, 500)
	if err != nil || a.Threshold != 10 || len(a.Recruits) != 150 {
		t.Fatal(err, a.Threshold, len(a.Recruits))
	}
	b, err := p.Plan(spots, nil, 500)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("unstable initial wave")
	}
	v["BotPopulation.enabled"] = "false"
	disabled, err := SeedFromProfile(v).Plan(spots, nil, 500)
	if err != nil || len(disabled.Recruits) != 0 {
		t.Fatal("disabled")
	}
	empty, err := p.Plan(nil, nil, 500)
	if err != nil || len(empty.Recruits) != 0 || empty.Needed != 150 {
		t.Fatal("missing spots")
	}
	for _, s := range []string{"", "dwarf:0", "dwarf:-1", "dwarf:NaN", "dwarf:Inf"} {
		if _, ok := parseMix(s); ok {
			t.Fatal(s)
		}
	}
}
