package interlude

import "testing"

// A CT0 complex-block fixture with staggered openings and an eight-step ramp.
func huntRidge(t *testing.T, home point) *region {
	t.Helper()
	var data []byte
	for i := range 65536 {
		dx := int32(i/256*8) - (home.x-regionX)/16
		dy := int32(i%256*8) - (home.y-regionY)/16
		if dx < -16 || dx > 144 || dy < -48 || dy > 48 {
			data = le.AppendUint16(append(data, 0), uint16(home.z))
			continue
		}
		data = append(data, 1)
		for j := range 64 {
			x, y := dx+int32(j/8), dy+int32(j%8)
			z := home.z + min(8, max(0, x-56))*16
			mask := byte(15)
			if (x == 26 && absDelta(y, 6) > 3 || x == 48 && absDelta(y, -5) > 3) && absDelta(y, 0) < 32 {
				mask = 0
				z += 256
			}
			data = cell(data, int16(z), mask)
		}
	}
	r, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	goal := point{home.x + 1500, home.y, home.z + 128}
	if r.canMoveToTarget(home, goal, geoPolicy{}) || len(r.huntPath(home, goal)) < 3 {
		t.Fatal("expected a detour to upper field")
	}
	return r
}
