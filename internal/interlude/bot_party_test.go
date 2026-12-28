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

func TestBotSharedFocus(t *testing.T) {
	now := time.Unix(1000, 0)
	g := new(Game)
	g.classes = map[int32]template{0: {hp: 100, mp: 80}}
	p := botParty{members: map[int64]*play{}}
	makeNPC := func(id, x int32) *npc {
		return &npc{id: id, point: point{x: x}, hp: 100, maxHP: 100, data: &npcData{Type: "Monster"}}
	}
	closeMob, free := makeNPC(100, 20), makeNPC(101, 40)
	for id := int64(1); id <= 2; id++ {
		s := &play{game: g, inside: true, selected: &storage.InterludeCharacter{ObjectID: int32(id)}}
		s.actor = &participant{id: int32(id)}
		s.health, s.mp, s.ready = 100, 80, now.Add(time.Second)
		s.visible = map[int32]*npc{100: closeMob, 101: free}
		p.members[id] = s
		p.roster = append(p.roster, pop.PartyCandidate{Hunter: pop.Hunter{ID: id}})
	}
	claims := map[*npc]*botParty{closeMob: new(botParty)}
	check := func(want *npc) {
		t.Helper()
		if err := p.hunt(now, claims); err != nil || p.focus != want {
			t.Fatalf("focus=%p want=%p err=%v", p.focus, want, err)
		}
	}
	check(free)
	clear(claims)
	check(free)
	// Both members still see the old focus, but the authoritative
	// snapshot no longer offers it (e.g. a pending lethal hit).
	candidates := huntCells{p.members[1].cell: {{n: closeMob, at: closeMob.point}}}
	if err := p.choose(now, claims, candidates); err != nil || p.focus != closeMob {
		t.Fatalf("stale focus=%p err=%v", p.focus, err)
	}
	p.focus = free
	delete(p.members[2].visible, free.id)
	check(closeMob)
	p.focus = nil
	stranger := &participant{id: 88}
	stranger.here.Store(&presence{})
	closeMob.hate = map[*participant]int64{stranger: 1}
	check(nil)
	stranger.here.Store(nil)
	check(closeMob)
	closeMob.hp = 0
	check(nil)
}
