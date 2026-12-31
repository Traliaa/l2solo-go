package interlude

import (
	"sync/atomic"
	"time"
)

// Clan.java and Player.ini, CT0 0.1.27. These are elapsed days, not local midnights.
const (
	allyLeft      int32 = 1
	allyExpelled  int32 = 2
	allyExpeller  int32 = 3
	allyDissolved int32 = 4
)

func allyPenaltyEnd(now time.Time, kind int32) time.Time {
	if kind == allyDissolved {
		return now.Add(240 * time.Hour)
	}
	return now.Add(24 * time.Hour)
}

type allyRefusal int32

func (allyRefusal) Error() string { return "alliance request refused" }

func allyPenaltyRestriction(creating bool, founder, guest int32) allyRefusal {
	if creating {
		if founder == allyDissolved {
			return 505
		}
		return 0
	}
	switch {
	case founder == allyExpeller:
		return 467
	case guest == allyLeft:
		return 761
	case guest == allyExpelled:
		return 468
	}
	return 0
}

func allyExitPermission(op byte, clan, root int32, leader, inSiege bool) allyRefusal {
	switch {
	case clan == 0:
		return 212
	case op == 0x84 && !leader:
		return 470
	case root == 0:
		return 465
	case op == 0x84 && clan == root:
		return 471
	case op != 0x84 && (!leader || clan != root):
		return 464
	case op == 0x86 && inSiege:
		return 722
	}
	return 0
}

// Readers building UserInfo and CharInfo must see the same generation of
// the alliance and its crest, including during departure or dissolution.
type allianceIdentity struct{ pair atomic.Uint64 }

func (a *allianceIdentity) store(id, crest int32) {
	a.pair.Store(uint64(uint32(id))<<32 | uint64(uint32(crest)))
}
func (a *allianceIdentity) snapshot() (int32, int32) {
	v := a.pair.Load()
	return int32(v >> 32), int32(v)
}
func (a *allianceIdentity) Load() int32 {
	id, _ := a.snapshot()
	return id
}

func canSetAllyCrest(actor, clan, root int32, leader bool) bool {
	return actor > 0 && leader && clan == actor && root == clan
}
