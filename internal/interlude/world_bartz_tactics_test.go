package interlude

import (
	"testing"
	"time"
)

func tacticsFixture(t *testing.T) (*huntingParty, *play, *participant, *npc, *npc) {
	t.Helper()
	tank := spellFixture(t, guardAura(), 2)
	tank.worldBot = true
	tank.actor.mapBot = true
	tank.health = 5000
	tank.publishPeer()
	mate := tank.peers[2].actor
	if mate == nil || mate.here.Load() == nil || mate.view.Load() == nil {
		t.Fatal("live peer required")
	}
	r := &partyRoster{members: []*participant{tank.actor, mate}}
	tank.actor.party.Store(r)
	mate.party.Store(r)
	t.Cleanup(func() { tank.actor.party.Store(nil); mate.party.Store(nil) })
	a, b := tank.visible[29], tank.visible[30]
	for _, n := range []*npc{a, b} {
		n.provoke(tank.actor)
		n.hate[tank.actor] = 100
	}
	a.hate[mate] = 78
	p := &huntingParty{members: []*play{tank, {life: life{actor: mate, health: 100}}}, home: position(tank.selected), focus: a}
	return p, tank, mate, a, b
}

func TestBartzTacticsPreventiveAura(t *testing.T) {
	p, tank, mate, a, b := tacticsFixture(t)
	now := time.Now()
	t.Setenv("L2SOLO_BARTZ_TACTICS", "")
	if err := p.coverParty(now); err != nil || len(tank.pending) != 0 {
		t.Fatal("preemptive cast when disabled", err)
	}
	t.Setenv("L2SOLO_BARTZ_TACTICS", "1")
	if err := p.coverParty(now); err != nil || len(tank.pending) != 1 {
		t.Fatal("missing aura at 78% threat", err, tank.pending)
	}
	h := tank.pending[0]
	if h.spell.id != 18 || len(h.targets) != 2 || !now.Before(tank.skillReuse[18]) || p.coverMob != a || p.coverTank != tank {
		t.Fatal("not a normal two-target cast")
	}
	if a.hate[mate] != 78 || a.hate[tank.actor] != 100 || b.hate[tank.actor] != 100 {
		t.Fatal("decision directly modified threat")
	}
	if err := p.coverParty(now); err != nil || len(tank.pending) != 1 || tank.pending[0].at != h.at {
		t.Fatal("duplicate cast", err)
	}
}

func TestBartzTacticsLimits(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_TACTICS", "1")
	for _, mode := range []string{"77%", "22% MP", "cost", "reuse", "disabled", "unlearned", "neutral", "distant", "other party", "dead ally", "recovering", "stun"} {
		t.Run(mode, func(t *testing.T) {
			p, tank, mate, a, b := tacticsFixture(t)
			now := time.Now()
			switch mode {
			case "77%":
				a.hate[mate] = 77
			case "22% MP":
				tank.mp = 110
			case "cost":
				tank.learned[0].Attack.cost = 501
			case "reuse":
				tank.skillReuse = map[int32]time.Time{18: now.Add(time.Second)}
			case "disabled":
				tank.learned[0].disabled = true
			case "unlearned":
				tank.learned = nil
			case "neutral":
				clear(b.hate)
			case "distant":
				b.y += 300
			case "other party":
				mate.party.Store(nil)
			case "dead ally":
				mate.here.Store(nil)
			case "recovering":
				tank.ready = now.Add(time.Second)
			case "stun":
				tank.boosts = map[int32]herbEffect{1: {group: "STUN", until: now.Add(time.Second)}}
			}
			if err := p.coverParty(now); err != nil || len(tank.pending) != 0 || p.coverMob != nil || !p.coverUntil.IsZero() {
				t.Fatal("started unsafe provocation", err)
			}
		})
	}
}

func TestBartzTacticsRescue(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_TACTICS", "1")
	p, tank, mate, a, b := tacticsFixture(t)
	b.hate[mate] = 110
	now := time.Now()
	if err := p.coverParty(now); err != nil || p.coverMob != b || len(tank.pending) != 1 {
		t.Fatal("prevention displaced actual rescue", err)
	}
	v := *mate.view.Load()
	v.hp, v.maxHP = 20, 100
	mate.view.Store(&v)
	a.y = tank.selected.PosY + 105
	if got := bartzRescueScore(tank, mate, a, a); got != 94 {
		t.Fatalf("missing HP, distance or focus term: %d", got)
	}
}

func TestBartzTacticsRescueOrder(t *testing.T) {
	for _, mode := range []string{"off", "focus", "distance"} {
		t.Run(mode, func(t *testing.T) {
			p, tank, mate, a, b := tacticsFixture(t)
			a.hate[mate], b.hate[mate] = 110, 110
			p.focus = b
			want := b
			t.Setenv("L2SOLO_BARTZ_TACTICS", "1")
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_TACTICS", "")
				want = a
			case "distance":
				p.focus = nil
				a.y += 100
			}
			if err := p.coverParty(time.Now()); err != nil || p.coverMob != want || len(tank.pending) != 1 {
				t.Fatal("wrong rescue target", err)
			}
		})
	}
}
