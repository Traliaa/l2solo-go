package population

import (
	"cmp"
	"slices"
)

// Alliance formation is a Go extension. L2Solo a09aef1 checks allyId for
// war declarations. Its ClanAllianceService is the level-four trial.
type AllianceSide struct {
	Side   ClanSide
	Leader int64
	Memory *ClanMemory
}
type AllianceOffer struct {
	From, To, Founder, Partner            int64
	FromRevision, ToRevision, WarRevision int64
}

func (a AllianceSide) Offer(b AllianceSide, book WarBook, at int64) (AllianceOffer, bool) {
	x, y := a.Side, b.Side
	pair := book.Between(x.ID, y.ID)
	if x.ID <= 0 || y.ID <= 0 || x.ID == y.ID || a.Leader <= 0 || b.Leader <= 0 || a.Leader == b.Leader ||
		x.Dissolving || y.Dissolving || x.Alliance != 0 || y.Alliance != 0 || pair.Outgoing.Active || pair.Incoming.Active ||
		a.Memory == nil || b.Memory == nil || a.Memory.Clan != x.ID || b.Memory.Clan != y.ID ||
		a.Memory.Stance(y.ID, at) != "friendly" || b.Memory.Stance(x.ID, at) != "friendly" {
		return AllianceOffer{}, false
	}
	return AllianceOffer{x.ID, y.ID, a.Leader, b.Leader, a.Memory.Revision, b.Memory.Revision, pair.Revision()}, true
}

// Form requires both independent leader decisions, the latest pair snapshots
// and an alliance ID reserved by the world. It returns a proposed new pair.
func (o AllianceOffer) Form(a, b AllianceSide, book WarBook, at, id int64, consent map[int64]bool) ([2]ClanSide, bool) {
	current, ok := a.Offer(b, book, at)
	if !ok || id <= 0 || current != o || !consent[o.Founder] || !consent[o.Partner] {
		return [2]ClanSide{}, false
	}
	a.Side.Alliance = id
	b.Side.Alliance = id
	return [2]ClanSide{a.Side, b.Side}, true
}

// Ordinary clan chat assistance from ClanPartyHelp. Call only on receipt or
// readiness changes. The server owns the pending queue and membership lock.
type ClanPlea struct {
	Clan, Requester, Created int64
	Attempts                 int
}
type HelpSpot struct{ Min, Max int }
type HelpGroup struct {
	Group, Spot string
	Members     []int64
	Blocked     bool
}

func (b FieldMember) helper(requester, grouped bool) bool {
	return !b.Hot && !b.Static && !b.Leased && b.HP > 0 && !b.Traveling && !b.Waiting && !b.Duty && !b.Encounter && !b.Unavailable &&
		(requester || !b.Required) && (grouped || !b.Busy && b.Group == "") &&
		(slices.Contains([]string{"hunting", "resting", "party_wait"}, b.Activity) || grouped && b.Activity == "grouped")
}
func (q ClanPlea) Answer(at int64, listening bool, roster []FieldMember, groups []HelpGroup, spots map[string]HelpSpot) (HelpGroup, bool) {
	if !listening || q.Clan <= 0 || q.Requester <= 0 || at < q.Created || at-q.Created >= 600000 || q.Attempts >= 16 {
		return HelpGroup{}, false
	}
	byID := map[int64]FieldMember{}
	var helpers []FieldMember
	for _, b := range roster {
		if b.ID <= 0 || b.Clan != q.Clan {
			continue
		}
		byID[b.ID] = b
		if b.ID != q.Requester && b.helper(false, false) {
			helpers = append(helpers, b)
		}
	}
	r, ok := byID[q.Requester]
	if !ok || !r.helper(true, false) || r.Closed {
		return HelpGroup{}, false
	}
	fits := func(group Party, spot string) bool {
		ground, found := spots[spot]
		if !found || spot == "" {
			return false
		}
		for _, b := range group {
			if b.Level < ground.Min || b.Level > ground.Max+4 {
				return false
			}
		}
		if r.Level < ground.Min || r.Level > ground.Max+4 {
			return false
		}
		// The request is explicit, so do not roll the background party intent.
		level := group.Leader().Level
		return r.Level >= level-4 && r.Level <= level+4 && group.sharesWith(r.Level)
	}
	tried := 0
	for _, g := range groups {
		if g.Blocked || g.Group == "" || len(g.Members) == 0 || len(g.Members) >= 5 {
			continue
		}
		var party Party
		for i, id := range g.Members {
			m, found := byID[id]
			if !found || m.Group != g.Group || !m.helper(false, true) || slices.Contains(g.Members[:i], id) {
				break
			}
			party = append(party, m.PartyCandidate)
		}
		if len(party) != len(g.Members) {
			continue
		}
		if fits(party, g.Spot) {
			g.Members = append(slices.Clone(g.Members), q.Requester)
			return g, true
		}
		tried++
		if tried >= 8 {
			break
		}
	}
	gap := func(b FieldMember) int { return max(b.Level, r.Level) - min(b.Level, r.Level) }
	slices.SortStableFunc(helpers, func(a, b FieldMember) int { return cmp.Compare(gap(a), gap(b)) })
	for _, h := range helpers {
		for _, spot := range []string{h.Spot, r.Spot} {
			if fits(Party{h.PartyCandidate}, spot) {
				return HelpGroup{Spot: spot, Members: []int64{h.ID, q.Requester}}, true
			}
		}
	}
	return HelpGroup{}, false
}

// Observe takes witnessed sightings only. No global position lookup.
func (v *WarReview) Observe(at int64, roster []FieldMember, sightings []Sighting) {
	v.Available, v.Ready = 0, 0
	for _, b := range roster {
		if b.Clan != v.Own.ID {
			continue
		}
		if b.ready(false) {
			v.Available++
		}
		if b.ready(true) {
			v.Ready++
		}
	}
	var intel []Sighting
	for _, s := range slices.Concat(v.Intel, sightings) {
		if s.Enemy <= 0 || s.Enemy == v.Own.ID || !s.fresh(at) || s.Count <= 0 {
			continue
		}
		s.Count = min(s.Count, 18)
		i := slices.IndexFunc(intel, func(x Sighting) bool { return x.Enemy == s.Enemy && x.Spot == s.Spot })
		if i < 0 {
			intel = append(intel, s)
		} else if s.At >= intel[i].At {
			intel[i] = s
		}
	}
	weight := func(s Sighting) float64 {
		score := 0.
		if v.Book.Between(v.Own.ID, s.Enemy).Mutual() {
			score = 1000
		}
		if v.Memory != nil && v.Memory.Clan == v.Own.ID {
			score += findRelation(v.Memory.Clans, s.Enemy).Hostility
		}
		return score
	}
	slices.SortStableFunc(intel, func(a, b Sighting) int { return cmp.Or(cmp.Compare(weight(b), weight(a)), cmp.Compare(b.At, a.At)) })
	v.Intel = intel[:min(12, len(intel))]
}

// Preferred proposes the most trusted eligible partner from this leader's
// point of view. Two reciprocal selections supply consent for autonomous clans.
func (a AllianceSide) Preferred(sides []AllianceSide, book WarBook, at int64) (AllianceOffer, bool) {
	var best AllianceOffer
	trust := 0.
	for _, b := range sides {
		offer, ok := a.Offer(b, book, at)
		if !ok {
			continue
		}
		score := findRelation(a.Memory.Clans, b.Side.ID).read(at).Trust
		if score > trust || score == trust && offer.To < best.To {
			best, trust = offer, score
		}
	}
	return best, best.To > 0
}
func (a AllianceSide) AutoAlliance(sides []AllianceSide, book WarBook, at, id int64) ([2]ClanSide, bool) {
	offer, ok := a.Preferred(sides, book, at)
	if ok && offer.From < offer.To {
		for _, b := range sides {
			if b.Side.ID != offer.To {
				continue
			}
			reverse, matched := b.Preferred(sides, book, at)
			if matched && reverse.To == offer.From {
				return offer.Form(a, b, book, at, id, map[int64]bool{a.Leader: true, b.Leader: true})
			}
		}
	}
	return [2]ClanSide{}, false
}

// CampRelation combines firsthand feelings with clan memory only once.
// Confirmation of a dispute, not this forecast, may generate a new incident.
func (v WarBook) CampRelation(a, b CampUnit, ma, mb *ClanMemory, ab, ba Feelings, at int64) CampPeer {
	p := CampPeer{CampUnit: b, Ready: true, TowardPeer: ab, TowardArrival: ba, MutualWar: v.Between(a.Clan, b.Clan).Mutual()}
	if ma != nil && ma.Clan == a.Clan {
		p.TowardPeer = ma.Effective(b.ID, b.Clan, at, ab, Feelings{})
		p.ArrivalStage = findRelation(ma.Characters, a.ID).read(at).Discipline.Stage
	}
	if mb != nil && mb.Clan == b.Clan {
		p.TowardArrival = mb.Effective(a.ID, a.Clan, at, ba, Feelings{})
		p.PeerStage = findRelation(mb.Characters, b.ID).read(at).Discipline.Stage
	}
	return p
}
