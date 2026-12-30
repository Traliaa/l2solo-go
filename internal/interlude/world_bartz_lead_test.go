package interlude

import (
	"testing"
	"time"
)

func TestBartzLeadReadiness(t *testing.T) {
	p, lead, mate := spacingPair(t)
	t.Setenv("L2SOLO_BARTZ_LEAD", "1")
	mate.game.classes[15] = mate.game.classes[0]
	mate.selected.ClassID = 15
	mate.selected.PosX += 479
	mate.health, mate.mp = 66, 12 // 100 HP, 80 MP
	if gather, rest := p.bartzLeadCheck(); gather || rest {
		t.Fatal("blocked exact HP/MP thresholds")
	}
	mate.mp = 11
	if _, rest := p.bartzLeadCheck(); !rest {
		t.Fatal("ignored low healer mana")
	}
	mate.selected.ClassID = 0
	if _, rest := p.bartzLeadCheck(); rest {
		t.Fatal("applied healer threshold to fighter")
	}
	lead.health = 65
	mate.selected.PosX++
	if gather, rest := p.bartzLeadCheck(); !gather || !rest {
		t.Fatal("expected recovery and regroup at 480")
	}
	lead.move.remaining = []point{p.home}
	if gather, _ := p.bartzLeadCheck(); gather {
		t.Fatal("sent a follower back towards a travelling leader")
	}
	p.members = p.members[:1]
	if _, rest := p.bartzLeadCheck(); rest {
		t.Fatal("changed solo threshold")
	}
}

func TestBartzLeadGatherPulse(t *testing.T) {
	p, lead, mate := spacingPair(t)
	t.Setenv("L2SOLO_BARTZ_LEAD", "1")
	mate.selected.PosX -= 600
	p.home.x += 600 // The leader should wait instead of setting off.
	now := time.Now()
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	if !p.waitingParty || !p.regroupUntil.Equal(now.Add(30*time.Second)) || len(lead.move.path) != 0 || len(mate.move.path) == 0 {
		t.Fatal("expected hold and normal follower movement")
	}
	if d := distance3(mate.move.path[len(mate.move.path)-1], position(lead.selected)); d > 16 {
		t.Fatalf("follower aimed %v units away from rendezvous", d)
	}
	if err := p.pulse(now.Add(12 * time.Second)); err != nil || !p.regroupUntil.IsZero() || len(lead.move.path) == 0 {
		t.Fatal("leader did not resume after meeting", err)
	}
}

func TestBartzLeadNeutralOnly(t *testing.T) {
	for _, mode := range []string{"off", "rest", "defend", "resume"} {
		t.Run(mode, func(t *testing.T) {
			p, lead, mate := spacingPair(t)
			t.Setenv("L2SOLO_BARTZ_LEAD", "1")
			if mode == "off" {
				t.Setenv("L2SOLO_BARTZ_LEAD", "")
			}
			n := &npc{id: 73, data: &npcData{Type: "Monster", Level: 1}, point: p.home, hp: 100, maxHP: 100}
			n.data.Stats.Defence.Physical = 50
			lead.visible = map[int32]*npc{n.id: n}
			mate.visible = map[int32]*npc{n.id: n}
			mate.health = 50
			now := time.Now()
			if mode == "defend" {
				n.provoke(lead.actor)
			}
			if err := p.pulse(now); err != nil {
				t.Fatal(err)
			}
			if mode == "rest" || mode == "resume" {
				if p.focus != nil || !p.resting || lead.auto != nil || mate.auto != nil {
					t.Fatal("started voluntary fight while recovering")
				}
				if mode == "rest" {
					return
				}
				mate.health = 100
				if err := p.pulse(now.Add(time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			if p.focus != n || p.resting {
				t.Fatal("wrong combat decision", mode, p.focus == n, p.resting)
			}
		})
	}
}
