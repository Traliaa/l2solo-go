package bartz

import (
	"slices"
	"testing"
	"time"
)

func TestDayPlanJavaTransitions(t *testing.T) {
	// All state changes observed with Bartz-1000 DayPlan.java on JDK 21,
	// starting at epoch day 20700. The first plan crosses midnight, and
	// the casual player skips day three.
	want := [][]int64{
		{0, 170, 824, 1005, 1017, 1222, 1234, 1427, 1439, 1624, 2155, 2393, 2412, 2637, 2656, 2907, 2926, 3164, 3664, 3878, 3899, 4113, 4134},
		{387, 510, 540, 655, 685, 824, 1816, 1920, 1946, 2067, 2093, 2192, 3201, 3335, 3379, 3532, 3576, 3729},
		{747, 825, 859, 966, 2213, 2283, 2303, 2366, 3537, 3638, 3662, 3756, 3780, 3885},
		{1161, 1224, 2608, 2645},
		{572, 737, 779, 931, 973, 1133, 1985, 2125, 2166, 2317, 2358, 2531, 3456, 3649, 3682, 3843, 3876, 4061},
	}
	for kind, expected := range want {
		p := NewDayPlan(-12345678901234, 12+kind, kind)
		for range 2 { // Revisit previous days after the cache has advanced.
			var got []int64
			was := false
			for m := range int64(3 * 1440) {
				if on := p.Due(20700*1440 + m); on != was {
					got = append(got, m)
					was = on
				}
			}
			if !slices.Equal(got, expected) {
				t.Errorf("%s transitions %v, want %v", KindName(kind), got, expected)
			}
		}
	}
}

func TestDayPlanEpoch(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*3600)
	if got := Minute(time.Date(1969, 12, 31, 23, 59, 59, 0, loc)); got != -1 {
		t.Fatalf("local minute = %d, want -1", got)
	}
	for kind, expected := range []int{1542, 858, 342, 140, 823} {
		p := NewDayPlan(0, kind, kind)
		got := 0
		for m := int64(-1440); m < 1440; m++ {
			if p.Due(m) {
				got++
			}
		}
		if got != expected {
			t.Errorf("%s active minutes = %d, want %d", KindName(kind), got, expected)
		}
	}
}

func TestDayPlanKinds(t *testing.T) {
	var counts [5]int
	for rank := range 1000 {
		counts[Kind(rank)]++
	}
	if counts != [5]int{150, 300, 350, 150, 50} {
		t.Errorf("unexpected distribution %v", counts)
	}
	for _, k := range []int{-1, 5} {
		if NewDayPlan(0, 0, k) != nil || KindName(k) != "" {
			t.Errorf("accepted invalid kind %d", k)
		}
	}
}
