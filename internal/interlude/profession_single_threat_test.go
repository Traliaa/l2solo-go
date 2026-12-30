package interlude

import (
	"testing"
	"time"
)

// Called with the rank actually learned from the profession trainer.
func checkSingleThreat(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	if w == nil || w.id != d.ID || w.dealsPhysicalDamage() || w.aura || w.area != 0 {
		t.Fatal("threat targeting", d.ID, w)
	}
	if d.ID == 15 && (w.rank != 52 || w.reach != 600 || w.escape != 1100 || w.hate != 458 || w.initial != 7 || w.cost != 28 || w.hit != 1500 || w.reuse != 60000 || w.physical()) {
		t.Fatal("Charm", w)
	}
	// Sword Singer and Bladedancer retain only the inherited ranks.
	if d.ID == 28 {
		reach, hate, cost := int32(800), int32(6542), int32(68)
		if w.rank == 12 {
			reach, hate, cost = 400, 3403, 31
		} else if w.rank != 49 && w.rank != 101 && w.rank != 141 {
			t.Fatal("unexpected rank", w.rank)
		}
		if w.reach != reach || w.escape != reach+500 || w.hate != hate || w.initial != 0 || w.cost != cost || w.hit != 1000 || w.reuse != 3000 || w.activation != 60 || !w.physical() {
			t.Fatal("Aggression", w)
		}
	}

	a := spellFixture(t, d, 2)
	n := a.visible[29]
	if d.ID == 15 {
		n.provoke(a.actor)
	}
	castShield(t, a, time.Now())
	if a.mp != 500-w.initial {
		t.Fatal("initial MP", a.mp)
	}
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("missing launch or hit", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(int) int { return 99 }); err != nil {
			t.Fatal(err)
		}
	}
	if n.hp != 10000 || n.damage[a.actor] != 0 || n.hate[a.actor] != int64(w.hate)+1 || len(a.visible[30].hate) != 0 || a.mp != 500-w.cost-w.initial {
		t.Fatal("threat effect", d.ID, n.hp, n.damage, n.hate, a.mp)
	}
}

func TestSingleThreatCharm(t *testing.T) {
	a, b := &participant{id: 1}, &participant{id: 2}
	n := &npc{hp: 100}
	n.applyCharm(a, 132)
	if n.hate != nil {
		t.Fatal("provoked a neutral target")
	}
	n.provoke(a)
	n.provoke(b)
	n.applyCharm(a, 132)
	if n.hate[a] != 133 || n.hate[b] != 1 || len(n.damage) != 0 {
		t.Fatal("signed AddHate", n.hate)
	}
	n.hate[a] = 999_999_999_999_999
	n.applyCharm(a, 132)
	if n.hate[a] != 1_000_000_000_000_000 {
		t.Fatal("AggroInfo limit")
	}
	n.castleGuard = true
	k := guardFocus{owner: a}
	n.guardAggro(k, 7, 10)
	n.guardAggro(guardFocus{owner: b}, 1, 2)
	n.setFocus(k)
	n.applyCharm(a, 132)
	if n.focus.owner != nil || n.threats[k].damage != 7 || n.threats[k].hate != 0 || n.threats[guardFocus{owner: b}].hate != 2 {
		t.Fatal("siege guard stopHating", n.threats)
	}
}

func TestSingleThreatAggression(t *testing.T) {
	for _, pair := range [][2]int{{59, 60}, {60, 59}, {60, 60}} {
		s := spellFixture(t, skillDefinition{}, 2)
		n, ally := s.visible[29], s.visible[30]
		n.data.AI.Clans = []string{"GOBLIN"}
		ally.data.AI.Clans = n.data.AI.Clans
		n.data.AI.HelpRange = 300
		n.running = true
		n.step = time.Now()
		ally.provoke(s.actor)
		rolls := 0
		w := &attackSkill{id: 28, activation: 60, hate: 2183}
		s.hateImpact(n, w, time.Now(), func(bound int) int {
			if bound != 100 || rolls >= len(pair) {
				t.Fatal("unexpected roll")
			}
			rolls++
			return pair[rolls-1]
		})
		if rolls != 2 || n.hate[s.actor] != 2184 || n.hp != 10000 || n.running != (pair[0] >= 60 && pair[1] >= 60) {
			t.Fatal("independent chances", pair, n.hate)
		}
		want := int64(1)
		if pair[1] < 60 {
			want += 200
		}
		if ally.hate[s.actor] != want || ally.hp != 10000 {
			t.Fatal("GetAgro", pair, ally.hate)
		}
	}
}

func TestAggressionCompetingHate(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 2)
	n, ally := s.visible[29], s.visible[30]
	now := time.Now()
	rival := &participant{id: 92}
	rival.here.Store(&presence{point: n.location()})
	for _, mob := range []*npc{n, ally} {
		mob.data.AI.Clans = []string{"GOBLIN"}
		mob.data.AI.HelpRange = 300
		mob.provoke(rival)
		mob.hate[rival] = 3000
		mob.running, mob.step, mob.travel = true, now, 0.5
	}
	n.victim, n.amount = rival, 24
	w := &attackSkill{id: 28, activation: 60, hate: 2183}
	s.hateImpact(n, w, now, func(int) int { return 59 })
	if n.enemy() != rival || n.hate[s.actor] != 2184 || n.hate[rival] != 3000 || n.victim != rival || n.amount != 24 {
		t.Fatal("forced hit or altered hate", n.hate)
	}
	if ally.enemy() != rival || ally.hate[s.actor] != 200 || ally.damage[s.actor] != 1 {
		t.Fatal("helper hate", ally.hate)
	}
	for _, mob := range []*npc{n, ally} {
		if mob.running || !mob.step.IsZero() || mob.travel != 0 {
			t.Fatal("old follow survived", mob.id)
		}
	}
	s.hateImpact(n, w, now, func(int) int { return 60 })
	if n.enemy() != s.actor || n.hate[s.actor] != 4367 || n.victim != rival || ally.hate[s.actor] != 200 {
		t.Fatal("failed rolls still add effectPoint", n.hate)
	}
	s.actor.here.Store(nil)
	if n.enemy() != rival || ally.enemy() != rival {
		t.Fatal("lost target retained")
	}
}

func TestAggressionIntentionBlocked(t *testing.T) {
	for _, group := range []string{"TURN_STONE", "TURN_FLEE", "STUN", "SLEEP", "PARALYZE", "casting"} {
		t.Run(group, func(t *testing.T) {
			s := spellFixture(t, skillDefinition{}, 2)
			n, ally := s.visible[29], s.visible[30]
			now := time.Now()
			n.running, n.step, n.travel = true, now, 0.75
			n.data.AI.Clans = []string{"GOBLIN"}
			ally.data.AI.Clans = n.data.AI.Clans
			n.data.AI.HelpRange = 300
			ally.provoke(s.actor)
			if group == "casting" {
				n.magic = &monsterMagic{target: s.actor}
			} else {
				n.curses = map[string]appliedCurse{group: {npcCurse: &npcCurse{group: group}, until: now.Add(time.Minute)}}
			}
			s.hateImpact(n, &attackSkill{id: 28, activation: 60, hate: 2183}, now, func(int) int { return 0 })
			if !n.running || n.step != now || n.travel != 0.75 || n.hate[s.actor] != 2184 {
				t.Fatal("blocked intention changed movement or effectPoint")
			}
			if group == "TURN_STONE" && ally.hate[s.actor] != 1 {
				t.Fatal("invulnerable target called GetAgro")
			}
		})
	}
}

func TestGetAgroCreditsBeforeAttack(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 2)
	n, helper := s.visible[29], s.visible[30]
	now := time.Now()
	rival := &participant{id: 92}
	rival.here.Store(&presence{point: n.location()})
	n.data.AI.Clans = []string{"GOBLIN"}
	n.data.AI.HelpRange = 300
	helper.data.AI.Clans = n.data.AI.Clans
	helper.provoke(rival)
	helper.hate[rival] = 100
	helper.running, helper.step, helper.travel = true, now, 0.5
	s.hateImpact(n, &attackSkill{id: 28, activation: 60, hate: 2183}, now, func(int) int { return 0 })
	if helper.enemy() != s.actor || helper.hate[s.actor] != 200 || helper.damage[s.actor] != 1 || !helper.running || helper.step != now || helper.travel != 0.5 {
		t.Fatal("helper evaluated pre-credit threat", helper.hate, helper.step)
	}
}
