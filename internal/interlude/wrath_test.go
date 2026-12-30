package interlude

import (
	"testing"
	"time"
)

func TestWrathMatch(t *testing.T) {
	w := &attackSkill{id: 320, rank: 10, cpPercent: 30, cost: 83, hit: 1080, cool: 720, reach: 40, area: 80, escape: 400, reuse: 120000, weapons: []string{"POLE"}, minTargets: 5, extraTargets: 12}
	checkWrathMatch(t, skillDefinition{ID: 320, DisplayID: 320, DisplayLevel: 10, Attack: w}, 83)
}
func checkWrathMatch(t *testing.T, d skillDefinition, cost int32) {
	t.Helper()
	a, b := shieldPair(t, d, 16)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("sync")
	}
	syncPlayers(t, a, b, a)
	now := time.Now()
	a.mp = 500
	equipTestWeapon(a, itemDef{weaponType: "SWORD"})
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 500 {
		t.Fatal("weapon")
	}
	equipTestWeapon(a, itemDef{weaponType: "POLE", stats: map[string]int32{"pAtkSpd": 325}})
	a.mp = cost - 1
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != cost-1 {
		t.Fatal("mp")
	}
	a.mp = 500
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 || a.pending[0].support == nil {
			t.Fatal("launch or hit")
		}
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if err = h.support(now); err != nil {
			t.Fatal(err)
		}
	}
	b.matchCP = 107
	hp := b.health
	if err = b.matchTickAt(now); err != nil || b.matchCP != 75 || b.health != hp || a.mp != 500-cost {
		t.Fatal(err, b.matchCP, b.health, a.mp)
	}
	castShield(t, a, now.Add(time.Second))
	if len(a.pending) != 0 || a.mp != 500-cost {
		t.Fatal("reuse")
	}
}

func TestWrathFront(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 3)
	now := time.Now()
	n, near, rear := a.visible[29], a.visible[30], a.visible[31]
	rear.y = a.selected.PosY - 10
	w := &attackSkill{id: 320, cpPercent: 7, cost: 73, area: 80, hate: 307, minTargets: 5, extraTargets: 12}
	roll := func(int) int { return 0 }
	targets := a.spellTargets(n, w, now, roll)
	if len(targets) != 2 || targets[1] != near {
		t.Fatal("front", targets)
	}
	if err := a.elementImpact(impact{spell: w, targets: targets}, now, roll); err != nil || n.hp != 10000 || near.hp != 10000 || near.hate[a.actor] != 308 || len(rear.hate) > 0 || a.mp != 427 {
		t.Fatal(err, n.hp, near.hp, a.mp)
	}
}

func TestWrathSplashBackpressure(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 16)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("sync")
	}
	syncPlayers(t, a, b, a)
	now := time.Now()
	a.mp = 500
	w := &attackSkill{id: 320, rank: 170, cost: 53, cpPercent: 30, escape: 400, hate: 333}
	n := &npc{id: 29, hp: 10000, maxHP: 10000, point: position(a.selected), data: &npcData{Type: "Monster", Level: 1}}
	a.visible = map[int32]*npc{29: n}
	h := impact{spell: w, targets: []*npc{n}, recipient: a.wrathPeer(w)}
	if h.recipient.actor != b.actor {
		t.Fatal("missing opponent")
	}
	q := b.seat.hits
	if len(q) != 0 || cap(q) == 0 {
		t.Fatal("expected an empty buffered seat")
	}
	for i := 0; i < cap(q); i++ {
		q <- matchHit{}
	}
	roll := func(int) int { return 0 }
	if err = a.elementImpact(h, now, roll); err != nil || a.mp != 500 || len(n.hate) != 0 || len(q) != cap(q) {
		t.Fatal("partial impact", err, a.mp, n.hate)
	}
	for len(q) > 0 {
		if (<-q).cpPercent != 0 {
			t.Fatal("replaced hit")
		}
	}
	if err = a.elementImpact(h, now, roll); err != nil || a.mp != 447 || n.hate[a.actor] != 334 || len(q) != 1 {
		t.Fatal("retry", err, a.mp, n.hate, len(q))
	}
	b.matchCP = 107
	if err = b.matchTickAt(now); err != nil || b.matchCP != 75 {
		t.Fatal(err, b.matchCP)
	}
}
