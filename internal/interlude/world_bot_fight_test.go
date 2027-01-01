package interlude

import (
	"testing"
	"time"
)

func TestWorldBotWoundedDefense(t *testing.T) {
	for _, mode := range []string{"lead", "mate", "quiet", "outside", "overlevel"} {
		t.Run(mode, func(t *testing.T) {
			p, lead, mate := spacingPair(t)
			lead.game.server.ID = 1
			c := lead.game.classes[0]
			c.reach, c.pAtk = 100, 50
			lead.game.classes[0] = c
			p.home.x -= 868
			n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 1, ID: 20001}, point: point{spawnX + 32, spawnY, spawnZ}, hp: 100, maxHP: 100}
			n.data.Stats.Defence.Physical = 50
			n.data.Reward.XP = 10
			for _, s := range p.members {
				s.visible = map[int32]*npc{n.id: n}
				if s.qaPilot || !s.ownsCharacter() {
					t.Fatal("expected ordinary owned session")
				}
			}
			wounded := mate
			if mode == "lead" {
				wounded = lead
			}
			wounded.health = 30
			wounded.publishPeer()
			if mode == "outside" {
				n.x++
			}
			if mode == "overlevel" {
				n.data.Level = 4
			}
			if mode != "quiet" {
				n.provoke(wounded.actor)
			}
			now := time.Now()
			defend := mode == "lead" || mode == "mate"
			if (p.priority(n, now) == 2) != defend {
				t.Fatal("unexpected threat rank", p.priority(n, now))
			}
			if err := p.pulse(now); err != nil {
				t.Fatal(err)
			}
			if defend {
				if mode == "lead" && p.focus != n || lead.auto != n || len(lead.pending) != 1 {
					t.Fatalf("group failed to defend: resting=%v hp=%v threat=%d selected=%d", p.resting, wounded.health, p.priority(n, now), lead.target)
				}
			} else if p.focus != nil || !p.resting || lead.auto != nil || mate.auto != nil {
				t.Fatal("unwarranted pull")
			}
		})
	}
}

func TestWorldBotHuntFallback(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, geo, point{spawnX, spawnY, spawnZ})
	s.game.server.ID = 1
	s.mp = 0
	n.data.Level = 3 // within the leader's +2 limit but outside the field's +1 band
	fit := lessonMob(s, 72, 1, 32)
	fit.hp, fit.maxHP = 5000, 5000
	p := huntingParty{members: []*play{s}, home: n.point, fieldLevel: 1, fieldFound: true}
	now := time.Now()
	if err = p.pulse(now); err != nil || p.focus != fit || s.auto != fit || len(s.pending) != 1 || s.pending[0].spell != nil {
		t.Fatal("missed physical fallback", err, s.target)
	}
	ready := s.ready
	if err = p.pulse(ready); err != nil || !s.ready.After(ready) || s.auto != fit || len(s.pending) != 1 {
		t.Fatal("no repeat at recovery", err, s.target, s.ready, ready)
	}
}

func TestWorldBotFieldChange(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, geo, point{spawnX, spawnY, spawnZ})
	s.game.server.ID = 1
	next := lessonMob(s, 72, 0, 1400)
	now := time.Now()
	n.hp, n.revive = 0, now.Add(time.Minute)
	p := huntingParty{members: []*play{s}, home: n.point, fieldLevel: 1, fieldFound: true, nextField: now.Add(30 * time.Second), campus: &courseMap{grounds: map[int32][]*npc{1: {n, next}}}}
	if err = p.pulse(now); err != nil || p.home != next.point || len(s.move.path) == 0 || p.focus != nil {
		t.Fatal("no departure for next field", err, p.home, len(s.move.path))
	}
	if err = p.pulse(now.Add(25 * time.Second)); err != nil || p.focus != next || s.auto != next {
		t.Fatal("no attack after walking to next field", err, position(s.selected), s.target)
	}
}
