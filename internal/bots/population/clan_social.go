// Adapted from L2Solo a09aef1 ClanSocialPolicy. One writer per clan snapshot.
// Reputation influences decisions but never grants combat permission.
package population

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

const clanHour int64 = 3600000
const clanDay = 24 * clanHour

type clanWeight struct {
	harm, trust, fear float64
	days              int64
}

var clanEvents = map[string]clanWeight{
	"mob_contested": {2, -1, 0, 1}, "attacked": {6, -4, 0, 3}, "killed": {12, -8, 4, 7},
	"aided_opponent": {4, -3, 0, 3}, "hunted_together": {0, 1, 0, 7}, "helped_in_combat": {-2, 4, 0, 7},
	"healed": {-1, 2, 0, 7}, "resurrected": {-3, 5, 0, 7}, "resources_received": {-1, 2, 0, 7},
}

type ClanIncident struct {
	Key, Episode, Type, Responsibility                       string
	At, Source, Target, SourceClan, TargetClan, TargetLeader int64
	Significant, AuthorizedWar, TargetLeft                   bool
}
type Discipline struct {
	Stage                                            string
	Score                                            float64
	At, StageAt, LastOffense, WarningAt, ProbationAt int64
}

func (d Discipline) update(harm float64, at int64, t Traits) Discipline {
	if d.Stage == "" {
		d.Stage = "clear"
		d.StageAt = at
	}
	if d.Stage == "expelled" {
		return d
	}
	d.Score *= socialDecay(float64(at-d.At), float64(7*clanDay))
	d.At = at
	if harm <= 0 {
		d.Score = max(0, d.Score+max(-1, harm))
		if d.Score < 3 && at-d.LastOffense >= clanDay {
			d.Stage = "clear"
			d.StageAt = at
		}
		return d
	}
	if d.LastOffense > 0 && at-d.LastOffense < clanHour/2 {
		return d
	}
	d.Score = min(100, d.Score+harm)
	d.LastOffense = at
	tolerance := 12 + 4*(t.Empathy-t.Assertiveness)
	before := d.Stage
	switch {
	case before == "clear" && d.Score >= 4:
		d.Stage = "concern"
	case before == "concern" && d.Score >= tolerance:
		d.Stage = "warned"
		d.WarningAt = at
	case before == "warned" && d.Score >= tolerance+6 && at-d.StageAt >= clanHour:
		d.Stage = "probation"
		d.ProbationAt = at
	case before == "probation" && d.Score >= tolerance+12 && at-d.StageAt >= clanHour:
		d.Stage = "expulsion_pending"
	}
	if before != d.Stage {
		d.StageAt = at
	}
	return d
}

type ClanReport struct {
	Episode           string
	Help              bool
	Subject, Clan, At int64
	Severity, Weight  float64
}
type ClanRelation struct {
	ID, At, HalfLife int64
	Feelings
	Stance     string
	Discipline Discipline
	Reports    []ClanReport
	Reasons    []SocialReason
	BudgetAt   int64
	Help, Harm float64
}

func (r ClanRelation) read(at int64) ClanRelation {
	if r.HalfLife <= 0 {
		return ClanRelation{Stance: "neutral"}
	}
	factor := socialDecay(float64(at-r.At), float64(r.HalfLife))
	r.Trust *= factor
	r.Hostility *= factor
	r.Fear *= factor
	r.Familiarity *= factor
	if r.Discipline.Stage != "" {
		r.Discipline = r.Discipline.update(0, at, Traits{})
	}
	return r
}
func (r ClanRelation) stance() string {
	switch {
	case r.Hostility >= 30 || r.Stance == "hostile" && r.Hostility >= 18:
		return "hostile"
	case r.Hostility < 10 && (r.Trust >= 12 || r.Stance == "friendly" && r.Trust >= 6):
		return "friendly"
	case r.Hostility >= 6 || r.Trust <= -6:
		return "wary"
	default:
		return "neutral"
	}
}

type ClanReceipt struct {
	Key string
	At  int64
}
type ClanMemory struct {
	Clan, Revision, ReplayFloor int64
	Characters, Clans           []ClanRelation
	Recent                      []ClanReceipt
}

func NewClanMemory(id int64) *ClanMemory { return &ClanMemory{Clan: id, ReplayFloor: -1} }
func findRelation(rows []ClanRelation, id int64) ClanRelation {
	for _, r := range rows {
		if r.ID == id {
			return r
		}
	}
	return ClanRelation{ID: id}
}
func putRelation(rows []ClanRelation, r ClanRelation, limit int) []ClanRelation {
	i := slices.IndexFunc(rows, func(old ClanRelation) bool { return old.ID == r.ID })
	if i >= 0 {
		rows[i] = r
	} else {
		rows = append(rows, r)
	}
	priority := func(x ClanRelation) int {
		if x.Discipline.Stage != "" && x.Discipline.Stage != "clear" {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b ClanRelation) int {
		return cmp.Or(cmp.Compare(priority(b), priority(a)), cmp.Compare(max(math.Abs(b.Trust), b.Hostility), max(math.Abs(a.Trust), a.Hostility)), cmp.Compare(b.At, a.At))
	})
	return rows[:min(limit, len(rows))]
}
func (r ClanRelation) apply(e ClanIncident, w clanWeight, scale float64, internal bool, t Traits) ClanRelation {
	at := max(r.At, e.At)
	if r.HalfLife == 0 {
		r.HalfLife = w.days * clanDay
		r.BudgetAt = at
	}
	r = r.read(at)
	r.At = at
	help := w.trust > 0
	severity := max(w.trust, w.harm)
	r.Reports = slices.DeleteFunc(r.Reports, func(x ClanReport) bool { return at-x.At >= 3*clanDay })
	prior := -1
	repeat := 1.
	for i, x := range r.Reports {
		if x.Help != help {
			continue
		}
		if x.Episode == e.Episode {
			prior = i
			break
		}
		if x.Subject == e.Target && at-x.At < clanHour {
			repeat = .25
		}
	}
	inc := severity
	if prior >= 0 {
		inc = max(0, severity-r.Reports[prior].Severity)
		repeat = 1
	}
	if at-r.BudgetAt >= clanDay {
		r.Help, r.Harm, r.BudgetAt = 0, 0, at
	}
	spent, limit := &r.Harm, 24.
	if help {
		spent, limit = &r.Help, 6
	}
	credit := min(inc*scale*repeat, max(0, limit-*spent))
	*spent += credit
	if prior >= 0 {
		x := &r.Reports[prior]
		x.Severity = max(x.Severity, severity)
		x.Weight += credit
	} else {
		r.addReport(ClanReport{e.Episode, help, e.Target, e.TargetClan, e.At, severity, credit})
	}
	if credit <= 0 {
		return r
	}
	amount := credit / severity
	r.Trust = min(100, max(-100, r.Trust+w.trust*amount))
	r.Hostility = min(100, max(0, r.Hostility+w.harm*amount))
	r.Fear = min(100, r.Fear+w.fear*amount)
	r.Familiarity = min(100, r.Familiarity+amount)
	r.HalfLife = max(r.HalfLife, w.days*clanDay)
	r.note(e.Type, e.At)
	if internal && !e.TargetLeft {
		if help {
			credit = -credit
		}
		r.Discipline = r.Discipline.update(credit, e.At, t)
	}
	return r
}
func (r *ClanRelation) addReport(x ClanReport) {
	r.Reports = append(r.Reports, x)
	if len(r.Reports) > 8 {
		r.Reports = r.Reports[1:]
	}
}
func (r *ClanRelation) note(kind string, at int64) {
	r.Reasons = append([]SocialReason{{kind, at}}, r.Reasons...)
	r.Reasons = r.Reasons[:min(3, len(r.Reasons))]
	r.Stance = r.stance()
}
func (m *ClanMemory) accept(key string, at, now int64) bool {
	if m.Clan <= 0 || at < 0 || at > now || at <= m.ReplayFloor || now-at > 7*clanDay || slices.ContainsFunc(m.Recent, func(r ClanReceipt) bool { return r.Key == key }) {
		return false
	}
	m.Recent = append(m.Recent, ClanReceipt{key, at})
	slices.SortStableFunc(m.Recent, func(a, b ClanReceipt) int { return cmp.Compare(b.At, a.At) })
	if len(m.Recent) > 256 {
		m.ReplayFloor = max(m.ReplayFloor, m.Recent[256].At)
		m.Recent = slices.DeleteFunc(m.Recent, func(r ClanReceipt) bool { return r.At <= m.ReplayFloor })
	}
	m.Revision++
	return true
}

// Record uses the observer as source and the actor being assessed as target.
// AuthorizedWar must come from the server's ruling at the time of the event.
func (m *ClanMemory) Record(e ClanIncident, now int64, leader *Traits) bool {
	w, ok := clanEvents[e.Type]
	if !ok || !socialKey.MatchString(e.Key) || !socialKey.MatchString(e.Episode) || e.Source <= 0 || e.Target <= 0 || e.Source == e.Target || e.SourceClan < 0 || e.TargetClan < 0 {
		return false
	}
	own, seen := e.TargetClan == m.Clan, e.SourceClan == m.Clan
	help := w.trust > 0
	if !own && !seen || !help && e.AuthorizedWar || !e.Significant && (e.Type == "aided_opponent" || help && e.Type != "hunted_together") {
		return false
	}
	if !slices.Contains([]string{"aggression", "provoked", "unknown", "cooperation", "defense"}, e.Responsibility) {
		return false
	}
	scale := 1.
	if !help {
		switch e.Responsibility {
		case "provoked":
			scale = .4
		case "aggression":
		default:
			return false
		}
	} else if own && !seen {
		scale = .5
	}
	if !m.accept(e.Key, e.At, now) {
		return false
	}
	t := Traits{Empathy: .5, Assertiveness: .5}
	if leader != nil {
		t = *leader
	}
	row := findRelation(m.Characters, e.Target).apply(e, w, scale, own, t)
	m.Characters = putRelation(m.Characters, row, 128)
	if seen && !own && e.TargetClan > 0 {
		subjects := map[int64]bool{}
		episodes := map[string]bool{}
		for _, r := range m.Characters {
			for _, x := range r.Reports {
				if x.Help == help && x.Clan == e.TargetClan && e.At-x.At < 3*clanDay {
					subjects[x.Subject] = true
					episodes[x.Episode] = true
				}
			}
		}
		if e.Target == e.TargetLeader || len(subjects) >= 2 && len(episodes) >= 2 {
			collective := findRelation(m.Clans, e.TargetClan).apply(e, w, scale*.35, false, t)
			m.Clans = putRelation(m.Clans, collective, 32)
		}
	}
	return true
}
func (m *ClanMemory) CastleAssault(attacker, owner, castle, start, at int64) bool {
	if attacker <= 0 || owner <= 0 || owner == attacker || castle <= 0 || m.Clan != owner && m.Clan != attacker {
		return false
	}
	key := fmt.Sprintf("siege:%d:%d:%d:%d", castle, start, attacker, owner)
	if !m.accept(key, at, at) {
		return false
	}
	target, harm := owner, 12.
	if m.Clan == owner {
		target, harm = attacker, 24
	}
	r := findRelation(m.Clans, target)
	clock := max(at, r.At)
	if r.HalfLife > 0 {
		r = r.read(clock)
	}
	r.HalfLife = 7 * clanDay
	r.At = clock
	r.Trust = max(-100, r.Trust-harm/2)
	r.Hostility = min(100, r.Hostility+harm)
	r.Familiarity = min(100, r.Familiarity+1)
	if m.Clan == owner {
		r.addReport(ClanReport{key, false, 0, attacker, at, harm, harm})
	}
	r.note("castle_assault", at)
	m.Clans = putRelation(m.Clans, r, 32)
	return true
}
func (m *ClanMemory) Stance(other, at int64) string {
	return findRelation(m.Clans, other).read(at).stance()
}
func (m *ClanMemory) Effective(id, clan, at int64, p, impression Feelings) Feelings {
	if m == nil {
		return p
	}
	a, b := findRelation(m.Characters, id).read(at), findRelation(m.Clans, clan).read(at)
	weight := .5
	if p.Trust >= 5 {
		weight = .2
	}
	adjust := func(base, x, y, z, low float64) float64 {
		return min(100, max(low, base+weight*min(100, max(-100, x+y+z))))
	}
	p.Trust = adjust(p.Trust, a.Trust, b.Trust, impression.Trust, -100)
	p.Hostility = adjust(p.Hostility, a.Hostility, b.Hostility, impression.Hostility, 0)
	p.Fear = adjust(p.Fear, a.Fear, b.Fear, impression.Fear, 0)
	return p
}
