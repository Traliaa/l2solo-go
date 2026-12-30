package interlude

import (
	"slices"
	"testing"
)

// The 42% CT0 group from 20565. Fresh rolls test 2.94%, 18.9%, 42%.
// The first success must end this group without mutating the shared NPC.
func TestCT0GroupOrder(t *testing.T) {
	items := []dropEntry{{8600, 1, 1, 55}, {8601, 1, 1, 38}, {8602, 1, 1, 7}}
	for _, order := range [][]dropEntry{items, {items[2], items[0], items[1]}, {items[1], items[0], items[2]}} {
		before := slices.Clone(order)
		d := npcData{Level: 42, Groups: []dropGroup{{42, order}}}
		for _, tc := range []struct {
			draws []float64
			want  int32
		}{
			{[]float64{0, .02939}, 8602},
			{[]float64{0, .03, 0, .17}, 8601},
			{[]float64{0, .03, 0, .19, 0, .4199}, 8600},
			{[]float64{0, .03, 0, .19, 0, .42}, 0},
		} {
			used := 0
			got := d.roll(42, func() float64 {
				used++
				if used > len(tc.draws) {
					return 0
				}
				return tc.draws[used-1]
			})
			if used != len(tc.draws) || tc.want == 0 && len(got) != 0 || tc.want != 0 && (len(got) != 1 || got[0].ID != tc.want) {
				t.Fatalf("draws %v used %d got %v want %d", tc.draws, used, got, tc.want)
			}
		}
		if !slices.Equal(order, before) {
			t.Fatal("mutated shared group")
		}
	}
}

func TestCT0GroupLimits(t *testing.T) {
	d := npcData{Level: 40, Type: "Monster"}
	for i := int32(1); i <= 9; i++ {
		d.Groups = append(d.Groups, dropGroup{50, []dropEntry{{i, 1, 1, 100}}})
	}
	check := func(draws []float64, want ...int32) {
		t.Helper()
		got := d.roll(40, func() float64 {
			if len(draws) == 0 {
				return 0
			}
			x := draws[0]
			draws = draws[1:]
			return x
		})
		var ids []int32
		for _, v := range got {
			ids = append(ids, v.ID)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("got %v want %v", ids, want)
		}
	}
	check(nil, 8, 9)
	d.Type = "RaidBoss"
	check(nil, 3, 4, 5, 6, 7, 8, 9)
	d.Type = "Monster"
	d.Groups = d.Groups[:3]
	check([]float64{0, 0, 0, 0, 0, .9}, 2, 1)
	d.Groups[2].Chance = 100
	check(nil, 1, 2, 3)
	d.Groups[2].Chance = 50
	d.Groups = append(d.Groups, dropGroup{100, []dropEntry{{4, 1, 1, 100}}})
	check([]float64{0, 0, 0, 0, 0, .9}, 2, 4, 1)
}

func TestCT0GroupGapAndRates(t *testing.T) {
	d := npcData{Level: 30, Groups: []dropGroup{{100, []dropEntry{{1, 1, 1, 50}, {2, 1, 1, 50}}}}}
	got := d.roll(30, func() float64 { return 0 })
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatal("equal chances must keep XML order", got)
	}
	draws := []float64{.11, .09, .9}
	got = d.roll(40, func() float64 { x := draws[0]; draws = draws[1:]; return x })
	if len(got) != 1 || got[0].ID != 2 || len(draws) != 0 {
		t.Fatal("failed level gate still contributes to cumulative chance", got)
	}
	if got := d.rollRated(30, func() float64 { return .75 }, 2); len(got) != 2 {
		t.Fatal("custom rates", got)
	}
}

// Flat grid of independent draws. With 20%, 30%, 50% weights, thresholds
// are 20%, 50%, 100%. The actual distribution is 20%, 40%, 40%.
func TestCT0GroupDistribution(t *testing.T) {
	for _, items := range [][]dropEntry{
		{{3, 1, 1, 50}, {1, 1, 1, 20}, {2, 1, 1, 30}},
		{{2, 1, 1, 30}, {3, 1, 1, 50}, {1, 1, 1, 20}},
	} {
		d := npcData{Level: 40, Groups: []dropGroup{{100, items}}}
		var hist [4]int
		for i := range 10 {
			for j := range 10 {
				draws := []float64{0, (float64(i) + .5) / 10, 0, (float64(j) + .5) / 10, 0, .99}
				got := d.roll(40, func() float64 { x := draws[0]; draws = draws[1:]; return x })
				if len(got) != 1 {
					t.Fatal(got)
				}
				hist[got[0].ID]++
			}
		}
		if hist != [4]int{0, 20, 40, 40} {
			t.Fatal(hist)
		}
	}
}

// Full material group, CT0 20214 Excuro. 1805 and 5269 have the same
// weight. The XML order resolves the tie before any other item is tried.
func excuroMaterials() dropGroup {
	return dropGroup{38.1113, []dropEntry{
		{1907, 1, 1, 2.02355}, {1906, 1, 1, 3.99829}, {1905, 1, 1, 2.82961},
		{1879, 1, 1, 6.90504}, {1875, 1, 1, 2.82147}, {1870, 1, 1, 37.4842},
		{1865, 1, 1, 43.7317}, {1805, 1, 1, .10312}, {5269, 1, 1, .10312},
	}}
}

func TestCT0GroupExcuro(t *testing.T) {
	d := npcData{Level: 41, Groups: []dropGroup{excuroMaterials()}}
	for _, tc := range []struct {
		first float64
		want  int32
	}{{.000393, 1805}, {.000394, 5269}} {
		draws := []float64{0, tc.first, 0, .0007}
		got := d.roll(41, func() float64 { x := draws[0]; draws = draws[1:]; return x })
		if len(got) != 1 || got[0].ID != tc.want {
			t.Fatal(tc, got)
		}
	}
}
