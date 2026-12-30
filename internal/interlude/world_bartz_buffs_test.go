package interlude

import (
	"testing"
	"time"
)

func bartzBuffFixture(id int32) skillDefinition {
	d := shieldSkill(id)
	if line := secondBoon(id); line.ranks != 0 {
		d.Modifier.group = line.group
	} else if id == 1068 {
		d.Modifier.group = "PA_UP"
	}
	return d
}

func TestBartzBuffRoles(t *testing.T) {
	for _, tc := range []struct {
		class, want int32
		flag        string
	}{{0, 1040, "0"}, {5, 1086, "1"}, {90, 1086, "1"}, {11, 1085, "1"}, {97, 1085, "1"}} {
		t.Setenv("L2SOLO_BARTZ_BUFFS", tc.flag)
		p, s, guest := aidPair(t)
		s.game.classes[tc.class] = s.game.classes[0]
		guest.selected.ClassID = tc.class
		guest.publishPeer()
		s.learned = nil
		for _, id := range []int32{1040, 1068, 1059, 1086, 1085} {
			s.learned = append(s.learned, bartzBuffFixture(id))
		}
		if err := p.aid(time.Now()); err != nil || len(s.pending) != 1 || s.pending[0].spell.id != tc.want || s.pending[0].recipient.actor != guest.actor {
			t.Fatal("wrong guest buff", tc, err, s.pending)
		}
	}
}

func TestBartzBuffLeader(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_BUFFS", "1")
	p, h, leader := aidPair(t)
	leader.worldBot, leader.actor.mapBot = true, true
	p.members = []*play{leader, h}
	r := &partyRoster{members: []*participant{leader.actor, h.actor}}
	h.actor.party.Store(r)
	leader.actor.party.Store(r)
	h.learned = []skillDefinition{shieldSkill(1040)}
	if err := p.aid(time.Now()); err != nil || len(h.pending) != 1 || h.pending[0].recipient.actor != leader.actor {
		t.Fatal("no leader shield", err)
	}
	tickShield(t, h, h.ready)
	tickShield(t, leader, h.ready)
	if leader.boosts[1040].id != 1040 {
		t.Fatal("missing shield after delivery")
	}
}

func TestBartzBuffDeliveryAndExpiry(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_BUFFS", "1")
	p, s, guest := aidPair(t)
	s.learned = []skillDefinition{shieldSkill(1040), shieldSkill(1010)}
	now := time.Now()
	s.applyModifier(now, herbEffect{id: 1040, group: "PD_UP", until: now.Add(time.Hour)})
	s.publishPeer()
	if err := p.aid(now); err != nil || len(s.pending) != 1 || s.pending[0].spell.id != 1040 {
		t.Fatal("missing initial cast", err)
	}
	tickShield(t, s, s.ready)
	later := now.Add(10 * time.Second)
	if err := p.aid(later); err != nil || len(s.pending) != 0 || len(guest.boosts) != 0 {
		t.Fatal("duplicate before delivery or foreign mutation", err)
	}
	tickShield(t, guest, later)
	guest.publishPeer()
	expiry := guest.boosts[1040].until
	if expiry.IsZero() {
		t.Fatal("no effect")
	}
	s.learned = []skillDefinition{shieldSkill(1010)}
	if err := p.aid(expiry.Add(-time.Nanosecond)); err != nil || len(s.pending) != 0 {
		t.Fatal("overwrote an equivalent active group", err)
	}
	tickShield(t, guest, expiry)
	guest.publishPeer()
	if err := p.aid(expiry); err != nil || len(s.pending) != 1 || s.pending[0].spell.id != 1010 {
		t.Fatal("expired effect not renewed", err)
	}
}

func TestBartzBuffGuards(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_BUFFS", "1")
	for _, mode := range []string{"mp", "reuse", "disabled", "unlearned", "wall", "range", "critical", "combat", "stale"} {
		t.Run(mode, func(t *testing.T) {
			p, s, g := aidPair(t)
			s.learned = []skillDefinition{bartzBuffFixture(1086)}
			now := time.Now()
			s.applyModifier(now, herbEffect{id: 1086, group: "ATTACK_TIME_DOWN", until: now.Add(time.Minute), amount: 1})
			s.publishPeer()
			switch mode {
			case "mp":
				s.mp = 37 // 27 left after the cast, below the 35% reserve
			case "reuse":
				s.skillReuse = map[int32]time.Time{1086: now.Add(time.Second)}
			case "disabled":
				s.learned[0].disabled = true
			case "unlearned":
				s.learned = nil
			case "wall":
				s.game.geo = shieldWall(t)
			case "range":
				g.selected.PosX += 400
				g.publishPeer()
			case "critical":
				g.health = 24
				g.publishPeer()
			case "combat":
				p.focus = &npc{}
			case "stale":
				delete(s.peers, g.actor.id)
			}
			if err := p.aid(now); err != nil || len(s.pending) != 0 || s.shieldWalk != nil {
				t.Fatal("unexpected cast", err)
			}
		})
	}
}
