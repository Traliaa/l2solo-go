package interlude

import (
	"math"
	"os"
)

func bartzMemoryEnabled() bool { return os.Getenv("L2SOLO_BARTZ_MEMORY") == "1" }

// PartyCoach.finish records the worst fractional HP loss in the team, the
// worst MP loss among casters, and the share of eligible members gaining XP.
type bartzOutcome struct {
	kills                           int
	died, timeout, danger, onHealer bool
	hpLoss, mpLoss, seconds, shared float64
}

// PartyMemory.reward. One observation represents a completed pull.
func (o bartzOutcome) reward() float64 {
	if o.died {
		return -1
	}
	if o.timeout {
		return -.78
	}
	pace := min(1., 14*float64(o.kills)/(8+o.seconds))
	r := pace*(.55+.45*o.shared) - .65*o.hpLoss - .42*o.mpLoss
	if o.danger {
		r -= .45
	}
	if o.onHealer {
		r -= .35
	}
	return min(1., max(-1., r))
}

// LeaderMemory's directed member evidence. CT0 updates it at the end of
// a shared pull instead of waiting for a separate trip review.
type bartzPair struct{ leader, member int32 }
type bartzStat struct {
	n   int32
	avg float64
}
type bartzMemory map[bartzPair]bartzStat

func (m bartzMemory) learn(leader, member int32, o bartzOutcome) bool {
	if m == nil || leader <= 0 || member <= 0 || leader == member || o.kills < 0 ||
		!(o.seconds >= 0 && o.seconds <= math.MaxFloat64) {
		return false
	}
	for _, v := range [...]float64{o.hpLoss, o.mpLoss, o.shared} {
		if !(v >= 0 && v <= 1) {
			return false
		}
	}
	if !o.died && !o.timeout && (o.kills == 0 || o.shared == 0) {
		return false
	}
	key := bartzPair{leader, member}
	stat := m[key]
	stat.n = min(24, stat.n+1)
	stat.avg += (o.reward() - stat.avg) / float64(stat.n)
	m[key] = stat
	return true
}

func (m bartzMemory) score(leader, member int32) int {
	stat := m[bartzPair{leader, member}]
	n := float64(stat.n)
	// Java Math.round uses floor(x+0.5), including for negative half ties.
	return int(math.Floor(36*(stat.avg*n/(n+5)) + .5))
}

// Replace only an interchangeable candidate in the chosen role. Swapping
// identities leaves the queue's level and specialist order intact for all
// later teams, so a preference cannot open or close another hunting band.
func (m bartzMemory) prefer(leader *play, queue []*play, at int, fit bartzPartyFit) {
	if bartzProtected(leader) || bartzProtected(queue[at]) {
		return
	}
	id := leader.selected.ObjectID
	best, score := at, m.score(id, queue[at].selected.ObjectID)
	for i, s := range queue {
		if i == at || bartzProtected(s) || fit != nil && fit[s] != fit[queue[at]] {
			continue
		}
		if points := m.score(id, s.selected.ObjectID); points > score {
			best, score = i, points
		}
	}
	queue[at], queue[best] = queue[best], queue[at]
}
