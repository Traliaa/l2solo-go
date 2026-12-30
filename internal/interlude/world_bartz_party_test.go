package interlude

import (
	"slices"
	"testing"
)

func bartzPartyWorld() worldTrio {
	g := &Game{}
	curve := &experienceData{Max: 81, ToLevel: make([]int64, 82)}
	base := template{curve: curve, gains: map[int]levelGain{}, mods: &statMods{}}
	for i := 1; i <= 81; i++ {
		curve.ToLevel[i] = int64(i) * 100
		base.gains[i] = levelGain{Level: i, HP: 100, MP: 100}
	}
	g.classes = roster{4: base, 5: base, 11: base, 15: base, 16: base}
	return worldTrio{g: g}
}

func bartzPartyMember(class int32, level int64) *play {
	return &play{selected: &character{ClassID: class, Xp: level * 100}}
}

func TestBartzPartySelection(t *testing.T) {
	first, tank := bartzPartyMember(4, 40), bartzPartyMember(5, 40)
	far, near := bartzPartyMember(11, 44), bartzPartyMember(11, 41)
	cleric, bishop := bartzPartyMember(15, 40), bartzPartyMember(16, 43)
	all := []*play{first, tank, far, near, cleric, bishop}
	for _, tc := range []struct {
		enabled string
		want    []*play
	}{
		{"0", []*play{first, far, cleric}},
		{"1", []*play{tank, near, bishop}},
	} {
		t.Setenv("L2SOLO_BARTZ_PARTY", tc.enabled)
		w := bartzPartyWorld()
		w.formTeams(point{}, all, nil)
		if len(w.parties) != 2 || !slices.Equal(w.parties[0].members, tc.want) {
			t.Fatalf("unexpected roster, enabled=%s", tc.enabled)
		}
	}
}

func TestBartzPartySharedBand(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	w := bartzPartyWorld()
	tank, damage := bartzPartyMember(5, 44), bartzPartyMember(11, 40)
	// Each healer is close to the leader. Only the cleric fits both members.
	bishop, cleric := bartzPartyMember(16, 47), bartzPartyMember(15, 46)
	other := bartzPartyMember(4, 21)
	all := []*play{tank, damage, bishop, cleric, other}
	w.formTeams(point{}, all, nil)
	if len(w.parties) != 3 || !slices.Equal(w.parties[0].members, []*play{tank, damage, cleric}) {
		t.Fatal("expected a six-level trio and two separate hunters")
	}
	seen := map[*play]int{}
	for _, team := range w.parties {
		for _, s := range team.members {
			seen[s]++
		}
	}
	for _, s := range all {
		if seen[s] != 1 {
			t.Fatalf("assigned %d times", seen[s])
		}
	}
	old := w.parties
	w.parties = nil
	tank.selected.Xp = 6000
	w.formTeams(point{}, all, old)
	if len(w.parties) != 3 || old[0] != w.parties[0] || !slices.Equal(w.parties[0].members, []*play{tank, damage, cleric}) {
		t.Fatal("split an established party")
	}
}

func TestBartzPartyProtectedTrio(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	w := bartzPartyWorld()
	a, b, c := bartzPartyMember(4, 20), bartzPartyMember(11, 32), bartzPartyMember(15, 30)
	a.user, b.user, c.user = "world1_trio_1", "world1_trio_2", "world1_trio_3"
	w.formTeams(point{}, []*play{a, b, c, bartzPartyMember(5, 40), bartzPartyMember(11, 20)}, nil)
	if len(w.parties) != 3 || !slices.Equal(w.parties[0].members, []*play{a, b, c}) {
		t.Fatal("displaced a Cedric identity")
	}
}
