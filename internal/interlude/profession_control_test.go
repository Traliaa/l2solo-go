package interlude

import (
	"testing"
	"time"
)

func equipControl(s *play, id int32) {
	if id == 358 {
		equipTestWeapon(s, itemDef{weaponType: "DAGGER", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		return
	}
	gear := bag{{def: itemDef{kind: 1, slot: 8, stats: map[string]int32{"rShld": 20, "sDef": 47}}}}
	gear[0].EquippedSlot = 8
	s.bags = map[int32]bag{s.selected.ObjectID: gear}
}
func checkControlLesson(t *testing.T, d skillDefinition) {
	t.Helper()
	now := time.Now()
	s := spellFixture(t, d, 2)
	castShield(t, s, now)
	if len(s.pending) != 0 || s.mp != 500 {
		t.Fatal("missing weapon", d.ID)
	}
	equipControl(s, d.ID)
	before, _, _ := s.attributes()
	castShield(t, s, now)
	for range 2 {
		if len(s.pending) != 1 {
			t.Fatal("control phase", d.ID, len(s.pending))
		}
		h := s.pending[0]
		s.pending = nil
		now = h.at
		if err := s.elementImpact(h, now, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	n := s.visible[29]
	if n.hp != 10000 || s.mp != 500-d.Attack.cost {
		t.Fatal("control damage or MP", d.ID, n.hp, s.mp)
	}
	if d.ID == 368 {
		after, _, _ := s.attributes()
		if n.hate[s.actor] != 3993 || s.visible[30].hate[s.actor] != 3993 || after.pDef-before.pDef != 5400 || after.mDef-before.mDef != 4050 || after.traits.cancel != -80 || !s.controlled(now, true) || s.controlled(now, false) || s.controlled(now.Add(30*time.Second), true) {
			t.Fatal("vengeance", n.hate, after.pDef-before.pDef, after.mDef-before.mDef, after.traits.cancel)
		}
	} else {
		c := d.Attack.curse
		if n.curses[c.group].until != now.Add(c.life) || len(s.visible[30].curses) != 0 {
			t.Fatal("control lifetime or target", d.ID, n.curses)
		}
		if d.ID == 358 && (!n.turned || n.facing != s.selected.Heading || n.hate[s.actor] != 0) {
			t.Fatal("bluff", n.facing, n.hate)
		}
	}
	checkControlMatch(t, d)
}
func checkControlMatch(t *testing.T, d skillDefinition) {
	t.Helper()
	a, b := shieldPair(t, d, 16)
	a.mp = 500
	equipControl(a, d.ID)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("match")
	}
	syncPlayers(t, a, b, a)
	now := time.Now()
	b.target = b.actor.id
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("match cast", d.ID)
	}
	for len(a.pending) > 0 {
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if h.support != nil {
			err = h.support(now)
		} else {
			err = a.elementImpact(h, now, func(int) int { return 0 })
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(b.seat.hits) != 1 {
		t.Fatal("no control event", d.ID)
	}
	old := b.health
	if err = b.matchTickAt(now); err != nil || b.health != old || a.mp != 500-d.Attack.cost {
		t.Fatal("duel", d.ID, err, b.health, a.mp)
	}
	if d.ID == 368 && b.target != a.actor.id {
		t.Fatal("no provocation")
	}
}
func TestShieldControl(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 16)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("match")
	}
	syncPlayers(t, a, b, a)
	now := time.Now()
	b.target = a.actor.id
	b.pending = []impact{{}}
	for _, id := range []int32{352, 358, 353} {
		c := &npcCurse{group: "STUN", priority: 1, life: 2 * time.Second}
		if id == 358 {
			c.life = 9 * time.Second
		}
		if id == 353 {
			c.group = "SILENCE_PHYSICAL"
			c.life = time.Minute
		}
		w := &attackSkill{id: id, rank: 1, magicLevel: 77, activation: 40, curse: c}
		v := *b.actor.view.Load()
		v.traits.mirrorPhys = 100
		if ok, ref := w.strikeDebuff(&v, template{}, func(int) int { return 0 }); !ok || !ref {
			t.Fatal("mirror")
		}
		b.seat.hits <- matchHit{animation: packet{5}, control: controlHit{rotate: id == 358, heading: 123, cancel: true}, debuff: w}
		if err = b.matchTickAt(now); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.pending) > 0 || b.target != 0 || b.selected.Heading != 123 || !b.controlled(now.Add(8*time.Second), false) || b.controlled(now.Add(9*time.Second), false) || !b.physicalMuted(now.Add(59*time.Second)) || b.physicalMuted(now.Add(time.Minute)) {
		t.Fatal("control interaction", b.boosts, b.selected.Heading, b.target)
	}
}
func TestBluffIndependentDraws(t *testing.T) {
	w := attackSkill{id: 358, magicLevel: 77, turnRate: 100, cancelRate: 100, forgetRate: 40}
	draws := []int{89, 90, 29}
	h := w.controlRoll(77, 40, 18, 1, false, func(int) int { v := draws[0]; draws = draws[1:]; return v })
	if !h.rotate || h.cancel || !h.forget || h.heading != 18 {
		t.Fatal(h)
	}
}

func TestVengeanceEmptyAndMute(t *testing.T) {
	w := &attackSkill{id: 368, rank: 1, magicLevel: 77, aura: true, area: 200, escape: 200, hit: 1000, reuse: 10000, cost: 35, activation: 60}
	d := skillDefinition{ID: 368, DisplayID: 368, DisplayLevel: 1, Attack: w}
	s := spellFixture(t, d, 0)
	s.target = 0
	equipControl(s, d.ID)
	now := time.Now()
	s.applyModifier(now, herbEffect{id: 353, group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)})
	castShield(t, s, now)
	if len(s.pending) > 0 || s.mp != 500 {
		t.Fatal("shield slam failed to block vengeance")
	}
	now = now.Add(time.Minute)
	castShield(t, s, now)
	for range 2 {
		if len(s.pending) != 1 {
			t.Fatal("empty aura")
		}
		h := s.pending[0]
		s.pending = nil
		now = h.at
		if err := s.elementImpact(h, now, func(int) int { t.Fatal("unexpected roll"); return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	if s.mp != 465 || !s.controlled(now, true) || s.controlled(now, false) {
		t.Fatal("empty aura self effect")
	}
	if w.controlRoll(77, 30, 0, 1, true, func(int) int { return 60 }).provoke || !w.controlRoll(77, 30, 0, 1, true, func(int) int { return 59 }).provoke {
		t.Fatal("target probability")
	}
}
