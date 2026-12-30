package interlude

import "time"

// CT0 Oren/IvoryTower.xml. The lower hunting floor is not the bridge.
// Bound the recovery policy to the six ordinary Stone Golem zones.
func qaIvoryFloor(at point) bool {
	return at.x >= 79000 && at.x <= 92000 && at.y >= 9500 && at.y <= 22900 && at.z >= -5550 && at.z <= -5000
}

// Local 22_18 samples from the southern bridge down to oren29_2218_27.
// These are intermediate walk clicks, not spawns or teleport destinations.
// The descent near Y=22400 does not have a verified reverse path.
var qaIvoryBridge = [...]point{
	{85336, 16200, -3672}, {85336, 17224, -3544}, {85336, 18248, -3592}, {85336, 19272, -3784},
	{85336, 20296, -3784}, {85336, 21320, -3632}, {85336, 22344, -3512}, {85336, 23368, -3520},
	{85336, 24088, -3632}, {84584, 24088, -3560}, {84584, 23912, -3584}, {84584, 23432, -4264},
	{84584, 22952, -4752}, {84584, 22472, -5128}, {84584, 21992, -5288},
}

func (r *region) qaIvoryTurn(from point) (point, bool) {
	if qaIvoryFloor(from) {
		return point{}, false
	}
	return r.qaRouteTurn(from, qaIvoryBridge[:])
}

// A spontaneous nearby kill remains valid even when the character has
// already entered the basin without a scroll.
func (s *play) qaCanApproachIvory(to point, now time.Time) bool {
	if !qaIvoryFloor(to) || qaIvoryFloor(position(s.selected)) {
		return true
	}
	return validTownScroll(s.findItem(736)) && s.canTownScroll(now)
}
