package population

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"testing"
)

type siegeGround struct{ blocked, steep bool }

func (g siegeGround) Floor(_, to SiegePoint) (SiegePoint, bool) {
	if g.steep && to.Y > 20 {
		to.Z += 60
	}
	return to, true
}
func (g siegeGround) Straight(_, _ SiegePoint) bool                  { return !g.blocked }
func (g siegeGround) Visible(_, _ SiegePoint) bool                   { return !g.blocked }
func (g siegeGround) Next(_, _ SiegePoint, _ int) (SiegePoint, bool) { return SiegePoint{}, false }

func TestAssaultReference(t *testing.T) {
	data, err := os.ReadFile("testdata/assault.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	count := 0
	for {
		var row struct {
			I, Melee                                      int
			Owner, Door, Winner, Until                    int64
			HP                                            []int64
			Sides                                         []string
			Multi, Other, Sealed, Engine, Golem, Finished bool
		}
		if err := dec.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		count++
		b := SiegeBattle{Start: 1, End: 1000, Owner: row.Owner, OriginalOwner: row.Owner, Registrations: map[int64]string{7: "attacker"},
			Orders: map[int64]SiegeOrder{7: {Clan: 7}}, Flags: map[int64]SiegeStructure{7: {HP: 10}},
			Doors:      map[int64]SiegeStructure{1: {HP: row.HP[0], MaxHP: row.HP[0]}, 2: {HP: row.HP[1], MaxHP: row.HP[1]}},
			Approaches: []AssaultRoute{{Door: 1, Outside: SiegePoint{X: 300}}, {Door: 2, Outside: SiegePoint{X: 2200}}},
			Artifacts:  []SiegeArtifact{{ID: 21}}, Seals: map[int64]int64{21: 7}}
		if row.Multi {
			b.Artifacts = append(b.Artifacts, SiegeArtifact{ID: 22})
		}
		if row.Sealed {
			b.Seals[22] = 7
		}
		if row.Other {
			b.Registrations[10] = "attacker"
		}
		if row.Owner != 0 {
			b.Registrations[11] = "defender"
		}
		guards := make([]SiegePoint, row.I%11)
		for i := range guards {
			guards[i].X = 330
		}
		r, ok := b.ChooseApproach(SiegePoint{}, guards, siegeGround{}, row.Melee, row.Engine)
		if ok != (row.Door != 0) || r.Door != row.Door || r.Golem != row.Golem {
			t.Fatalf("approach %d %+v", row.I, r)
		}
		delete(b.Seals, 21)
		b.Doors[1] = SiegeStructure{Group: "outer", Open: true, MaxHP: row.HP[0]}
		b.Doors[3] = SiegeStructure{Group: "inner", Open: true, MaxHP: 100}
		s, _ := siegeExample()
		cast, ready := b.BeginSeal(s, 1, 21, SiegePoint{}, true, 90, 10)
		if !ready || !b.CompleteSeal(cast, s, SiegePoint{}, true, true, 100).Accepted {
			t.Fatal(row.I, "seal")
		}
		if b.Owner != row.Winner || b.Finished != row.Finished || b.GarrisonUntil != row.Until {
			t.Fatalf("capture %d %+v", row.I, b)
		}
		for i, side := range row.Sides {
			if b.Side(int64(i+7)) != side {
				t.Fatal("side", row.I, i)
			}
		}
	}
	if count != 96 {
		t.Fatal(count)
	}
}

func assaultExample() (SiegeBattle, SiegeOrder, SiegeClan, AssaultFrame) {
	s, _ := siegeExample()
	s.Members[3].EngineSkill = 13
	o := SiegeOrder{Castle: 1, Clan: 7, Leader: 1, Start: 1, End: 7200001, SiegeRoster: SiegeRoster{Parties: [][]int64{{1, 2, 3, 4}}, Engineers: []int64{4}}}
	zero := SiegePoint{}
	b := SiegeBattle{Castle: 1, Start: 1, End: o.End, Owner: 8, OriginalOwner: 8, Registrations: map[int64]string{7: "attacker", 9: "defender"},
		Orders: map[int64]SiegeOrder{7: o, 8: {Clan: 8, Defense: true}}, Finance: CastleFinance{Owner: 8, ManagedBy: 8, Treasury: 30000, Tax: 15},
		Doors:      map[int64]SiegeStructure{1: {HP: 500000, MaxHP: 500000, Group: "outer"}, 2: {HP: 100, MaxHP: 100, Group: "inner"}},
		Towers:     map[int64]SiegeStructure{3: {HP: 100, MaxHP: 100}},
		Artifacts:  []SiegeArtifact{{ID: 21}, {ID: 22, RequiredDoors: []int64{2}}},
		Approaches: []AssaultRoute{{Door: 1, Inside: SiegePoint{X: 100}, Deploy: &zero, Towers: []int64{3}, Steps: []AssaultStep{{Phase: "inner", Target: 2}, {Phase: "seal", Artifact: 21}, {Phase: "seal", Artifact: 22}}}},
	}
	f := AssaultFrame{At: 100, Actors: map[int64]AssaultActor{}, CanPlace: true, Terrain: siegeGround{}}
	for _, id := range o.Parties[0] {
		f.Actors[id] = AssaultActor{Alive: true, OnField: true}
	}
	return b, o, s, f
}
func commandFor(p AssaultPlan, id int64) AssaultCommand {
	for _, cmd := range p.Commands {
		if cmd.Actor == id {
			return cmd
		}
	}
	return AssaultCommand{}
}

func TestAssaultToRecapture(t *testing.T) {
	b, o, s, f := assaultExample()
	var p AssaultProgress
	plan := func() AssaultPlan { return p.Plan(&b, o, s, f) }
	if commandFor(plan(), 1).Skill != 247 || !b.PlaceCamp(b.Stamp(), s, 1, SiegeStructure{HP: 5}, true, 100) {
		t.Fatal("headquarters")
	}
	a := f.Actors[4]
	a.ReadySummon = 13
	f.Actors[4] = a
	if cmd := commandFor(plan(), 4); cmd.Action != "summon" || cmd.Skill != 13 {
		t.Fatal(cmd)
	}
	a.GolemSkill = 13
	a.Golem.X = 400
	f.Actors[4] = a
	if cmd := commandFor(plan(), 4); cmd.Action != "march_golem" {
		t.Fatal(cmd)
	}
	a.Golem.X = 0
	f.Actors[4] = a
	if cmd := commandFor(plan(), 4); cmd.Action != "golem_hit" || cmd.Skill != 1000 {
		t.Fatal(cmd)
	}
	hit := func(kind string, id int64) SiegeEffects {
		h := SiegeImpact{b.Stamp(), 7, id, 600000, kind}
		e := b.Hit(h, 110)
		if !e.Accepted || b.Hit(h, 110).Accepted {
			t.Fatal("hit", h)
		}
		return e
	}
	if e := hit("door", 1); !e.OpenBarrier || !e.DismissSummons {
		t.Fatal(e)
	}
	if cmd := commandFor(plan(), 1); cmd.Action != "move" || cmd.To.X != 100 {
		t.Fatal(cmd)
	}
	for id, v := range f.Actors {
		v.Inside = true
		v.GolemSkill = 0
		f.Actors[id] = v
	}
	if commandFor(plan(), 1).Action != "hit_door" {
		t.Fatal(plan())
	}
	hit("door", 2)
	if _, ok := b.BeginSeal(s, 1, 21, SiegePoint{}, true, 120, 10); ok {
		t.Fatal("tower alive")
	}
	if commandFor(plan(), 1).Action != "hit_tower" {
		t.Fatal(plan())
	}
	hit("tower", 3)
	for _, id := range []int64{21, 22} {
		if cmd := commandFor(plan(), 1); cmd.Skill != 246 || cmd.Target != id {
			t.Fatal(cmd)
		}
		cast, ok := b.BeginSeal(s, 1, id, SiegePoint{}, true, 130+id*20, 10)
		if !ok || b.CompleteSeal(cast, s, SiegePoint{}, true, true, cast.Due-1).Accepted {
			t.Fatal("early seal")
		}
		e := b.CompleteSeal(cast, s, SiegePoint{}, true, true, cast.Due)
		if !e.Accepted || b.CompleteSeal(cast, s, SiegePoint{}, true, true, cast.Due).Accepted {
			t.Fatal(e)
		}
		if id == 21 && b.Owner != 8 {
			t.Fatal("partial")
		}
		if id == 22 && (!e.Rebuild || !e.Evict || !e.ClearResidence) {
			t.Fatal(e)
		}
	}
	if b.Owner != 7 || b.Side(8) != "attacker" || b.Side(9) != "attacker" || !b.Orders[7].Defense || b.Orders[8].Defense || b.Doors[1].Open || b.Towers[3].HP != 100 || b.Finance.ManagedBy != 0 || b.Finance.Treasury != 30000 || len(b.Flags) > 0 {
		t.Fatal(b)
	}
	if plan().Phase != "withdraw" {
		t.Fatal("old plan")
	}
	if !b.Expire(b.End) || b.Expire(b.End) || b.GarrisonUntil != b.End+600000 {
		t.Fatal("expiration")
	}
}

func TestAssaultRecovery(t *testing.T) {
	b, o, s, f := assaultExample()
	var p AssaultProgress
	f.CanPlace = false
	a := f.Actors[4]
	a.ReadySummon = 299
	f.Actors[4] = a
	plan := func() AssaultPlan { return p.Plan(&b, o, s, f) }
	if commandFor(plan(), 4).Skill != 299 {
		t.Fatal("summon")
	}
	f.At += 8 * siegeMinute
	if q := plan(); !q.Dismiss || p.Golem || q.Phase != "outer" {
		t.Fatal(q)
	}
	b.Flags = map[int64]SiegeStructure{7: {}, 10: {HP: 2}}
	if plan().Phase != "flag" {
		t.Fatal("rival")
	}
	clear(f.Actors)
	if plan().Phase == "withdraw" {
		t.Fatal("too early")
	}
	f.At += siegeMinute
	if plan().Phase != "withdraw" {
		t.Fatal("lost camp")
	}
	if got := lane(siegeGround{steep: true}, SiegePoint{}, 0, 2, nil); got.Y != 18 {
		t.Fatal(got)
	}
	if !slices.Equal(o.Parties[0], []int64{1, 2, 3, 4}) {
		t.Fatal("order mutated")
	}
}

func TestAssaultInterruptedAndRetaken(t *testing.T) {
	b, _, s, _ := assaultExample()
	b.Artifacts = b.Artifacts[:1]
	breach := func() {
		for _, id := range []int64{1, 2} {
			d := b.Doors[id]
			d.Open = true
			d.HP = 0
			b.Doors[id] = d
		}
		b.Towers[3] = SiegeStructure{MaxHP: 100}
	}
	breach()
	if _, ok := b.BeginSeal(s, 2, 21, SiegePoint{}, true, 100, 10); ok {
		t.Fatal("nonleader")
	}
	if _, ok := b.BeginSeal(s, 1, 21, SiegePoint{X: 121}, true, 100, 10); ok {
		t.Fatal("range")
	}
	b.Flags = map[int64]SiegeStructure{10: {HP: 10}}
	if _, ok := b.BeginSeal(s, 1, 21, SiegePoint{}, true, 100, 10); ok {
		t.Fatal("enemy camp")
	}
	b.Registrations[10] = "attacker"
	if !b.Hit(SiegeImpact{b.Stamp(), 7, 10, 10, "flag"}, 105).Accepted || b.LastFallenFlag != 10 {
		t.Fatal("flag")
	}
	cast, ok := b.BeginSeal(s, 1, 21, SiegePoint{}, true, 110, 10)
	if !ok || b.CompleteSeal(cast, s, SiegePoint{}, true, false, 115).Accepted || b.CompleteSeal(cast, s, SiegePoint{}, true, true, 120).Accepted {
		t.Fatal("interruption")
	}
	cast, ok = b.BeginSeal(s, 1, 21, SiegePoint{}, true, 130, 10)
	if !ok || b.CompleteSeal(cast, s, SiegePoint{}, false, true, 140).Accepted {
		t.Fatal("lost sight")
	}
	for i, id := range []int64{7, 8} {
		breach()
		s.ID = id
		at := int64(150 + i*20)
		cast, ok = b.BeginSeal(s, 1, 21, SiegePoint{}, true, at, 10)
		if !ok || !b.CompleteSeal(cast, s, SiegePoint{}, true, true, at+10).Accepted {
			t.Fatal("takeover", id)
		}
	}
	if b.Takeover != 2 || b.Owner != 8 || b.Side(9) != "defender" || b.Side(7) != "attacker" || !b.Orders[8].Defense {
		t.Fatal("recapture", b)
	}
}

func TestAssaultFormerGarrison(t *testing.T) {
	b, o, s, _ := assaultExample()
	former := o
	former.Clan = 8
	former.Defense = true
	former.Engineers = nil
	former.Parties = [][]int64{{1, 2, 3, 4, 5, 6}}
	b.Orders[8] = former
	b.capture(7, 10)
	s.ID = 8
	counter, ok := b.OrderFor(s, 11)
	if !ok || counter.Defense || !slices.Equal(counter.Engineers, []int64{4}) || !slices.Equal(counter.Reserve, []int64{5, 6}) {
		t.Fatal(counter)
	}
	s.ID = 7
	if g, ok := b.OrderFor(s, 11); !ok || !g.Defense {
		t.Fatal(g)
	}
}

func TestAssaultEscortAndSealWait(t *testing.T) {
	b, o, s, f := assaultExample()
	var p AssaultProgress
	f.CanPlace = false
	a := f.Actors[4]
	a.ReadySummon = 13
	f.Actors[4] = a
	q := p.Plan(&b, o, s, f)
	for _, id := range []int64{2, 3} {
		if cmd := commandFor(q, id); cmd.Action != "cover" || cmd.Target != 4 {
			t.Fatal(cmd)
		}
	}
	for _, id := range []int64{1, 2} {
		d := b.Doors[id]
		d.Open = true
		b.Doors[id] = d
	}
	b.Towers[3] = SiegeStructure{}
	for id, v := range f.Actors {
		v.Inside = true
		if id == 3 {
			v.Position.X = 400
		}
		f.Actors[id] = v
	}
	if cmd := commandFor(p.Plan(&b, o, s, f), 1); cmd.Action != "wait" {
		t.Fatal(cmd)
	}
	f.At += 12000
	if cmd := commandFor(p.Plan(&b, o, s, f), 1); cmd.Skill != 246 {
		t.Fatal(cmd)
	}
}
