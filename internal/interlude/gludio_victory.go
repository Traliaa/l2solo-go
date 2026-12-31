package interlude

import "l2solo/internal/storage"

// Siege.midVictory (CT0). The incumbent owner defends even without a
// registration row. SiegeClans already excludes pending registrations.
func gludioImmediateVictory(lord, winner int32, sides []storage.SiegeClansRow) bool {
	if lord != 0 || winner <= 0 || len(sides) == 0 {
		return false
	}
	alliance := sides[0].Alliance
	if len(sides) > 1 && alliance == 0 {
		return false
	}
	found := false
	for _, side := range sides {
		if side.Defending || side.Alliance != alliance {
			return false
		}
		if side.Clan == winner {
			found = true
		}
	}
	return found
}
