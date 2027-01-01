package interlude

import (
	"strings"
	"time"
)

// Q00224 gives the bow and ten arrows before the long Leto hunt.
// Only the owner's live Kadesh needs the bow in the right hand.
func (s *play) reserveKadeshBow() bool {
	return s.worldBot && !s.qaPilot && !s.localMapBot && s.activeSlot == 0 && s.career != nil &&
		s.game.server.ID == 1 && s.ownsCharacter() && (s.selected.ClassID == 22 || s.selected.ClassID == 35) &&
		(s.journal[224] == 12 || s.journal[224] == 13) && strings.HasPrefix(s.user, "w1_starter_")
}

func (s *play) needsKadeshBow(now time.Time) bool {
	if !s.reserveKadeshBow() || s.journal[224] != 13 || s.dutyHand() == 3028 {
		return false
	}
	bow := s.findItem(3028)
	if bow == nil || bow.def.slot != 7 || !bow.def.bow {
		return false
	}
	// Equipping the two-handed bow can clear an existing shield.
	ammo := false
	for _, v := range s.bag() {
		if v.def.arrow && v.def.grade == bow.def.grade && v.Quantity > 0 && (v.EquippedSlot == -1 || v.EquippedSlot == 8) {
			ammo = true
			break
		}
	}
	if !ammo {
		return false
	}
	for n, q := range s.career.objects {
		if q == 224 && n.data.ID == 27090 && s.visible[n.id] == n && s.careerOwns(n, 224, now) && n.health(now, 0) > 0 {
			return true
		}
	}
	return false
}
