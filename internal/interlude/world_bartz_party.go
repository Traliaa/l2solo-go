package interlude

import "os"

// BotParty.manage uses HuntBand.share to ensure a common hunting band.
// Here the world keeps its own three roles, spawn areas and invitation flow.
const bartzPartySpan = 2 * 3

type bartzRecruit struct {
	level                 int32
	specialist, protected bool
}

type bartzPartyFit map[*play]bartzRecruit

func bartzProtected(s *play) bool {
	switch s.user {
	case "world1_trio_1", "world1_trio_2", "world1_trio_3":
		return true
	}
	return false
}

func (t *worldTrio) bartzPartyFit(sessions []*play) bartzPartyFit {
	if t.g == nil || os.Getenv("L2SOLO_BARTZ_PARTY") != "1" {
		return nil
	}
	fit := make(bartzPartyFit, len(sessions))
	for _, s := range sessions {
		// Read the same progression curve as play.base once per candidate.
		r := bartzRecruit{level: t.g.classes[s.selected.ClassID].atXP(s.selected.Xp).level}
		r.protected = bartzProtected(s)
		// Population.roleFor: tanks and bishops, including CT0 promotions.
		switch s.selected.ClassID {
		case 5, 6, 20, 33, 90, 91, 99, 106, 16, 97:
			r.specialist = true
		}
		fit[s] = r
	}
	return fit
}

// Match.substitute gives exact job matches 50, same-role substitutes 15,
// then deducts the level gap. Keep queue order on ties. The protected
// Cedric trio always stays together even across levels and promotions.
func (fit bartzPartyFit) candidate(team, queue []*play) int {
	if len(team) == 0 {
		// The first Cedric slot always heads the front-line queue.
		for i, s := range queue {
			r := fit[s]
			if r.protected || r.specialist {
				return i
			}
		}
		return 0
	}
	lead := fit[team[0]]
	low, high := lead.level, lead.level
	for _, s := range team[1:] {
		l := fit[s].level
		low, high = min(low, l), max(high, l)
	}
	best, score := -1, int64(-1)
	for i, s := range queue {
		r := fit[s]
		if r.protected != lead.protected {
			continue
		}
		if r.protected {
			return i
		}
		if max(high, r.level)-min(low, r.level) > bartzPartySpan {
			continue
		}
		points := int64(15)
		if r.specialist {
			points = 50
		}
		points -= absDelta(lead.level, r.level)
		if points > score {
			best, score = i, points
		}
	}
	return best
}
