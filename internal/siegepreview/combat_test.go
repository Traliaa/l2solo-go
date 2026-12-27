package siegepreview

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"testing"

	p "l2solo/internal/bots/population"
)

func TestOriginalTargets(t *testing.T) {
	data, err := os.ReadFile("testdata/targets.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	for i := 0; ; i++ {
		var test struct {
			Rows         [][9]int64
			Guard, Rival int64
		}
		if err := dec.Decode(&test); errors.Is(err, io.EOF) {
			if i != 96 {
				t.Fatal(i)
			}
			break
		} else if err != nil {
			t.Fatal(err)
		}
		var rivals, guards []candidate
		for _, r := range test.Rows {
			v := candidate{id: r[0], count: int(r[1]), distance: float64(r[2]), priority: int(r[3]), health: r[4], sealing: r[5] == 246, summoning: r[5] == 13, threat: r[6] != 0, attacked: r[7] != 0, focused: r[8] != 0}
			rivals = append(rivals, v)
			v.id = -v.id
			guards = append(guards, v)
		}
		if got := slices.MinFunc(rivals, rankRival).id; got != test.Rival {
			t.Fatal(i, "rival", got, test.Rival)
		}
		if got := -slices.MinFunc(guards, rankGuard).id; got != test.Guard {
			t.Fatal(i, "guard", got, test.Guard)
		}
	}
}

type ground struct{}

func (ground) Bind(CastleMap, *p.SiegeBattle) Surface { return ground{} }
func (ground) Floor(_, b Point) (Point, bool)         { return b, true }
func (ground) Straight(_, _ Point) bool               { return true }
func (ground) Visible(_, _ Point) bool                { return true }
func (ground) Sight(_, _ Point, _ int64) bool         { return true }
func (ground) Next(_, b Point, _ int) (Point, bool)   { return b, true }
func (ground) Damage(a, _, _ float64) int64           { return int64(a) }

func soldier(x float64) *Fighter {
	return &Fighter{Vitals: Vitals{HP: 100, MaxHP: 100, Defence: 1}, Attack: 30, Reach: 500, Speed: 100, Cooldown: 1000, Actor: p.AssaultActor{Alive: true, OnField: true, Position: Point{X: x}}}
}
func skirmish() World {
	b := p.SiegeBattle{Castle: 1, Start: 1, End: 90000, Owner: 8, OriginalOwner: 8, Registrations: map[int64]string{7: "attacker"}, Orders: map[int64]p.SiegeOrder{},
		Towers: map[int64]p.SiegeStructure{1: {HP: 10}}, Flags: map[int64]p.SiegeStructure{7: {HP: 100, Position: Point{X: 1}}}}
	w := World{Layout: CastleMap{ID: 1, Restart: Point{X: 110}}, Battle: b, Squads: map[int64]*Squad{}}
	for _, id := range []int64{7, 8} {
		s := &Squad{Clan: p.SiegeClan{ID: id, Leader: id, Level: 4, Members: []p.SiegeMember{{ID: id, Bot: true}}, Autonomous: true}, Units: map[int64]*Fighter{id: soldier(float64(id) * 10)}}
		w.Squads[id] = s
		w.Battle.Orders[id] = p.SiegeOrder{Castle: 1, Start: 1, End: b.End, Leader: id, Clan: id, SiegeRoster: p.SiegeRoster{Parties: [][]int64{{id}}}}
	}
	return w
}
func turn(t *testing.T, w *World, at int64) Report {
	t.Helper()
	r, err := w.Step(0, at, ground{})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestMutualDefeatAndRestart(t *testing.T) {
	w := skirmish()
	a, b := w.Squads[7].Units[7], w.Squads[8].Units[8]
	a.CP = 10
	a.Attack = 100
	b.Attack = 110
	turn(t, &w, 1000)
	if a.Actor.Alive || b.Actor.Alive || a.CP != 0 {
		t.Fatal("asymmetric kill")
	}
	turn(t, &w, 12999)
	if a.Actor.Alive || b.Actor.Alive {
		t.Fatal("early restart")
	}
	turn(t, &w, 13000)
	if !a.Actor.Alive || !b.Actor.Alive || a.Actor.Position.X != 1 || b.Actor.Position.X != 110 {
		t.Fatal("bad restart")
	}
	if _, err := w.Step(7, 14000, ground{}); err == nil {
		t.Fatal("single clan bypass")
	}
}
func TestTowerAndGuard(t *testing.T) {
	w := skirmish()
	delete(w.Squads, 8)
	w.Layout.Posts = []GuardPost{{Slot: 1, Template: 12031, Spawn: Point{X: 100}, RespawnMS: 5000}}
	raw := []byte(`[{"selfId":12031,"stats":{"pAtk":10,"pDef":30,"atkRadius":100,"atkSpd":500},"vitals":{"maxHp":5}}]`)
	if w.HireGuards(bytes.NewReader(raw), false) == nil {
		t.Fatal("unpaid guard")
	}
	if err := w.HireGuards(bytes.NewReader(raw), true); err != nil {
		t.Fatal(err)
	}
	turn(t, &w, 1000)
	g := w.Guards[1]
	if g.Unit.Actor.Alive || g.ReturnAt != 6000 || w.Squads[7].Units[7].HP != 90 {
		t.Fatal(g)
	}
	w.Battle.Towers[1] = p.SiegeStructure{}
	turn(t, &w, 6000)
	if g.Unit.Actor.Alive {
		t.Fatal("dead tower")
	}
	w.Battle.Towers[1] = p.SiegeStructure{HP: 10}
	w.Squads[7].Units[7].Attack = 0
	turn(t, &w, 7000)
	if !g.Unit.Actor.Alive || g.Unit.HP != 5 {
		t.Fatal("guard did not return")
	}
}
func TestCombinedVictory(t *testing.T) {
	w := skirmish()
	a := w.Squads[7].Units[7]
	a.Attack = 120
	b := &w.Battle
	b.Doors = map[int64]p.SiegeStructure{1: {HP: 100, MaxHP: 100, Group: "outer", Position: a.Actor.Position}, 2: {HP: 100, MaxHP: 100, Group: "inner", Position: a.Actor.Position}}
	w.Layout.Gates = []Barrier{{ID: 1, Defence: 1}, {ID: 2, Defence: 1}}
	w.Layout.Grounds = []float64{0, -10, -10, 100, 10, 10}
	w.SealDuration = 1000
	w.TowerDefence = 5
	b.Artifacts = []p.SiegeArtifact{{ID: 21, Position: a.Actor.Position}}
	b.Approaches = []p.AssaultRoute{{Door: 1, Outside: a.Actor.Position, Towers: []int64{1}, Steps: []p.AssaultStep{{Phase: "inner", Target: 2, Anchor: a.Actor.Position}, {Phase: "tower", Target: 1, Anchor: a.Actor.Position}, {Phase: "seal", Artifact: 21, Anchor: a.Actor.Position}}}}
	w.Guards = map[int64]*Guard{1: {Unit: *soldier(60), Tower: 1}}
	for at := int64(1000); at <= 10000; at += 1000 {
		turn(t, &w, at)
		if b.Owner == 7 {
			break
		}
	}
	if b.Owner != 7 || b.Takeover != 1 || len(w.Guards) != 0 || b.Side(8) != "attacker" {
		t.Fatal("no capture", b.Owner, a.HP)
	}
}
func TestPriorityAndParty(t *testing.T) {
	w := skirmish()
	s := w.Squads[7]
	healer := s.Units[7]
	healer.Heal = 20
	healer.EmergencyHeal = 50
	healer.MP = 100
	healer.HealCost = 10
	healer.SupportRange = 100
	for _, id := range []int64{10, 11, 12} {
		s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: id, Bot: true})
		u := soldier(70)
		u.HP = id
		u.Attack = 0
		s.Units[id] = u
	}
	o := w.Battle.Orders[7]
	o.Parties = [][]int64{{7, 11, 12}, {10}}
	w.Battle.Orders[7] = o
	w.Squads[8].Units[8].Attack = 0
	turn(t, &w, 1000)
	if s.Units[11].HP != 61 || s.Units[10].HP != 10 || healer.MP != 90 {
		t.Fatal("triage")
	}
}

func TestSealInterruptedByGarrison(t *testing.T) {
	w := skirmish()
	a, d := w.Squads[7].Units[7], w.Squads[8].Units[8]
	a.Actor.CastingSeal = 21
	w.Battle.PendingSeals = map[int64]p.SealCast{7: {Clan: 7, Leader: 7, Artifact: 21, Due: 1000}}
	d.Attack = 150
	s := w.Squads[7]
	s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: 9, Bot: true, Healer: true})
	s.Units[9] = soldier(80)
	o := w.Battle.Orders[7]
	o.Parties = [][]int64{{7, 9}}
	w.Battle.Orders[7] = o
	turn(t, &w, 1000)
	if a.Actor.Alive || len(w.Battle.PendingSeals) != 0 || w.Battle.Owner != 8 || s.Units[9].HP != 100 {
		t.Fatal("leader not stopped")
	}
}

func TestReviveSuppressionAndInterruption(t *testing.T) {
	w := skirmish()
	s := w.Squads[7]
	c := s.Units[7]
	c.MP = 100
	c.ReviveHP = 40
	c.ReviveCost = 20
	c.ReviveMS = 2000
	c.SupportRange = 400
	s.Clan.Members = append(s.Clan.Members, p.SiegeMember{ID: 9, Bot: true})
	dead := soldier(75)
	dead.HP = 0
	dead.Actor.Alive = false
	dead.Actor.DeadAt = 1
	s.Units[9] = dead
	o := w.Battle.Orders[7]
	o.Parties = [][]int64{{7, 9}}
	w.Battle.Orders[7] = o
	g := soldier(100)
	g.Focus = 9
	g.FocusUntil = 2000
	g.ReadyAt = 8000
	w.Guards = map[int64]*Guard{1: {Unit: *g}}
	w.Squads[8].Units[8].ReadyAt = 8000
	turn(t, &w, 1000)
	if c.Raising != 0 || c.MP != 100 {
		t.Fatal("unsafe resurrection")
	}
	turn(t, &w, 3000)
	if c.Raising != 9 || c.MP != 80 {
		t.Fatal("missing cast")
	}
	c.Actor.Busy = true
	turn(t, &w, 5000)
	if c.Raising != 0 || dead.Actor.Alive || dead.Actor.BeingRaised {
		t.Fatal("interrupted resurrection")
	}
}
