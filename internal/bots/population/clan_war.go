// L2Solo a09aef1 ClanWarRules, ClanWarPolicy, ClanWarView and ClanWarDirector.
// The world confirms a proposal with a versioned row. Intent is not attack permission.
package population

import (
	"cmp"
	"math"
	"slices"
)

type ClanSide struct {
	ID, Alliance   int64
	Members, Level int
	Dissolving     bool
}
type WarRow struct {
	From, To, Revision, DeclaredAt int64
	Active                         bool
}
type WarPair struct{ Outgoing, Incoming WarRow }

func (w WarPair) Mutual() bool    { return w.Outgoing.Active && w.Incoming.Active }
func (w WarPair) Revision() int64 { return max(w.Outgoing.Revision, w.Incoming.Revision) }

type WarBook []WarRow

func (b *WarBook) Confirm(row WarRow) bool {
	if row.From <= 0 || row.To <= 0 || row.From == row.To || row.Revision <= 0 {
		return false
	}
	for i, r := range *b {
		if r.From == row.From && r.To == row.To {
			if row.Revision <= r.Revision {
				return false
			}
			(*b)[i] = row
			return true
		}
	}
	*b = append(*b, row)
	return true
}
func (b WarBook) Between(from, to int64) WarPair {
	var p WarPair
	for _, r := range b {
		if r.From == from && r.To == to {
			p.Outgoing = r
		}
		if r.From == to && r.To == from {
			p.Incoming = r
		}
	}
	return p
}
func (s ClanSide) refusal(reply bool) string {
	switch {
	case s.Dissolving:
		return "clan_dissolving"
	case s.Level < 3:
		return "clan_level"
	case !reply && s.Members < 15:
		return "clan_members"
	}
	return ""
}
func (s ClanSide) declaration(other ClanSide, count int, reply bool) string {
	switch {
	case s.ID <= 0 || other.ID <= 0:
		return "clan_not_found"
	case s.ID == other.ID:
		return "own_clan"
	case s.Alliance > 0 && s.Alliance == other.Alliance:
		return "same_alliance"
	}
	if reason := cmp.Or(s.refusal(false), other.refusal(reply)); reason != "" {
		return reason
	}
	if count >= 30 {
		return "war_limit"
	}
	return ""
}

type WarGrievance struct {
	Hostility, Threshold float64
	Episodes             int
	Last                 int64
	Ready                bool
}

func (m *ClanMemory) Grievance(enemy, at int64, t Traits) WarGrievance {
	g := WarGrievance{Threshold: 25 + 5*(boundedTrait(t.Caution)-boundedTrait(t.Assertiveness))}
	if m == nil {
		return g
	}
	r := findRelation(m.Clans, enemy)
	if r.HalfLife <= 0 {
		return g
	}
	g.Hostility = r.read(at).Hostility
	seen := map[string]bool{}
	add := func(x ClanReport) {
		if !x.Help && x.Weight > 0 && x.Clan == enemy && x.At <= at && at-x.At < 3*clanDay {
			seen[x.Episode] = true
			g.Last = max(g.Last, x.At)
		}
	}
	for _, x := range r.Reports {
		add(x)
	}
	for _, a := range m.Characters {
		for _, x := range a.Reports {
			add(x)
		}
	}
	g.Episodes = len(seen)
	g.Ready = g.Episodes >= 3 && g.Hostility >= g.Threshold
	return g
}

type WarPressure struct {
	Losses, Kills, Victims int
	CombatAt               int64
}

func resolveWill(t Traits) float64 {
	return boundedTrait(t.Assertiveness)*.45 + boundedTrait(t.Commitment)*.3 + boundedTrait(t.Ambition)*.25 - boundedTrait(t.Caution)*.4
}
func acceptsWar(t Traits, own, enemy int, hostility float64) bool {
	return own >= 3 && float64(enemy) <= float64(own)*1.75 && resolveWill(t)+min(.4, hostility/100) >= .35
}
func (p WarPressure) response(t Traits, members, ready int, mutual bool) string {
	if p.Losses < 3 || p.Victims < 3 {
		return ""
	}
	crushed := (p.Victims >= max(6, (members+1)/2) || p.Losses >= max(12, members)) && p.Losses >= max(1, p.Kills)*3
	resolve := resolveWill(t) - float64(p.Victims)/float64(max(1, members))*.5 + float64(p.Kills-p.Losses)/float64(max(p.Losses, p.Kills, 1))*.3
	if !mutual || crushed || ready < 3 || resolve < .3 {
		return "withdraw"
	}
	return "counterattack"
}

type WarPause struct{ Until, WithdrawnAt, IncomingRevision int64 }

func (p WarPause) allows(at int64, in WarRow) bool {
	return at >= p.Until || in.Active && (in.DeclaredAt > p.WithdrawnAt || in.Revision > p.IncomingRevision)
}

type Sighting struct {
	Enemy, At int64
	Spot      string
	Count     int
}

func (s Sighting) fresh(at int64) bool { return s.Spot != "" && at >= s.At && at-s.At < 15*60000 }

type WarDecision struct {
	Action, Reason                                       string
	Enemy, ExpectedRevision, Counterattack, CounterUntil int64
}
type WarReview struct {
	Own     ClanSide
	Targets []ClanSide
	Memory  *ClanMemory
	Book    WarBook
	Pauses  map[int64]WarPause
	// Pressure covers the last hour, counting distinct victims.
	Pressure         map[int64]WarPressure
	Intel            []Sighting
	Available, Ready int // cold members and all ready members respectively
	NextAt           int64
}

func (v WarReview) Decide(at int64, t Traits) WarDecision {
	own := v.Own
	var d WarDecision
	if own.ID <= 0 || at < v.NextAt || v.Memory != nil && v.Memory.Clan != own.ID {
		return d
	}
	targets := map[int64]ClanSide{}
	responses := map[int64]string{}
	grievances := map[int64]WarGrievance{}
	count := 0
	for _, r := range v.Book {
		if r.From == own.ID && r.Active {
			count++
		}
	}
	worst, counter := 0, 0
	choose := func(action, reason string, id int64) {
		d.Action, d.Reason, d.Enemy, d.ExpectedRevision = action, reason, id, v.Book.Between(own.ID, id).Revision()
	}
	for _, enemy := range v.Targets {
		id := enemy.ID
		targets[id] = enemy
		g := v.Memory.Grievance(id, at, t)
		grievances[id] = g
		w := v.Book.Between(own.ID, id)
		p := v.Pressure[id]
		if !w.Incoming.Active && !w.Outgoing.Active || p.CombatAt > at || at-p.CombatAt >= clanHour {
			continue
		}
		action := p.response(t, own.Members, v.Ready, w.Mutual())
		responses[id] = action
		if action == "withdraw" && w.Outgoing.Active && p.Losses > worst {
			choose("withdraw", "war_casualties", id)
			worst = p.Losses
		}
		if action == "counterattack" && p.Losses > counter {
			d.Counterattack = id
			d.CounterUntil = p.CombatAt + clanHour
			counter = p.Losses
		}
	}
	if worst > 0 {
		d.Counterattack = 0
		d.CounterUntil = 0
		return d
	}
	for _, r := range v.Book {
		if !r.Active || r.To != own.ID || v.Book.Between(own.ID, r.From).Outgoing.Active || responses[r.From] == "withdraw" || !v.Pauses[r.From].allows(at, r) {
			continue
		}
		if own.declaration(targets[r.From], count, true) != "" {
			continue
		}
		n := 0
		for _, s := range v.Intel {
			if s.Enemy == r.From && s.fresh(at) {
				n = min(18, s.Count)
				break
			}
		}
		if acceptsWar(t, v.Available, n, grievances[r.From].Hostility) {
			choose("declare", "accept_war", r.From)
			return d
		}
	}
	if v.Available >= 3 && v.Memory != nil {
		best := 0.
		for _, r := range v.Memory.Clans {
			id := r.ID
			g := grievances[id]
			if !g.Ready || g.Hostility <= best || responses[id] == "withdraw" || v.Book.Between(own.ID, id).Outgoing.Active || !v.Pauses[id].allows(at, WarRow{}) || own.declaration(targets[id], count, false) != "" {
				continue
			}
			best = g.Hostility
			choose("declare", "repeated_clan_aggression", id)
		}
		if d.Action != "" {
			return d
		}
	}
	for _, r := range v.Book {
		if !r.Active || r.From != own.ID || targets[r.To].ID == 0 {
			continue
		}
		if at-max(r.DeclaredAt, grievances[r.To].Last, v.Pressure[r.To].CombatAt) >= clanHour {
			choose("withdraw", "conflict_cooled", r.To)
			break
		}
	}
	return d
}

// Apply only the server's accepted transition. A withdrawal pauses this
// opponent alone, and a newer incoming declaration can end the pause.
func (v *WarReview) Confirm(d WarDecision, r WarRow, at int64) bool {
	if d.Action != "withdraw" && d.Action != "declare" || r.From != v.Own.ID || r.To != d.Enemy || r.Active != (d.Action == "declare") {
		return false
	}
	pair := v.Book.Between(r.From, r.To)
	if pair.Revision() != d.ExpectedRevision || r.Revision <= pair.Revision() || !v.Book.Confirm(r) {
		return false
	}
	if !r.Active {
		if v.Pauses == nil {
			v.Pauses = map[int64]WarPause{}
		}
		v.Pauses[r.To] = WarPause{at + 6*clanHour, at, pair.Incoming.Revision}
	}
	v.NextAt = at + 60000
	return true
}

type FieldMember struct {
	ClanBot
	HP, MaxHP, MP, MaxMP                           float64
	Activity, Group, Spot                          string
	Traveling, Encounter, Duty, Unavailable, Karma bool
}

func (b FieldMember) ready(hot bool) bool {
	return b.ID > 0 && !b.Static && (!b.Hot || hot) && !b.Traveling && !b.Encounter && !b.Duty && !b.Unavailable && !b.Karma && !b.Waiting &&
		slices.Contains([]string{"hunting", "grouped", "resting", "party_wait"}, b.Activity) && b.HP >= max(1, b.MaxHP*.7) && b.MP >= max(0, b.MaxMP*.35)
}
func warRoster(free []FieldMember) []int64 {
	free = slices.Clone(free)
	slices.SortStableFunc(free, func(a, b FieldMember) int { return cmp.Compare(b.Level, a.Level) })
	rank := func(role string) int {
		if role == "buffer" {
			return 0
		}
		if role == "tank" {
			return 1
		}
		return 2
	}
	for _, h := range free {
		if h.Role != "healer" {
			continue
		}
		var pool []FieldMember
		for _, b := range free {
			if b.ID != h.ID && math.Abs(float64(b.Level-h.Level)) <= 8 {
				pool = append(pool, b)
			}
		}
		slices.SortStableFunc(pool, func(a, b FieldMember) int { return cmp.Compare(rank(a.Role), rank(b.Role)) })
		ids := []int64{h.ID}
		fighters := 0
		for _, b := range pool[:min(8, len(pool))] {
			ids = append(ids, b.ID)
			if b.Role != "healer" && b.Role != "buffer" {
				fighters++
			}
		}
		if fighters >= 2 {
			return ids
		}
	}
	return nil
}

type WarOperation struct {
	Group                string
	ClearSince           int64
	Kind, Home           string
	Clan, Enemy, Expires int64
	Spot                 string
	Members              []int64
}

func (v WarReview) Assemble(at, next int64, active int, already bool, roster []FieldMember, d WarDecision, groups ...HelpGroup) (WarOperation, string) {
	var op WarOperation
	if active >= 4 {
		return op, "operation_capacity"
	}
	if already {
		return op, "operation_active"
	}
	if at < next {
		return op, "operation_cooldown"
	}
	for _, s := range v.Intel {
		if !s.fresh(at) || !v.Book.Between(v.Own.ID, s.Enemy).Mutual() || d.Action == "withdraw" && d.Enemy == s.Enemy {
			continue
		}
		if op.Enemy == 0 || d.Counterattack == s.Enemy && at < d.CounterUntil {
			op = WarOperation{Clan: v.Own.ID, Enemy: s.Enemy, Spot: s.Spot, Expires: at + 15*60000}
		}
		if op.Enemy == d.Counterattack && at < d.CounterUntil {
			break
		}
	}
	if op.Enemy == 0 {
		return op, "no_fresh_intel"
	}
	var free []FieldMember
	seen := map[int64]bool{}
	for _, b := range roster {
		if b.Clan == op.Clan && b.ready(false) && !b.Busy && b.Group == "" && !seen[b.ID] {
			free = append(free, b)
			seen[b.ID] = true
		}
	}
	for _, g := range groups {
		if g.Blocked || g.Group == "" || len(g.Members) < 3 || len(g.Members) > 9 {
			continue
		}
		healer, fighters, ready := false, 0, 0
		for i, id := range g.Members {
			if slices.Contains(g.Members[:i], id) {
				break
			}
			for _, b := range roster {
				if b.ID != id || b.Clan != op.Clan || b.Group != g.Group || !b.ready(false) {
					continue
				}
				ready++
				if b.Role == "healer" {
					healer = true
				} else if b.Role != "buffer" {
					fighters++
				}
				break
			}
		}
		if ready == len(g.Members) && healer && fighters >= 2 {
			op.Group = g.Group
			op.Members = slices.Clone(g.Members)
			break
		}
	}
	if op.Group == "" {
		op.Members = warRoster(free)
	}
	if len(op.Members) == 0 {
		return WarOperation{}, "roster_not_ready"
	}
	op.Kind = "raid_farm"
	for _, b := range roster {
		if b.ID == op.Members[0] {
			op.Home = b.Spot
		}
		if b.Clan == op.Clan && b.ready(false) && b.Spot == op.Spot {
			op.Kind = "defend_spot"
		}
	}
	return op, ""
}
func (o WarOperation) Outcome(book WarBook, states map[int64]FieldMember, at int64) string {
	if !book.Between(o.Clan, o.Enemy).Mutual() {
		return "war_ended"
	}
	losses := 0
	for _, id := range o.Members {
		b, ok := states[id]
		if !ok || b.Clan != o.Clan {
			return "roster_changed"
		}
		if b.HP <= 0 {
			losses++
		}
	}
	if losses >= max(1, (len(o.Members)+2)/3) {
		return "losses"
	}
	if at >= o.Expires {
		return "time_limit"
	}
	return ""
}

// Step returns the proposed destination and earliest next operation.
// A clear spot is held for one minute before the return trip.
func (o *WarOperation) Step(book WarBook, states map[int64]FieldMember, at int64, arrived, enemies bool, d WarDecision) (destination, reason string, next int64) {
	reason = o.Outcome(book, states, at)
	if reason == "" {
		if !arrived || enemies {
			o.ClearSince = 0
			return o.Spot, "", 0
		}
		if o.ClearSince == 0 {
			o.ClearSince = at
		}
		if at-o.ClearSince < 60000 {
			return o.Spot, "holding", 0
		}
		reason = "spot_cleared"
	}
	delay := int64(600000)
	if d.Counterattack == o.Enemy && at < d.CounterUntil {
		delay = 120000
	}
	return o.Home, reason, at + delay
}
