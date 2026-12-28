package siegepreview

import (
	"slices"
	"testing"
)

type screenedGround struct {
	ground
	blocked Point
}

func (g screenedGround) Visible(_, b Point) bool { return b != g.blocked }

func TestDenseHiddenRival(t *testing.T) {
	w := battleCrowd(100)
	e, err := w.encounter(1001, ground{})
	if err != nil {
		t.Fatal(err)
	}
	e.indexCombat()
	c, hidden := e.all[0], e.all[10]
	hidden.member.Healer = true
	e.geo = screenedGround{blocked: hidden.Actor.Position}
	if got := e.target(c); got != e.all[11] {
		t.Fatal("expected nearest visible rival", got)
	}
	e.geo = ground{}
	if e.target(c) != hidden {
		t.Fatal("healer lost priority")
	}
}

func TestDenseAreaSelection(t *testing.T) {
	w := battleCrowd(1000)
	e, err := w.encounter(1001, ground{})
	if err != nil {
		t.Fatal(err)
	}
	c := e.all[0]
	for i := range 64 {
		u := soldier(0)
		u.Actor.Position = c.Actor.Position
		u.Actor.Position.X += float64(i * 4)
		o := &combatant{Fighter: u, id: -int64(i + 1), side: "defender"}
		e.all = append(e.all, o)
		e.byID[o.id] = o
	}
	s := Skill{ID: 1230, Kind: "damage", Range: 600, Radius: 120}
	target := e.byID[-1]
	want := e.victims(c, target, s)
	e.indexCombat()
	e.ai = AIStats{}
	for range 1000 {
		if got := e.victims(c, target, s); len(got) != 31 || !slices.Equal(got, want) {
			t.Fatal(len(got), len(want))
		}
	}
	if e.ai.Candidates != 64000 {
		t.Fatal(e.ai)
	}
	if e.victims(c, e.all[10], s) != nil {
		t.Fatal("PvP area damage")
	}
	e.byID[-3].Effects = []Status{{Skill: Skill{Effect: "sleep"}, Until: 5000}}
	if e.victims(c, target, s) != nil {
		t.Fatal("would wake a sleeping guard")
	}
}
