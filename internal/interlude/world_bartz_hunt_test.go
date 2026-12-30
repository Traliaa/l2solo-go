package interlude

import (
	"testing"
	"time"
)

func TestBartzHuntRules(t *testing.T) {
	for misses, want := range []float64{1550, 1950, 2350, 2350} {
		if got := bartzRadius(true, misses); got != want {
			t.Errorf("solo misses=%d: %v", misses, got)
		}
	}
	for misses, want := range []float64{1100, 1450, 1750, 1750} {
		if got := bartzRadius(false, misses); got != want {
			t.Errorf("party misses=%d: %v", misses, got)
		}
	}
	if !bartzBand(10, 16, 13) || bartzBand(10, 16, 12) || bartzBand(10, 16, 14) || bartzBand(10, 17, 13) || bartzBand(1, 1, 0) {
		t.Fatal("expected intersection of all members' level bands")
	}
}

func TestBartzHuntPulse(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX + 1800, spawnY, spawnZ})
	s.selected.PosX = spawnX
	p := huntingParty{members: []*play{s}, home: position(s.selected), campus: &courseMap{}, fieldFound: true, fieldLevel: 1}
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_HUNT", "")
	p.survey.empty = 2
	if err := p.pulse(now); err != nil || p.focus != nil {
		t.Fatal("expanded while disabled", err)
	}
	t.Setenv("L2SOLO_BARTZ_HUNT", "1")
	if err := p.pulse(now); err != nil || p.focus != nil {
		t.Fatal("expanded before an empty survey", err)
	}
	now = now.Add(4 * time.Second)
	if err := p.pulse(now); err != nil || p.survey.empty != 1 {
		t.Fatal("missing empty survey", p.survey.empty, err)
	}
	p.claims = huntClaims{n: &huntingParty{}}
	if p.bartzPull(now) != nil {
		t.Fatal("claimed another group's target")
	}
	delete(p.claims, n)
	if err := p.pulse(now); err != nil || p.focus != n || s.closingOn != n || len(s.move.path) == 0 {
		t.Fatal("missing regular approach", err, p.focus == n, s.closingOn == n)
	}
	if p.survey.empty != 0 || !p.allowed(n, now) {
		t.Fatal("survey reset interrupted pursuit")
	}
}

func TestBartzHuntParty(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_HUNT", "1")
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	lead, n := responseFighter(t, r, point{spawnX + 1400, spawnY, spawnZ})
	mate, _ := responseFighter(t, r, n.point)
	lead.selected.PosX, mate.selected.PosX = spawnX, spawnX
	p := huntingParty{members: []*play{lead, mate}, home: position(lead.selected), campus: &courseMap{}, fieldFound: true, fieldLevel: 1}
	now := time.Now()
	p.survey.empty = 1
	if p.bartzPull(now) != nil {
		t.Fatal("selected a monster hidden from a party member")
	}
	mate.visible[n.id] = n
	p.survey.empty = 0
	if p.bartzPull(now) != nil {
		t.Fatal("used solo radius for a party")
	}
	p.survey.empty = 1
	if p.bartzPull(now) != n {
		t.Fatal("did not widen the party search")
	}
	p.survey.empty = 0
	p.formation.pullSince = now
	if p.bartzPull(now) != n {
		t.Fatal("lost pull while gathering")
	}
}
