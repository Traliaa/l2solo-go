package interlude

import (
	"math"
	"slices"
	"testing"
)

func TestBartzMemoryReward(t *testing.T) {
	for _, tc := range []struct {
		out  bartzOutcome
		want float64
	}{
		{bartzOutcome{kills: 1, seconds: 6, shared: 1}, 1},
		{bartzOutcome{kills: 1, seconds: 20, shared: .5, hpLoss: .2, mpLoss: .25}, .1525},
		{bartzOutcome{kills: 1, seconds: 6, shared: 1, danger: true, onHealer: true}, .2},
		{bartzOutcome{kills: 1, seconds: 60, hpLoss: 1, mpLoss: 1, danger: true}, -1},
		{bartzOutcome{timeout: true, kills: 1}, -.78},
		{bartzOutcome{died: true, timeout: true}, -1},
	} {
		if got := tc.out.reward(); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("%+v: got %g, want %g", tc.out, got, tc.want)
		}
	}
}

func TestBartzMemoryLearning(t *testing.T) {
	m := make(bartzMemory)
	success := bartzOutcome{kills: 1, shared: 1}
	for _, o := range []bartzOutcome{
		{}, {kills: 1}, {shared: 1}, {died: true, seconds: math.Inf(1)},
		{timeout: true, hpLoss: math.NaN()}, {died: true, mpLoss: -.1}, {kills: 1, shared: 2},
	} {
		if m.learn(1, 2, o) {
			t.Fatal("invalid observation", o)
		}
	}
	if m.learn(0, 1, success) || m.learn(1, 1, success) || m.learn(1, -1, success) || len(m) != 0 {
		t.Fatal("invalid identities entered memory")
	}
	if !m.learn(1, 2, success) || m.score(1, 2) != 6 || m.score(2, 1) != 0 {
		t.Fatal("cold start and leader scope", m)
	}
	for range 30 {
		m.learn(1, 2, success)
	}
	if m[bartzPair{1, 2}].n != 24 || m.score(1, 2) != 30 {
		t.Fatal("expected 24-sample window", m)
	}
	m.learn(1, 2, bartzOutcome{died: true})
	if math.Abs(m[bartzPair{1, 2}].avg-11./12) > 1e-12 {
		t.Fatal("old evidence did not decay", m)
	}
}

func memoryMember(id, class int32, level int64) *play {
	s := bartzPartyMember(class, level)
	s.selected.ObjectID = id
	return s
}

func TestBartzMemoryTeamChoice(t *testing.T) {
	tank, other := memoryMember(1, 5, 40), memoryMember(2, 5, 40)
	first, friend := memoryMember(3, 11, 40), memoryMember(4, 11, 40)
	cleric, healer := memoryMember(5, 15, 40), memoryMember(6, 16, 40)
	members := []*play{tank, other, first, friend, cleric, healer}
	for _, party := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_PARTY", party)
		for _, memory := range []string{"0", "1"} {
			t.Setenv("L2SOLO_BARTZ_MEMORY", memory)
			w := bartzPartyWorld()
			w.memory = make(bartzMemory)
			w.memory.learn(1, 4, bartzOutcome{kills: 1, shared: 1})
			w.memory.learn(1, 6, bartzOutcome{died: true})
			w.formTeams(point{}, members, nil)
			damage, support := first, cleric
			if memory == "1" {
				damage = friend
			}
			if party == "1" {
				support = healer
			}
			if len(w.parties) != 2 || !slices.Equal(w.parties[0].members, []*play{tank, damage, support}) {
				t.Fatalf("party=%s memory=%s, wrong team", party, memory)
			}
			previous := w.parties
			w.parties = nil
			w.memory.learn(1, 3, bartzOutcome{kills: 1, shared: 1})
			w.memory.learn(1, 4, bartzOutcome{died: true})
			w.formTeams(point{}, members, previous)
			if w.parties[0] != previous[0] || w.parties[0].members[1] != damage {
				t.Fatal("memory split an established team")
			}
		}
	}
}

func TestBartzMemoryLevelBandsAndCedric(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MEMORY", "1")
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	a, b, c := memoryMember(1, 5, 40), memoryMember(2, 11, 40), memoryMember(3, 16, 40)
	far := memoryMember(4, 11, 50)
	w := bartzPartyWorld()
	w.memory = make(bartzMemory)
	w.memory.learn(1, 4, bartzOutcome{kills: 1, shared: 1})
	all := []*play{a, b, c, far}
	w.formTeams(point{}, all, nil)
	if len(w.parties) != 2 || !slices.Equal(w.parties[0].members, all[:3]) {
		t.Fatal("preference overrode level band")
	}
	a.user, b.user, c.user = "world1_trio_1", "world1_trio_2", "world1_trio_3"
	far.selected.Xp = b.selected.Xp
	for _, party := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_PARTY", party)
		w.parties = nil
		w.formTeams(point{}, all, nil)
		if len(w.parties) != 2 || !slices.Equal(w.parties[0].members, all[:3]) {
			t.Fatalf("protected team changed with PARTY=%s", party)
		}
	}
}

func TestBartzMemoryVacancy(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_MEMORY", "1")
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	w := bartzPartyWorld()
	w.memory = make(bartzMemory)
	tank, healer := memoryMember(1, 5, 40), memoryMember(2, 16, 40)
	first, fresh, otherLevel := memoryMember(3, 11, 40), memoryMember(4, 11, 40), memoryMember(5, 11, 41)
	w.memory.learn(1, 3, bartzOutcome{timeout: true})
	w.memory.learn(1, 5, bartzOutcome{kills: 1, shared: 1})
	old := &huntingParty{members: []*play{tank, healer}}
	w.formTeams(point{}, []*play{tank, healer, first, fresh, otherLevel}, []*huntingParty{old})
	if len(w.parties) != 2 || w.parties[0] != old || !slices.Equal(old.members, []*play{tank, healer, fresh}) {
		t.Fatal("expected neutral substitute at the original level")
	}
	if !slices.Equal(w.parties[1].members, []*play{first, otherLevel}) {
		t.Fatal("changed the level order of the remaining team")
	}
}
