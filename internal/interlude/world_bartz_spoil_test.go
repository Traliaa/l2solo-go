package interlude

import (
	"testing"
	"time"
)

func spoilHunter(t *testing.T, distance int32) (*huntingParty, *play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_SPOIL", "1")
	mark, sweep := combatRank(254, 40), combatRank(42, 20)
	mark.Attack.initial, sweep.Attack.initial, sweep.Attack.cost = 0, 0, 3
	s, n := combatHunter(t, 54, distance, mark, sweep)
	s.game.server.ID = 1
	n.data.Spoil = []dropEntry{{ID: 1864, Min: 1, Max: 1, Chance: 100}}
	return &huntingParty{members: []*play{s}, home: position(s.selected)}, s, n
}

func spoilBody(n *npc, owner int32, now time.Time) {
	n.hp, n.revive = 0, now.Add(time.Minute)
	n.spoil = &spoilClaim{owner: owner, loot: map[int32]int32{1864: 1}}
}

func TestBartzSpoilPulse(t *testing.T) {
	for _, mode := range []string{"off", "mark", "approach", "already marked", "rescue", "sweep"} {
		t.Run(mode, func(t *testing.T) {
			p, s, n := spoilHunter(t, 16)
			now := time.Now()
			plain := &npc{id: 72, point: point{spawnX + 8, spawnY, spawnZ}, data: &npcData{Type: "Monster", ID: 20002, Level: 1}, hp: 100, maxHP: 100}
			plain.data.Reward.XP = 10
			plain.data.Stats.Defence.Physical = 50
			s.visible[plain.id] = plain
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_SPOIL", "")
			case "approach":
				n.x = spawnX + 144
			case "already marked":
				n.spoil = &spoilClaim{owner: 90}
			case "rescue":
				plain.provoke(s.actor)
			case "sweep":
				spoilBody(n, s.actor.id, now)
			}
			if err := p.pulse(now); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "mark":
				if p.focus != n || len(s.pending) != 1 || s.pending[0].spell != s.harvestSkill(254) {
					t.Fatal("missing mark", s.target, s.pending)
				}
			case "approach":
				if s.closingOn != n || s.closingSpell != s.harvestSkill(254) || len(s.move.path) == 0 {
					t.Fatal("missing approach", s.target)
				}
			case "sweep":
				if len(s.pending) != 1 || s.pending[0].sweepClaim != n.spoil {
					t.Fatal("failed to find untracked corpse", s.pending)
				}
			default:
				if p.focus != plain || s.auto != plain {
					t.Fatal("wrong pull", s.target)
				}
			}
		})
	}
}

func TestBartzSpoilerSelection(t *testing.T) {
	p, s, n := spoilHunter(t, 16)
	_, other, _ := spoilHunter(t, 16)
	other.visible[n.id] = n
	other.learned[0].DisplayLevel, other.learned[0].Attack.rank = 2, 2
	p.members = append(p.members, other)
	now := time.Now()
	check := func(want *play) {
		t.Helper()
		if got := p.bartzSpoilers(now).pick(n); got != want {
			t.Fatal("wrong specialist")
		}
	}
	check(other)
	other.mp = 10
	check(s)
	s.mp = 11
	check(s)
	s.startReuse(254, 1, now, 1000)
	check(nil)
	now = now.Add(time.Second)
	check(s)
	s.startReuse(42, 1, now, 1000)
	check(nil)
	now = now.Add(time.Second)
	other.pending = []impact{{target: n, spell: other.learned[0].Attack}}
	check(nil)
	other.pending = nil
	other.closingOn, other.closingSpell = n, other.learned[0].Attack
	check(nil)
	other.closingOn, other.closingSpell = nil, nil
	s.learned[1].disabled = true
	check(nil)
	s.learned[1].disabled = false
	s.learned = s.learned[1:]
	check(nil)
}

func TestBartzSpoilSweepGuards(t *testing.T) {
	for _, mode := range []string{"foreign", "busy", "consumed", "empty", "resolving", "expiring", "far", "floor", "heavy", "mana", "health", "danger", "unlearned", "course"} {
		t.Run(mode, func(t *testing.T) {
			p, s, n := spoilHunter(t, 16)
			now := time.Now()
			spoilBody(n, s.actor.id, now)
			switch mode {
			case "foreign":
				n.spoil.owner++
			case "busy":
				n.spoil.busy = true
			case "consumed":
				n.consumedBody = true
			case "empty":
				n.spoil.loot = nil
			case "resolving":
				n.resolving = true
			case "expiring":
				n.revive = now.Add(2*time.Second - time.Millisecond)
			case "far":
				n.x = spawnX + 620
			case "floor":
				n.z += 131
			case "heavy":
				s.game.defs = itemDefs{1864: itemDef{weight: 1 << 30}}
			case "mana":
				s.mp = 2
			case "health":
				s.health = 31
			case "danger":
				attacker := &npc{id: 92, point: n.point, data: n.data, hp: 100, maxHP: 100}
				attacker.provoke(s.actor)
				s.visible[attacker.id] = attacker
			case "unlearned":
				s.learned = s.learned[:1]
			case "course":
				p.trip = &courseTrip{actor: s}
			}
			if busy, err := p.bartzHarvest(now); err != nil || busy || len(s.pending) > 0 || len(s.move.path) > 0 {
				t.Fatal("invalid sweep", busy, err)
			}
		})
	}
}

func TestBartzSpoilApproachAndResume(t *testing.T) {
	p, s, n := spoilHunter(t, 140)
	now := time.Now()
	spoilBody(n, s.actor.id, now)
	far := &npc{id: 70, point: point{spawnX + 190, spawnY, spawnZ}, data: n.data, maxHP: 100}
	spoilBody(far, s.actor.id, now)
	s.visible[far.id] = far
	s.startReuse(42, 1, now, 500)
	step := func(at time.Time, want bool) {
		t.Helper()
		if busy, err := p.bartzHarvest(at); err != nil || busy != want {
			t.Fatal("harvest", busy, err)
		}
	}
	step(now, true)
	if len(s.move.path) > 0 || len(s.pending) > 0 {
		t.Fatal("ignored reuse")
	}
	step(now.Add(time.Second), true)
	if len(s.move.path) == 0 || p.spoil.body != n {
		t.Fatal("did not approach closest")
	}
	delete(s.visible, far.id)
	step(now.Add(10*time.Second), false)
	if len(s.move.path) != 0 {
		t.Fatal("still walking after timeout")
	}
	step(now.Add(11*time.Second), false)
	spoilBody(n, s.actor.id, now)
	step(now.Add(12*time.Second), true)
	s.advance(now.Add(16 * time.Second))
	step(now.Add(16*time.Second), true)
	if len(s.pending) != 1 || s.pending[0].sweepClaim != n.spoil || s.mp != 100 {
		t.Fatal("missing sweep", s.pending, s.mp)
	}
	before := s.ready
	step(now.Add(16*time.Second), true)
	if len(s.pending) != 1 || s.ready != before {
		t.Fatal("duplicate sweep")
	}
	// Another transaction consumed the body before impact.
	n.spoil = nil
	if err := s.tick(before); err != nil {
		t.Fatal(err)
	}
	step(before, false)
	if len(s.pending) > 0 || s.mp != 100 {
		t.Fatal("failed sweep charged")
	}
	s.visible[far.id] = far
	far.hp, far.spoil, far.revive = 100, nil, time.Time{}
	if err := p.pulse(before.Add(2 * time.Second)); err != nil || p.focus != far {
		t.Fatal("did not resume hunting", err)
	}
}

func TestBartzSpoilInterrupted(t *testing.T) {
	p, s, n := spoilHunter(t, 140)
	now := time.Now()
	spoilBody(n, s.actor.id, now)
	if busy, err := p.bartzHarvest(now); err != nil || !busy || len(s.move.path) == 0 {
		t.Fatal("no approach", busy, err)
	}
	attacker := &npc{id: 92, point: position(s.selected), data: n.data, hp: 100, maxHP: 100}
	attacker.provoke(s.actor)
	s.visible[attacker.id] = attacker
	if err := p.pulse(now); err != nil || p.focus != attacker || s.auto != attacker || len(s.move.path) != 0 || p.spoil.walking {
		t.Fatal("did not abandon loot to defend", s.target, err)
	}
}

func TestBartzSpoilSeveralTimeouts(t *testing.T) {
	p, s, n := spoilHunter(t, 140)
	now := time.Now()
	spoilBody(n, s.actor.id, now)
	other := &npc{id: 92, point: point{spawnX + 200, spawnY, spawnZ}, data: n.data, maxHP: 100}
	spoilBody(other, s.actor.id, now)
	s.visible[other.id] = other
	for i, want := range []*npc{n, other, nil, nil} {
		busy, err := p.bartzHarvest(now.Add(time.Duration(i) * 10 * time.Second))
		if err != nil || busy != (want != nil) || busy && p.spoil.body != want {
			t.Fatal("renewed a timed out walk", i, err)
		}
	}
}
