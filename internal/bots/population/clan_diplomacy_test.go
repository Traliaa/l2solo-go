package population

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
)

func TestClanDiplomacyOriginal(t *testing.T) {
	raw, err := os.ReadFile("testdata/clan_diplomacy.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(rows) != 64 {
		t.Fatal(len(rows))
	}
	memory := NewClanMemory(1)
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-10 }
	for i, line := range rows {
		var c struct {
			Incident                                ClanIncident
			Traits                                  Traits
			Personal, Effective                     Feelings
			Revision                                int64
			Stage, Stance, Response, Action, Reason string
			Episodes                                int
			Hostility                               float64
			Pressure                                WarPressure
			Acceptance                              bool
			Camp                                    CampContest
			Displaced                               []int64
		}
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatal(err)
		}
		e := c.Incident
		memory.Record(e, e.At, &c.Traits)
		effective := memory.Effective(e.Target, 2, e.At, c.Personal, Feelings{})
		row := findRelation(memory.Characters, e.Target).read(e.At)
		if memory.Revision != c.Revision || row.Discipline.Stage != c.Stage || memory.Stance(2, e.At) != c.Stance ||
			!near(effective.Trust, c.Effective.Trust) || !near(effective.Hostility, c.Effective.Hostility) || !near(effective.Fear, c.Effective.Fear) {
			t.Fatalf("case %d: %+v %s want %+v %s", i, effective, row.Discipline.Stage, c.Effective, c.Stage)
		}
		g := memory.Grievance(2, e.At, c.Traits)
		if g.Episodes != c.Episodes || !near(g.Hostility, c.Hostility) || acceptsWar(c.Traits, i%8, i%10, g.Hostility) != c.Acceptance ||
			c.Pressure.response(c.Traits, 15, i%8, i%3 != 0) != c.Response {
			t.Fatalf("case %d: %+v want %d %v", i, g, c.Episodes, c.Hostility)
		}
		d := c.Camp.Decide()
		if d.Action != c.Action || d.Reason != c.Reason || !slices.Equal(d.Displaced, c.Displaced) {
			t.Fatalf("case %d: %+v want %s %s %v", i, d, c.Action, c.Reason, c.Displaced)
		}
	}
}

func TestClanEvidenceAndAlliance(t *testing.T) {
	a, b := NewClanMemory(1), NewClanMemory(2)
	now := int64(1000000000)
	e := ClanIncident{Key: "one", Episode: "fight", Type: "killed", Responsibility: "aggression", At: now, Source: 10, Target: 21, SourceClan: 1, TargetClan: 2}
	if !a.Record(e, now, nil) || a.Record(e, now, nil) || len(a.Clans) != 0 {
		t.Fatal("collective blame")
	}
	e.Key = "two"
	e.Target = 22
	if !a.Record(e, now, nil) || len(a.Clans) != 0 {
		t.Fatal("one episode")
	}
	e.Key = "three"
	e.Episode = "second"
	e.AuthorizedWar = true
	if a.Record(e, now, nil) {
		t.Fatal("war discipline")
	}
	e.AuthorizedWar = false
	if !a.Record(e, now, nil) || len(a.Clans) != 1 {
		t.Fatal("independent witnesses")
	}
	a = NewClanMemory(1)
	for i := 0; i < 12; i++ {
		now += clanDay / 2
		for _, m := range []*ClanMemory{a, b} {
			e := ClanIncident{Key: fmt.Sprint(i), Episode: fmt.Sprint(i), Type: "resurrected", Responsibility: "cooperation", Significant: true, At: now,
				Source: 10 * m.Clan, Target: 10 * (3 - m.Clan), TargetLeader: 10 * (3 - m.Clan), SourceClan: m.Clan, TargetClan: 3 - m.Clan}
			if !m.Record(e, now, nil) {
				t.Fatal(i)
			}
		}
	}
	x := AllianceSide{ClanSide{ID: 1, Members: 20, Level: 5}, 10, a}
	y := AllianceSide{ClanSide{ID: 2, Members: 20, Level: 5}, 20, b}
	sides := []AllianceSide{x, y}
	if auto, ok := x.AutoAlliance(sides, nil, now, 3); !ok || auto[0].Alliance != 3 || auto[1].Alliance != 3 {
		t.Fatal(auto)
	}
	if _, ok := y.AutoAlliance(sides, nil, now, 4); ok {
		t.Fatal("duplicate alliance")
	}
	offer, ok := x.Offer(y, nil, now)
	if !ok {
		t.Fatal("alliance not offered", a.Clans)
	}
	consent := map[int64]bool{10: true}
	if _, ok := offer.Form(x, y, nil, now, 3, consent); ok {
		t.Fatal("one signature")
	}
	consent[20] = true
	pair, ok := offer.Form(x, y, nil, now, 3, consent)
	if !ok || pair[0].declaration(pair[1], 0, false) != "same_alliance" {
		t.Fatal(pair)
	}
	if _, ok := offer.Form(x, y, WarBook{{From: 1, To: 2, Active: true, Revision: 1}}, now, 3, consent); ok {
		t.Fatal("war veto")
	}
	if _, ok := offer.Form(x, y, nil, now+30*clanDay, 3, consent); ok {
		t.Fatal("expired friendship")
	}
	if !a.CastleAssault(2, 1, 7, now, now) || a.CastleAssault(2, 1, 7, now, now) {
		t.Fatal("castle duplicate")
	}
	if _, ok := offer.Form(x, y, nil, now, 3, consent); ok {
		t.Fatal("stale proposal")
	}
}

func fieldTeam() []FieldMember {
	var team []FieldMember
	for _, b := range clanPool() {
		b.Clan = 1
		team = append(team, FieldMember{ClanBot: b, HP: 70, MaxHP: 100, MP: 35, MaxMP: 100, Activity: "hunting", Spot: "home"})
	}
	return team
}

func TestClanWarCycle(t *testing.T) {
	at := int64(1000000000)
	m := NewClanMemory(1)
	m.CastleAssault(2, 1, 7, at, at)
	for i := int64(0); i < 2; i++ {
		e := ClanIncident{Key: fmt.Sprint(i), Episode: fmt.Sprint(i), Type: "killed", Responsibility: "aggression", Source: 10, Target: 20 + i,
			SourceClan: 1, TargetClan: 2, TargetLeader: 20, At: at}
		m.Record(e, at, nil)
	}
	v := WarReview{Own: ClanSide{ID: 1, Level: 3, Members: 15}, Targets: []ClanSide{{ID: 2, Level: 3, Members: 15}}, Memory: m}
	team := fieldTeam()
	v.Observe(at, team, []Sighting{{Enemy: 2, Spot: "home", Count: 4, At: at}})
	traits := Traits{Assertiveness: 1, Ambition: 1, Commitment: 1}
	d := v.Decide(at, traits)
	if d.Reason != "repeated_clan_aggression" || !v.Confirm(d, WarRow{1, 2, 1, at, true}, at) {
		t.Fatal(d)
	}
	if _, reason := v.Assemble(at, 0, 0, false, team, d); reason != "no_fresh_intel" {
		t.Fatal("unilateral war")
	}
	v.Book.Confirm(WarRow{2, 1, 2, at, true})
	if _, reason := v.Assemble(at+900000, 0, 0, false, team, d); reason != "no_fresh_intel" {
		t.Fatal("expired sighting")
	}
	op, reason := v.Assemble(at, 0, 0, false, team, d)
	if reason != "" || op.Kind != "defend_spot" || len(op.Members) != 7 || op.Members[0] != 2 {
		t.Fatal(reason, op)
	}
	states := map[int64]FieldMember{}
	for _, b := range team {
		states[b.ID] = b
	}
	if op.Outcome(v.Book, states, at) != "" || op.Outcome(v.Book, states, at+900000) != "time_limit" {
		t.Fatal(op)
	}
	for _, b := range team[:3] {
		b.HP = 0
		states[b.ID] = b
	}
	if op.Outcome(v.Book, states, at) != "losses" {
		t.Fatal("group losses")
	}
	at += 60000
	v.Pressure = map[int64]WarPressure{2: {Losses: 10, Kills: 1, Victims: 8, CombatAt: at}}
	d = v.Decide(at, traits)
	if d.Reason != "war_casualties" || !v.Confirm(d, WarRow{1, 2, 3, at, false}, at) || v.Book.Confirm(WarRow{1, 2, 1, at, true}) {
		t.Fatal(d)
	}
	if op.Outcome(v.Book, states, at) != "war_ended" {
		t.Fatal("withdrawal")
	}
	v.Pressure = nil
	if v.Decide(at+60000, traits).Action != "" {
		t.Fatal("ceasefire ignored")
	}
	v.Book.Confirm(WarRow{2, 1, 4, at + 1, true})
	if v.Decide(at+60000, traits).Reason != "accept_war" {
		t.Fatal("new declaration")
	}
	if m.Revision != 3 {
		t.Fatal("mutated memory")
	}
}
func TestClanPlea(t *testing.T) {
	p := ClanPlea{Clan: 1, Requester: 1, Created: 1}
	team := fieldTeam()
	spots := map[string]HelpSpot{"home": {55, 56}}
	team[1].Group = "g"
	team[2].Group = "g"
	groups := []HelpGroup{{Group: "g", Spot: "home", Members: []int64{2, 3}}}
	got, ok := p.Answer(2, true, team, groups, spots)
	if !ok || !slices.Equal(got.Members, []int64{2, 3, 1}) {
		t.Fatal(got)
	}
	groups[0].Blocked = true
	got, ok = p.Answer(2, true, team, groups, spots)
	if !ok || !slices.Equal(got.Members, []int64{4, 1}) {
		t.Fatal(got)
	}
	if _, ok := p.Answer(600001, true, team, groups, spots); ok {
		t.Fatal("expired")
	}
	if _, ok := p.Answer(2, false, team, groups, spots); ok {
		t.Fatal("no listener")
	}
}

func TestClanWarDefense(t *testing.T) {
	team := fieldTeam()
	v := WarReview{Own: ClanSide{ID: 1, Level: 3, Members: 18}, Targets: []ClanSide{{ID: 2, Level: 3, Members: 15}},
		Book: WarBook{{1, 2, 1, 100, true}, {2, 1, 2, 200, true}}}
	at := int64(500000)
	states := map[int64]FieldMember{}
	for i := range team {
		team[i].Group = "g"
		states[team[i].ID] = team[i]
	}
	v.Observe(at, team, []Sighting{{Enemy: 2, Spot: "mine", Count: 2, At: at}})
	d := WarDecision{Counterattack: 2, CounterUntil: at + clanHour}
	op, why := v.Assemble(at, 0, 0, false, team, d, HelpGroup{Group: "g", Members: []int64{1, 2, 4}})
	if why != "" || op.Group != "g" || op.Kind != "raid_farm" {
		t.Fatal(why, op)
	}
	if _, reason, _ := op.Step(v.Book, states, at, true, false, d); reason != "holding" {
		t.Fatal(reason)
	}
	if dest, reason, next := op.Step(v.Book, states, at+60000, true, false, d); dest != "home" || reason != "spot_cleared" || next != at+180000 {
		t.Fatal(dest, reason, next)
	}
	if v.Decide(200+clanHour, Traits{}).Reason != "conflict_cooled" {
		t.Fatal("quiet war")
	}
}
