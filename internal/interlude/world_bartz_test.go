package interlude

import "testing"

func TestBartzAdmission(t *testing.T) {
	for _, tc := range []struct {
		count, target int
		enabled       bool
		pressure      float64
		want          int
	}{
		{0, 1000, false, 1, 18}, {0, 1001, true, 1, 18}, {3, 99, true, 1, 11},
		{0, 1000, true, .78, 12}, {100, 1000, true, .92, 104}, {100, 1000, true, .93, 101},
		{997, 1000, true, 0, 1000}, {1000, 3, true, 0, 3}, {0, 3, true, 0, 3},
	} {
		got := admissionTarget(tc.count, tc.target, tc.enabled, func() float64 {
			if !tc.enabled || tc.target != 1000 {
				t.Fatal("unexpected memory sample")
			}
			return tc.pressure
		})
		if got != tc.want {
			t.Errorf("%+v got %d", tc, got)
		}
	}
	if memoryPressure() < 0 {
		t.Fatal("invalid runtime memory measurement")
	}
}
