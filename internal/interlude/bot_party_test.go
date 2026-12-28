//go:build botworldtest

package interlude

import (
	"testing"
	"time"

	pop "l2solo/internal/bots/population"
	"l2solo/internal/storage"
)

func TestBotPartyViewRefresh(t *testing.T) {
	g := new(Game)
	g.classes = map[int32]template{0: {hp: 100, mp: 80}}
	s := &play{game: g, inside: true, selected: &storage.InterludeCharacter{ObjectID: 1}}
	s.actor = &participant{id: 1}
	s.health, s.mp = 50, 40
	s.learned = []skillDefinition{{ID: 1011, DisplayLevel: 1, Cost: 10, Bonus: 20, RawRange: "600", Hit: 500, Delay: 1000}}
	now := time.Unix(1000, 0)
	s.ready = now.Add(time.Second)
	p := botParty{roster: pop.Party{{Hunter: pop.Hunter{ID: 1}}}, members: map[int64]*play{1: s}}
	f := p.view(now)[1]
	if len(f.Skills) != 1 || !f.CombatBlocked || f.MaxHP != 100 || f.MaxMP != 80 {
		t.Fatal(f)
	}
	s.inside = false
	if p.view(now) != nil {
		t.Fatal("offline member retained")
	}
	s.inside = true
	s.health, s.mp = 100, 80
	s.learned = nil
	s.selected.PosX = 99
	f = p.view(s.ready)[1]
	if len(f.Skills) != 0 || f.CombatBlocked || f.HP != 100 || f.MP != 80 || f.X != 99 {
		t.Fatal("stale snapshot", f)
	}
}
