// Adapted from L2Solo a09aef1 BackgroundPartyComposition, PartyMemoryPreference,
// PersonaPartyPolicy and PopulationService. Input is one compatible objective pool.
package population

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

type PartyBond struct {
	Runs          int
	LastGroupedAt int64
}
type PartyHistory map[int64]PartyBond
type PartyCandidate struct {
	JoinFacts   StayFacts // admission reads only bag and bridge facts
	SocialReady bool
	LastHunt    map[int64]int64 // directed cooldowns in Unix milliseconds
	Hunter
	Clan                                 int64
	Drive, IntentKey                     string // requestedAt, spot ID or updatedAt, in that order
	Requested, Required, Seeking, Closed bool   // open, mandatory, no solo ground or better progress, closed
	Waiting, Busy                        bool   // competition queue or already committed
	History                              PartyHistory
	Memory                               map[int64]Feelings // current directed assessments, missing means neutral
}

func (b PartyCandidate) WantsParty() bool {
	if b.Busy || b.Closed || b.Waiting || b.ID <= 0 || b.Level <= 0 {
		return false
	}
	t := b.Persona
	if t == nil || b.Required || b.Seeking {
		return true
	}
	bonus := -8.
	switch b.Drive {
	case "social":
		bonus = 18
	case "progression":
		bonus = 4
	}
	p := math.Floor(t.Sociability*55+t.Commitment*25+t.Empathy*10+bonus+.5) / 100
	for _, h := range b.History {
		if h.Runs >= 3 {
			p += t.Commitment / 4
			break
		}
	}
	return priceRoll(fmt.Sprintf("party_intent:%d:%s", b.ID, b.IntentKey)) < min(.98, max(.02, p))
}
func (b PartyCandidate) partyRole() string {
	if b.Role == "crafter" || b.Role == "" {
		return "dps"
	}
	return b.Role
}
func (b PartyCandidate) feeling(id int64) float64 {
	f := b.Memory[id]
	return max(-100, min(100, f.Affinity+2*f.Trust-2*f.Hostility-f.Fear))
}
func pairPreference(a, b PartyCandidate) float64 { return (a.feeling(b.ID) + b.feeling(a.ID)) / 2 }

var partySupport = []string{"tank", "healer", "buffer"}

func supportCount(group []PartyCandidate) int {
	n := 0
	for _, role := range partySupport {
		if slices.ContainsFunc(group, func(b PartyCandidate) bool { return b.partyRole() == role }) {
			n++
		}
	}
	return n
}

type partyRank struct {
	support, clan  int
	memory         float64
	runs, distance int
	persona        float64
	id             int64
}

func (b PartyCandidate) rank(anchor PartyCandidate, group []PartyCandidate, supports int) partyRank {
	r := partyRank{id: b.ID, distance: max(b.Level, anchor.Level) - min(b.Level, anchor.Level)}
	if slices.Contains(partySupport, b.partyRole()) && !slices.ContainsFunc(group, func(peer PartyCandidate) bool { return b.partyRole() == peer.partyRole() }) {
		r.support = 1
	}
	if anchor.Clan > 0 && b.Clan == anchor.Clan {
		r.clan = 1
	}
	for _, peer := range group {
		r.memory += pairPreference(b, peer)
		r.runs += b.History[peer.ID].Runs
	}
	r.memory /= float64(len(group))
	if t := b.Persona; t != nil {
		r.persona = math.Round(t.Sociability*40 + t.Ambition*12 + t.Empathy*8 + float64(r.runs)*(10+t.Commitment*10) + t.Caution*float64(supports)*5)
	}
	return r
}
func (r partyRank) beats(o partyRank) bool {
	return cmp.Or(cmp.Compare(r.support, o.support), cmp.Compare(r.clan, o.clan), cmp.Compare(r.memory, o.memory), cmp.Compare(r.runs, o.runs),
		cmp.Compare(o.distance, r.distance), cmp.Compare(r.persona, o.persona), cmp.Compare(o.id, r.id)) > 0
}

type PartyLimits struct {
	Minimum, Maximum int
	LevelRange       *int
}

func (l PartyLimits) bounds() (int, int, int) {
	size := l.Maximum
	if size == 0 {
		size = 5
	}
	size = min(9, max(2, size))
	gap := 4
	if l.LevelRange != nil {
		gap = max(0, *l.LevelRange)
	}
	return min(size, max(2, l.Minimum)), size, gap
}

type Party []PartyCandidate

func (p Party) Leader() PartyCandidate {
	var best PartyCandidate
	for _, b := range p {
		tank, old := b.partyRole() == "tank", best.partyRole() == "tank"
		if best.ID == 0 || tank && !old || tank == old && (b.Level > best.Level || b.Level == best.Level && b.ID < best.ID) {
			best = b
		}
	}
	return best
}

func (p Party) fill(anchor PartyCandidate, pool Party, size, gap int) Party {
	used := map[int64]bool{}
	for _, b := range p {
		used[b.ID] = true
	}
	p = slices.Clone(p)
	pick := func(role string) bool {
		if len(p) >= size {
			return false
		}
		best := -1
		var rank partyRank
		supports := supportCount(p)
		for i, b := range pool {
			if used[b.ID] || role != "" && b.partyRole() != role || b.Level < anchor.Level-gap || b.Level > anchor.Level+gap {
				continue
			}
			if !p.sharesWith(b.Level) {
				continue
			}
			r := b.rank(anchor, p, supports)
			if best < 0 || r.beats(rank) {
				best = i
				rank = r
			}
		}
		if best < 0 {
			return false
		}
		p = append(p, pool[best])
		used[pool[best].ID] = true
		return true
	}
	for _, role := range partySupport {
		if !slices.ContainsFunc(p, func(b PartyCandidate) bool { return b.partyRole() == role }) {
			pick(role)
		}
	}
	for pick("") {
	}
	return p
}
func (p Party) score() (int, int, float64) {
	lo, hi, clan := p[0].Level, p[0].Level, 0
	memory := 0.
	for i, b := range p {
		lo = min(lo, b.Level)
		hi = max(hi, b.Level)
		if b.Clan > 0 && b.Clan == p[0].Clan {
			clan++
		}
		for _, peer := range p[i+1:] {
			memory += pairPreference(b, peer)
		}
	}
	return supportCount(p)*1000 + clan*100 + len(p)*10 - (hi - lo), hi - lo, memory / float64(len(p)*(len(p)-1)/2)
}

func willing(pool Party) Party {
	var out Party
	seen := map[int64]int{}
	for _, b := range pool {
		if !b.WantsParty() || (StayFacts{BridgeReason: b.JoinFacts.BridgeReason, BagReason: b.JoinFacts.BagReason}).Decide().Answer != "stay" {
			continue
		}
		if i, ok := seen[b.ID]; ok {
			out[i] = b
			continue
		}
		seen[b.ID] = len(out)
		out = append(out, b)
	}
	return out
}

// FormParty first tries the requesters alone, then fills around each requester.
func (l PartyLimits) FormParty(pool Party) Party {
	minimum, size, gap := l.bounds()
	available := willing(pool)
	var anchors Party
	for _, b := range available {
		if b.Requested {
			anchors = append(anchors, b)
		}
	}
	selectBest := func(pool Party) Party {
		var best Party
		var score, spread int
		var memory float64
		for _, a := range anchors {
			group := Party{a}.fill(a, pool, size, gap)
			if len(group) < minimum {
				continue
			}
			s, d, m := group.score()
			if best == nil || s > score || s == score && (d < spread || d == spread && m > memory) {
				best, score, spread, memory = group, s, d, m
			}
		}
		return best
	}
	if len(anchors) >= minimum {
		if p := selectBest(anchors); p != nil {
			return p
		}
	}
	if len(anchors) == 0 {
		anchors = available
	}
	return selectBest(available)
}

// Recruits returns only new members for an existing group.
func (l PartyLimits) Recruits(group, pool Party) Party {
	_, size, gap := l.bounds()
	if len(group) == 0 || len(group) >= size {
		return nil
	}
	return group.fill(group.Leader(), willing(pool), size, gap)[len(group):]
}
