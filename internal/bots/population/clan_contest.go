// L2Solo a09aef1 SpotContest, ResourceCompetitionPolicy and VisibleStrength.
// Default PvP aggression (0.5). Strength estimates come from visible cues.
package population

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

type CampUnit struct {
	Key                        string
	ID, Clan                   int64
	NPC, Level, Size, Hunters  int
	Party, Hot, Karma, Flagged bool
	Weapon, Glow, Body         int
	People, Strength           float64
	Persona                    Traits
}
type CampPeer struct {
	CampUnit
	Ready, MutualWar          bool
	TowardPeer, TowardArrival Feelings
	ArrivalStage, PeerStage   string
}
type CampContest struct {
	Spot, Hold           string
	Step                 int64
	Capacity, Untargeted float64
	Spawns               map[int]int
	Arrival              CampUnit
	Peers                []CampPeer
	PVP                  bool
}
type CampDecision struct {
	Action, Reason string
	Pressure       float64
	Peer           int64
	Displaced      []int64
}

func (u CampUnit) tolerance() float64 {
	t := u.Persona
	return 1 + (1.15-1)*boundedTrait((t.Sociability+t.Empathy+1-t.Ambition)/3)
}
func (u CampUnit) rank() int { return (u.Weapon*4+u.Glow)*6 + u.Body }
func (u CampUnit) verdict(v CampUnit) int {
	gear := cmp.Or(cmp.Compare(u.Weapon, v.Weapon), cmp.Compare(u.Glow, v.Glow)) + cmp.Compare(u.Body, v.Body)
	if gear > 0 && u.People >= max(1, v.People) {
		return 1
	}
	if gear < 0 && u.People <= max(1, v.People) {
		return -1
	}
	return 0
}
func (u CampUnit) chance(v CampUnit, fear float64) float64 {
	switch u.verdict(v) {
	case 1:
		return .98
	case -1:
		return .02
	}
	t := u.Persona
	need := (.9 + .55*t.Caution - .35*t.Assertiveness) * (1 + boundedTrait(fear/30))
	ratio := cmp.Or(u.Strength, u.People) / max(.25, cmp.Or(v.Strength, v.People))
	return min(.98, max(.02, .5+2*(ratio-need)))
}
func warmth(f Feelings, clanmate bool) float64 {
	w := min(1, max(-1, (f.Affinity+2*f.Trust)/30))
	if clanmate {
		return max(1./3, w)
	}
	return w
}
func (p CampPeer) friendly(a CampUnit) bool {
	same := a.Clan > 0 && a.Clan == p.Clan
	return p.Ready && min(warmth(p.TowardPeer, same), warmth(p.TowardArrival, same)) >= 1./3
}
func restraint(stage string, t Traits) float64 {
	f := map[string]float64{"concern": .2, "warned": .4, "probation": .7, "expulsion_pending": .85}[stage]
	return 1 - f*(t.Commitment+t.Empathy)/2
}
func (c CampContest) answer(p CampPeer, reverse bool, pressure float64, key string) string {
	if !p.Ready {
		return "leave"
	}
	actor, peer := c.Arrival, p.CampUnit
	ab, ba := p.TowardPeer, p.TowardArrival
	da, db := p.ArrivalStage, p.PeerStage
	if reverse {
		actor, peer = peer, actor
		ab, ba = ba, ab
		da, db = db, da
	}
	a, b := actor.Persona, peer.Persona
	same := actor.Clan > 0 && actor.Clan == peer.Clan
	wa, wb := warmth(ab, same), warmth(ba, same)
	hostile := max(boundedTrait(ab.Hostility/30), boundedTrait(ba.Hostility/30), -wa, -wb)
	index := 0
	roll := func() float64 {
		x := priceRoll(fmt.Sprintf("spot_contest_decision:%s:%d", key, index))
		index++
		return x
	}
	share := func() string {
		if pressure <= actor.tolerance() {
			return "share"
		}
		return "leave"
	}
	if (!actor.Party || !peer.Party) && math.Abs(float64(actor.Level-peer.Level)) <= 4 && actor.Size+peer.Size <= 5 {
		if roll() < min(.8, max(0, .1+(a.Sociability+b.Sociability)*.2+min(wa, wb)*.35-hostile*.6)) {
			return share()
		}
	}
	risk := .15
	if priceRoll(key+":can_win:0") >= actor.chance(peer, ab.Fear) {
		risk = .65
	}
	if roll() < min(.85, a.Caution*risk+boundedTrait(ab.Fear/30)*.4+hostile*a.Caution*.2) {
		return "leave"
	}
	shortage := math.Sqrt(boundedTrait((pressure - 1) / 2))
	contest := shortage * (.3 + a.Ambition*.35 + a.Assertiveness*.4 + boundedTrait(ab.Hostility/30)*.25 - a.Empathy*.12 - a.Caution*.1 - max(0, wa)*.6)
	if roll() < min(.85, max(0, contest))*restraint(da, a) && c.PVP {
		cost := 0.
		if !p.MutualWar {
			switch {
			case peer.Karma:
				cost = 1
			case actor.Karma:
			case actor.Flagged:
				cost = b.Caution * .1
			default:
				cost = .2 + b.Caution*.4
			}
		}
		odds := .45 + b.Assertiveness*.4 + boundedTrait(ba.Hostility/30)*.6 - b.Caution*.15 - b.Resilience*.1 - b.Empathy*.22 - max(0, wb)*.7 - boundedTrait(ba.Fear/30)*.5
		if roll() < min(.8, max(0, odds))*restraint(db, b)*(1-cost) {
			return "dispute"
		}
	}
	return share()
}
func (c CampContest) Decide() CampDecision {
	a := c.Arrival
	out := CampDecision{Action: "coexist"}
	total := 0.
	for _, n := range c.Spawns {
		total += float64(max(1, n))
	}
	count, ok := c.Spawns[a.NPC]
	if !ok {
		return out
	}
	fraction := float64(max(1, count)) / total
	capacity := max(1, c.Capacity*fraction)
	left := float64(a.Hunters) + c.Untargeted*fraction
	var stronger, weaker, met []CampPeer
	others := 0
	for _, p := range c.Peers {
		if p.NPC != a.NPC || p.Key == a.Key {
			continue
		}
		left += float64(p.Hunters)
		others++
		if p.Hot {
			continue
		}
		met = append(met, p)
		switch a.verdict(p.CampUnit) {
		case -1:
			stronger = append(stronger, p)
		case 1:
			if !p.Party {
				weaker = append(weaker, p)
			}
		}
	}
	out.Pressure = left / capacity
	if out.Pressure <= 1 {
		return out
	}
	key := fmt.Sprintf("spot_contest:%s:%s:%d", c.Spot, a.Key, c.Step)
	stay := func(reason string, peer int64) CampDecision {
		out.Action, out.Reason, out.Peer = "stay", reason, peer
		return out
	}
	avoid := func(reason string) CampDecision {
		out.Displaced = nil
		if c.Hold != "" {
			return stay(c.Hold, 0)
		}
		out.Action, out.Reason = "avoid", reason
		return out
	}
	if others == 0 && c.Untargeted <= 0 {
		return stay("first_come", 0)
	}
	reply := func(p CampPeer, reverse bool) string { return c.answer(p, reverse, left/capacity, key+":"+p.Key) }
	if len(stronger) > 4 {
		return avoid("outmatched")
	}
	slices.SortFunc(stronger, func(x, y CampPeer) int {
		return cmp.Or(cmp.Compare(y.People, x.People), cmp.Compare(y.rank(), x.rank()), cmp.Compare(x.Key, y.Key))
	})
	for _, p := range stronger {
		if p.friendly(a) {
			continue
		}
		switch reply(p, false) {
		case "share":
			return stay("tolerated", p.ID)
		case "dispute":
			return stay("pvp", p.ID)
		}
		return avoid("outmatched")
	}
	slices.SortFunc(weaker, func(x, y CampPeer) int {
		return cmp.Or(cmp.Compare(x.People, y.People), cmp.Compare(x.rank(), y.rank()), cmp.Compare(x.Key, y.Key))
	})
	freed, stood, dispute := 0, false, int64(0)
	for _, p := range weaker[:min(8, len(weaker))] {
		if left <= capacity {
			break
		}
		if !p.Ready || p.friendly(a) || priceRoll(key+":displace:"+p.Key) >= a.chance(p.CampUnit, p.TowardPeer.Fear) {
			continue
		}
		answer := reply(p, true)
		if answer == "leave" {
			out.Displaced = append(out.Displaced, p.ID)
			left -= float64(p.Hunters)
			freed += p.Hunters
			continue
		}
		stood = true
		if answer == "dispute" {
			dispute = p.ID
			break
		}
	}
	if stood || len(out.Displaced) > 0 {
		if freed < a.Hunters && left/capacity > a.tolerance() && (!stood || left/capacity >= 2) {
			return avoid("outmatched")
		}
		if dispute > 0 {
			return stay("pvp", dispute)
		}
		return stay("stronger", 0)
	}
	slices.SortFunc(met, func(x, y CampPeer) int {
		return cmp.Or(cmp.Compare(priceRoll(key+":"+x.Key), priceRoll(key+":"+y.Key)), cmp.Compare(x.Key, y.Key))
	})
	var first *CampPeer
	for _, p := range met[:min(4, len(met))] {
		if !p.Ready {
			continue
		}
		if p.friendly(a) {
			if out.Pressure < 2 {
				return stay("friendly_share", 0)
			}
		} else if first == nil {
			first = &p
		}
	}
	if first != nil {
		switch reply(*first, false) {
		case "share":
			return stay("shared", 0)
		case "dispute":
			return stay("pvp", first.ID)
		}
	}
	if out.Pressure >= 2 {
		return avoid("crowded")
	}
	return avoid("even")
}
