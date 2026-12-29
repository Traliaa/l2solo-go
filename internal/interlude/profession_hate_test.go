package interlude

import (
	"testing"
	"time"
)

func checkHateAura(t *testing.T, d skillDefinition) {
	t.Helper()
	a := spellFixture(t, d, 4)
	now := time.Now()
	w := d.Attack
	amount, mp, radius := int64(136), int32(57), int32(500)
	if d.ID == 18 {
		amount, mp, radius = 3594, 50, 200
	}
	switch d.ID {
	case 97:
		amount, mp, radius = 495, 35, 200
	case 107:
		amount, mp, radius = 549, 40, 200
	case 116:
		amount, mp, radius = 204, 29, 200
	case 404:
		amount, mp, radius = 549, 40, 200
	case 437:
		amount, mp, radius = 523, 54, 150
	}
	if w == nil || w.area != radius || int64(w.hate) != amount {
		t.Fatal("wrong aura", d.ID)
	}
	cls := a.game.classes[0]
	cls.radius[a.selected.Sex] = 8
	a.game.classes[0] = cls
	if undeadArea(d.ID) {
		if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil || len(a.pending) > 0 {
			t.Fatal("non-undead primary", err)
		}
		a.visible[29].data.Race = "UNDEAD"
	}
	for i, n := range a.visible {
		n.point = position(a.selected)
		n.x += radius + (i - 30)
		if i == 32 {
			n.x -= 4
		}
		if undeadArea(d.ID) && i == 31 {
			n.x += 10
		}
	}
	if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if len(a.pending) != 1 || len(a.pending[0].targets) != 3 {
		t.Fatal("initial area", d.ID)
	}
	a.visible[32].x += 20
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("no aura", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(int) int { return 99 }); err != nil {
			t.Fatal(err)
		}
	}
	if a.mp != 500-mp {
		t.Fatal("mp", a.mp)
	}
	for id, n := range a.visible {
		if id >= 31 {
			if len(n.hate) > 0 {
				t.Fatal("outside aura")
			}
			continue
		}
		if n.hp != 10000 || n.hate[a.actor] != amount+1 {
			t.Fatal("hate", d.ID, id, n.hate)
		}
		if len(n.curses) != 0 {
			t.Fatal("failed roll applied a debuff")
		}
		a.hateImpact(n, w, now, func(int) int { return 0 })
		switch d.ID {
		case 97, 116:
			if n.attackPower(100, now) != 77 {
				t.Fatal("Howl")
			}
		case 107, 404:
			if !n.rooted() {
				t.Fatal("Mass Shackling")
			}
		case 437:
			if n.curses["SILENCE_ALL"].npcCurse == nil {
				t.Fatal("Song of Silence")
			}
		}
		if w.curse != nil {
			ttl := 15 * time.Second
			if d.ID == 107 {
				ttl = 30 * time.Second
			}
			if d.ID == 437 {
				ttl = 120 * time.Second
			}
			n.tickCurses(now.Add(ttl - 1))
			if len(n.curses) != 1 {
				t.Fatal("early expiry")
			}
			n.tickCurses(now.Add(ttl))
			if len(n.curses) != 0 {
				t.Fatal("stale debuff")
			}
		}
		if n.hate[a.actor] != 2*amount+1 {
			t.Fatal("repeated attacker", n.hate)
		}
	}
}

func TestHateAssist(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 6)
	n, ally, busy, ignore, out, foreign := s.visible[29], s.visible[30], s.visible[31], s.visible[32], s.visible[33], s.visible[34]
	for _, mob := range s.visible {
		mob.point = n.location()
		mob.data.AI.Clans = []string{"GOBLIN"}
	}
	n.data.ID = 20003
	n.data.AI.HelpRange = 300
	n.data.Radius.Value = 12.5
	ally.x += 312
	out.x += 313
	foreign.data.AI.Clans = []string{"ORC"}
	ignore.data.AI.IgnoreClan = []int32{n.data.ID}
	busy.provoke(s.actor)
	s.actor.here.Store(&presence{point: n.location()})
	now := time.Now()
	if err := s.land(n, now, 1); err != nil {
		t.Fatal(err)
	}
	if ally.hate[s.actor] != 1 || len(ally.damage) != 0 || busy.hate[s.actor] != 1 || len(ignore.hate)+len(out.hate)+len(foreign.hate) != 0 {
		t.Fatal("faction range or eligibility", ally.hate)
	}
	w := &attackSkill{id: 18, activation: 60, hate: 3594}
	ally.x -= 12
	busy.setCurse(now, &npcCurse{group: "ROOT_MAGICALLY", life: time.Minute}, point{}, nil)
	s.hateImpact(n, w, now, func(int) int { return 60 })
	if ally.hate[s.actor] != 1 || ally.damage[s.actor] != 0 {
		t.Fatal("chance threshold")
	}
	s.hateImpact(n, w, now, func(int) int { return 59 })
	if ally.hate[s.actor] != 201 || ally.damage[s.actor] != 1 || busy.hate[s.actor] != 1 || len(foreign.hate) != 0 || ally.hp != 10000 {
		t.Fatal("GetAgro", ally.hate, busy.hate)
	}
}
