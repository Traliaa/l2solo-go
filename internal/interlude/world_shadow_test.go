package interlude

import "testing"

func TestOrdinaryShadowPreference(t *testing.T) {
	for class, want := range map[int32]int32{
		0: 0, 10: 0, 18: 0, 31: 0, 44: 0, 53: 0,
		4: 8821, 19: 8821, 32: 8821, 45: 8821, 11: 8824, 15: 8824, 22: 8825, 35: 8825, 56: 8823,
		5: 0, 57: 0,
	} {
		if got := preferredShadowD(class, false); got != want {
			t.Errorf("class %d got %d want %d", class, got, want)
		}
		if want == 8821 && preferredShadowD(class, true) != 8822 {
			t.Errorf("class %d would remove shield", class)
		}
	}
}
