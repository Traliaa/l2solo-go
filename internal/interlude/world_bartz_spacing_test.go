package interlude

import (
	"testing"
	"time"
)

func spacingPair(t *testing.T) (*huntingParty, *play, *play) {
	t.Helper()
	a, b := peerPair(t)
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	a.game.geo = r
	party := &partyRoster{members: []*participant{a.actor, b.actor}}
	for _, s := range []*play{a, b} {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		s.health, s.worldBot, s.ctx = 100, true, t.Context()
		s.actor.party.Store(party)
		s.actor.mapBot = true
		s.publishPeer()
	}
	t.Cleanup(func() { a.actor.party.Store(nil); b.actor.party.Store(nil) })
	return &huntingParty{members: []*play{a, b}, home: position(a.selected)}, a, b
}

func TestBartzSpacingPulse(t *testing.T) {
	p, lead, mate := spacingPair(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_SPACING", "")
	if err := p.pulse(now); err != nil || len(mate.move.path) != 0 {
		t.Fatal("moved while disabled", err)
	}
	t.Setenv("L2SOLO_BARTZ_SPACING", "1")
	if err := p.pulse(now); err != nil || len(mate.move.path) == 0 || len(lead.move.path) != 0 {
		t.Fatal("expected only the follower to start walking", err)
	}
	goal := p.formation.spots[1]
	if d := distance3(goal.at, p.home); d < 57 || d > 118 {
		t.Fatal("invalid destination", d)
	}
	now = now.Add(12 * time.Second)
	if err := p.pulse(now); err != nil || len(mate.move.path) != 0 || distance3(position(mate.selected), goal.at) > 16 {
		t.Fatal("did not stay at new slot", err, position(mate.selected), goal.at)
	}
	p.resetMarch()
	if p.formation.spots[1] != (bartzSpot{}) {
		t.Fatal("retained slot after regroup")
	}
}

func TestBartzSpacingLimits(t *testing.T) {
	p, lead, mate := spacingPair(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_SPACING", "1")
	p.focus = &npc{}
	if p.bartzSpacing(now, 0) {
		t.Fatal("spacing during combat")
	}
	p.focus = nil
	if !p.bartzSpacing(now, 0) || p.bartzSpacing(now, 10) {
		t.Fatal("march hold")
	}
	mate.selected.PosX += 49
	if moved, err := p.spaceAtCamp(1, now); moved || err != nil {
		t.Fatal("moved outside overlap", err)
	}
	mate.selected.PosX--
	mate.boosts = map[int32]herbEffect{368: {id: 368, until: now.Add(time.Second)}}
	if moved, err := p.spaceAtCamp(1, now); moved || err != nil {
		t.Fatal("rooted bot moved", err)
	}
	mate.boosts = nil
	mob := &npc{hp: 100}
	mob.hate = map[*participant]int64{mate.actor: 1}
	mate.visible = map[int32]*npc{123: mob}
	if moved, err := p.spaceAtCamp(1, now); moved || err != nil {
		t.Fatal("threatened bot moved", err)
	}
	mate.visible = nil
	mate.worldBot = false
	if moved, err := p.spaceAtCamp(1, now); moved || err != nil {
		t.Fatal("moved a player", err)
	}
	mate.worldBot = true
	geo := mate.game.geo
	mate.game.geo = nil
	if moved, err := p.spaceAtCamp(1, now); moved || err != nil {
		t.Fatal("moved without geodata", err)
	}
	mate.game.geo = geo
	if moved, err := p.spaceAtCamp(1, now); !moved || err != nil {
		t.Fatal("stationary bot at 48 did not move", err)
	}
	goal := p.formation.spots[1]
	if p.spacingFree(0, goal.at, goal.until) || !p.spacingFree(0, goal.at, goal.until.Add(time.Nanosecond)) {
		t.Fatal("reservation expiry", goal.at, position(lead.selected))
	}
}

func TestBartzSpacingTerrainAndRoles(t *testing.T) {
	p, lead, mate := spacingPair(t)
	for id, radius := range map[int32]float64{0: 118, 15: 185, 11: 170, 2: 109} {
		mate.selected.ClassID = id
		if got := bartzSpacingRadius(mate); got != radius {
			t.Errorf("class %d radius %v", id, got)
		}
	}
	lead.selected.PosZ += 71
	if _, ok := p.spacingGoal(1, time.Now()); ok {
		t.Fatal("accepted a different floor")
	}
}

func TestBartzSpacingSupportArrival(t *testing.T) {
	p, _, mate := spacingPair(t)
	t.Setenv("L2SOLO_BARTZ_SPACING", "1")
	mate.game.classes[15] = mate.game.classes[0]
	mate.selected.ClassID = 15
	now := time.Now()
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	goal := p.formation.spots[1]
	if distance3(goal.at, p.home) <= 130 || goal.until.IsZero() {
		t.Fatal("expected a wide healer slot")
	}
	if err := p.pulse(now.Add(12 * time.Second)); err != nil || len(mate.move.path) != 0 || !p.atSpacingSpot(1) || p.waitingParty {
		t.Fatal("formation mistook a resting healer for a straggler", err)
	}
}
