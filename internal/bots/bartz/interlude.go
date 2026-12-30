package bartz

import (
	"fmt"
	"slices"
)

// Bartz uses the HF5 ClassId enum spellings. IDs here are second professions
// from docs/ADVANCED_PROFESSIONS.md and internal/interlude/profession/promotion.go.
// Dwarves follow the separate CT0 dwarf quest path.
var interludeClasses = map[string]int{
	"gladiator": 2, "warlord": 3, "paladin": 5, "darkAvenger": 6,
	"treasureHunter": 8, "hawkeye": 9, "sorceror": 12, "necromancer": 13,
	"warlock": 14, "bishop": 16, "prophet": 17,
	"templeKnight": 20, "swordSinger": 21, "plainsWalker": 23, "silverRanger": 24,
	"spellsinger": 27, "elementalSummoner": 28, "elder": 30,
	"shillienKnight": 33, "bladedancer": 34, "abyssWalker": 36, "phantomRanger": 37,
	"spellhowler": 40, "phantomSummoner": 41, "shillenElder": 43,
	"destroyer": 46, "tyrant": 48, "overlord": 51, "warcryer": 52,
	"bountyHunter": 55, "warsmith": 57,
}

// InterludeClassID is the intended second profession. Characters start at
// Profile.Base and still need to complete transfers in the game world.
func (p Profile) InterludeClassID() (int, bool) {
	id, ok := interludeClasses[p.Job]
	if !ok || p.Base != baseClasses[p.Job] {
		return 0, false
	}
	return id, true
}

// NewInterludeScheduler applies the requested limit to the source roster
// before excluding HF5-only jobs. No excluded slot is refilled or reassigned.
// The maximum preset keeps continuous play for the compatible population.
func NewInterludeScheduler(mode Mode, worldSeed, arrivalSeed int64) (*Scheduler, error) {
	profiles, err := loadRoster(mode, worldSeed)
	if err != nil {
		return nil, err
	}
	profiles = slices.DeleteFunc(profiles, func(p Profile) bool {
		_, ok := p.InterludeClassID()
		return !ok
	})
	if len(profiles) == 0 {
		return nil, fmt.Errorf("no Interlude profiles in first %d Bartz slots", mode.Limit)
	}
	mode.fullRoster = mode.Full()
	mode.Limit = len(profiles)
	return newScheduler(mode, worldSeed, arrivalSeed, profiles), nil
}

// Slots is the length of the dense snapshot required by Step. Resolve a
// snapshot or change index i to its original Bartz slot via Profile(i).Index.
func (s *Scheduler) Slots() int { return len(s.profiles) }
