package interlude

import (
	"testing"
	"time"
)

func responseFighter(t *testing.T, geo *region, at point) (*play, *npc) {
	t.Helper()
	n := &npc{id: 71, data: &npcData{ID: 20001, Type: "Monster", Level: 1}, point: at, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	n.data.Stats.Defence.Physical = 50
	c := fixtureRoster()[0]
	c.mods = &statMods{}
	c.reach = 100
	c.hp = 100
	c.pSpeed = 300
	c.pAtk = 50
	s := testFighter(gamePack{geo: geo, classes: roster{0: c}, mods: c.mods}, 0, n)
	t.Cleanup(s.leave)
	s.ctx = t.Context()
	s.worldBot = true
	s.health = 100
	return s, n
}
func TestHuntResponse(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX + 32, spawnY, spawnZ})
	s.selected.PosX = spawnX
	now := time.Now()
	p := huntingParty{members: []*play{s}, home: position(s.selected)}
	if err = p.pulse(now); err != nil {
		t.Fatal(err)
	}
	if p.focus != n || s.target != n.id || s.auto != n || len(s.pending) != 1 {
		t.Fatal("no first tick attack", s.target, s.auto, len(s.pending))
	}
	ready := s.ready
	if err = s.engageMob(n, now); err != nil || len(s.pending) != 1 || s.ready != ready {
		t.Fatal("duplicate", err)
	}
	if p.response.stalled(n, p.members, now.Add(3*time.Second)) {
		t.Fatal("cancelled swing")
	}
}
func TestHuntResponseCooldown(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	now := time.Now()
	s.ready = now.Add(4 * time.Second)
	p := huntingParty{members: []*play{s}, campus: &courseMap{}, trip: &courseTrip{actor: s, target: n, until: now.Add(time.Minute)}}
	if busy, err := p.coursePulse(now); !busy || err != nil || s.target != 0 || !s.partyIdle() || s.partyReady(now) {
		t.Fatal("cooldown", err)
	}
	if busy, err := p.coursePulse(s.ready); !busy || err != nil || s.auto != n || len(s.pending) != 1 {
		t.Fatal("waiting after recovery", err)
	}
}

func TestHuntDetour(t *testing.T) {
	b := []byte{1}
	for i := range 64 {
		z := int16(-4000)
		if i/8 == 3 && i%8 >= 2 && i%8 <= 5 {
			z += 256
		}
		b = cell(b, z, 15)
	}
	r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{regionX + 104, regionY + 56, -4000})
	s.selected.PosX = regionX + 24
	if r.canSeeTarget(position(s.selected), n.point) {
		t.Fatal("fixture line of sight")
	}
	now := time.Now()
	if err = s.engageMob(n, now); err != nil {
		t.Fatal(err)
	}
	if s.closingOn != n || len(s.move.path) == 0 || len(s.pending) != 0 {
		t.Fatal("expected detour", s.closingOn, s.move)
	}
	for range 20 {
		now = now.Add(time.Second)
		s.advance(now)
		if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
			s.nextSegment(now)
		}
		if s.closingOn == nil {
			break
		}
		if err = s.followTick(now); err != nil {
			t.Fatal(err)
		}
	}
	if s.auto != n || len(s.pending) != 1 || !r.canSeeTarget(position(s.selected), n.point) {
		t.Fatal("detour did not end in a visible attack", position(s.selected))
	}
}
func TestHuntCamp(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	away := &play{}
	p := huntingParty{members: []*play{away, s}, trip: &courseTrip{actor: away, target: n}, home: n.point}
	now := time.Now()
	if err = p.guardCamp(now); err != nil || s.target != 0 {
		t.Fatal("stole quest target", err)
	}
	p.trip.target = nil
	if err = p.guardCamp(now); err != nil || s.auto != n || away.target != 0 {
		t.Fatal("camp did not fight", err)
	}
}
func TestHuntResponseNoAlternative(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	now := time.Now()
	s.target = n.id
	p := huntingParty{members: []*play{s}, home: n.point, focus: n, response: huntResponse{last: n, since: now.Add(-time.Second)}}
	if err = p.pulse(now); err != nil || p.focus != nil || s.target != 0 {
		t.Fatal("stale selection", err, s.target)
	}
}

func TestHuntResponseTimeout(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	other := &npc{id: 72, data: n.data, point: point{spawnX + 32, spawnY, spawnZ}, hp: 100, maxHP: 100}
	s.visible[other.id] = other
	now := time.Now()
	p := huntingParty{members: []*play{s}, home: n.point, focus: n, response: huntResponse{last: n, since: now.Add(-time.Second)}}
	if err = p.pulse(now); err != nil || p.focus != other || s.auto != other {
		t.Fatal("did not switch", err, s.target)
	}
	if !p.response.avoid(n, now) || p.response.avoid(n, now.Add(10*time.Second)) {
		t.Fatal("retry delay")
	}
	moved := point{spawnX + 100, spawnY, spawnZ}
	n.moved.Store(&moved)
	if p.response.avoid(n, now) {
		t.Fatal("mobile target ignored")
	}
}
