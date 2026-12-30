package bartz

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func testRoster() string {
	var out strings.Builder
	for n, team := range fixedTeams {
		for _, name := range team {
			fmt.Fprintf(&out, "%s bishop CP%d\n", name, n+1)
		}
	}
	for i := 72; i < RosterSize; i++ {
		job := "hawkeye"
		switch {
		case i == 72:
			job = "arbalester"
		case i == 73:
			job = "maleSoulbreaker"
		case i >= 936:
			job = "warsmith"
		}
		fmt.Fprintf(&out, "Unit%c%c%c %s SOLO\n", 'a'+i/676, 'a'+i/26%26, 'a'+i%26, job)
	}
	return out.String()
}

func TestPopulation(t *testing.T) {
	data := testRoster()
	all, err := LoadPopulation(strings.NewReader(data), -333, 1001, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != RosterSize || all[0].Role != "HEAL" || all[0].Duty != "WANDER" ||
		!all[72].Female || all[73].Female || !all[74].Bow || all[74].Female || !all[75].Female {
		t.Fatal("profile assignment")
	}
	var totals [5]int
	for i, p := range all {
		if p.Index != i || p.Kind == 4 && p.Base != 53 {
			t.Fatalf("invalid assignment at %d: %+v", i, p)
		}
		totals[p.Kind]++
	}
	if totals != [5]int{150, 300, 350, 150, 50} {
		t.Fatal(totals)
	}
	// First and last slots per tier from JDK 21 Rhythm.init with dwarves 936..999.
	for kind, pair := range [5][2]int{{513, 672}, {202, 6}, {306, 90}, {564, 181}, {970, 956}} {
		for _, slot := range pair {
			if all[slot].Kind != kind {
				t.Errorf("slot %d: got kind %d, want %d", slot, all[slot].Kind, kind)
			}
		}
	}
	small, err := LoadPopulation(strings.NewReader(data), -333, 10, true)
	if err != nil || len(small) != 10 || small[9].Duty != "CP2" || small[6].Kind != all[6].Kind {
		t.Fatalf("fixed roster: %v, %v", small, err)
	}
}

func TestInvalidPopulation(t *testing.T) {
	data := testRoster()
	for name, broken := range map[string]string{
		"short":     data[:strings.LastIndex(strings.TrimSpace(data), "\n")],
		"duplicate": strings.Replace(data, "Elmina", "darian", 1),
		"bad team":  strings.Replace(data, "CP1", "CP2", 1),
		"bad class": strings.Replace(data, "bishop", "fighter", 1),
		"merchants": strings.ReplaceAll(data, "warsmith", "bishop"),
	} {
		if _, err := LoadPopulation(strings.NewReader(broken), 0, 1, true); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestArrivalOrder(t *testing.T) {
	if got := ArrivalOrder(10, false, 42); !slices.Equal(got, []int{4, 6, 2, 1, 7, 9, 8, 5, 3, 0}) {
		t.Fatal(got)
	}
	if got := ArrivalOrder(4, true, 42); !slices.Equal(got, []int{0, 1, 2, 3}) {
		t.Fatal(got)
	}
}
