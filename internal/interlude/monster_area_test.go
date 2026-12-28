package interlude

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestMonsterAreaRadius(t *testing.T) {
	a, b := &peerView{}, &peerView{}
	a.radius, b.radius = 8.9, 10.9
	b.z = 218
	if !withinMonsterArea(a, b, 200) {
		t.Fatal("inclusive collision boundary")
	}
	b.z++
	if withinMonsterArea(a, b, 200) {
		t.Fatal("vertical distance ignored")
	}
}

func TestMonsterAreaWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20900-20999.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var spider *npcData
	for _, d := range rows {
		if d.ID == 20926 {
			spider = d
		}
	}
	if spider == nil {
		t.Fatal("missing Poison Araneid")
	}
	pack := gamePack{npcs: cells{{}: {{data: spider}}}}
	if err = pack.loadMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	w := spider.dotSkills[1][0]
	if w == nil || w.id != 4036 || w.rank != 2 || w.area != 200 || w.cost != 29 || w.curse.value != 24 || w.activation != 35 {
		t.Fatal(w)
	}
	if chance := w.monsterChance(spider, &statMods{}, template{level: 25, con: 50, mDef: 100}); math.Abs(chance-13*1.01*math.Sqrt(44)*1.14*11/100) > 1e-8 {
		t.Fatal(chance)
	}
	a, b := shieldPair(t, shieldSkill(1040), 200)
	cls := a.game.classes[0]
	cls.mDef = 10
	a.game.classes[0] = cls
	n := &npc{id: 999, data: spider, hp: 100, point: position(a.selected)}
	n.x += 1
	n.hate = map[*participant]int64{a.actor: 1}
	now := time.Now()
	zero := func(int32) int32 { return 0 }
	respond := func(s *play, at time.Time) {
		t.Helper()
		if err := s.respondWithRoll(n, at, zero); err != nil {
			t.Fatal(err)
		}
	}
	start := func() {
		syncPlayers(t, b, a)
		respond(a, now)
		if n.magic == nil || n.magic.target != a.actor || !n.ready.After(now) {
			t.Fatal("no cast")
		}
	}
	start()
	if len(n.magic.targets) != 2 || n.ready.Sub(now) != 1999*time.Millisecond || n.magic.ready.Sub(now) != 8*time.Second {
		t.Fatal("cast parameters", n.ready.Sub(now), n.magic.ready.Sub(now), len(n.magic.targets))
	}
	mp := n.magic.mp
	respond(a, n.ready.Add(-shieldFlight))
	rolls := 0
	roll := func(int32) int32 {
		rolls++
		if rolls == 1 {
			return 25
		}
		return 0
	}
	hitAt := n.ready
	var wg sync.WaitGroup
	for _, s := range []*play{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.respondWithRoll(n, hitAt, roll); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if rolls != 2 || n.magic.mp != mp-29 || len(n.magic.targets) != 0 {
		t.Fatal("duplicate resolution", rolls, n.magic.mp)
	}
	for _, s := range []*play{a, b} {
		if err = s.updateLife(n.ready); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.boosts) != 0 || b.boosts[4036].amount != 24 {
		t.Fatal("individual resistance", a.boosts, b.boosts)
	}
	now = n.magic.ready
	b.selected.PosX = a.selected.PosX + 201
	start()
	if len(n.magic.targets) != 1 {
		t.Fatal("outside radius")
	}
	b.selected.PosX = a.selected.PosX + 1
	b.publishPeer()
	respond(a, n.ready)
	if len(b.actor.shields.pending) != 0 {
		t.Fatal("late arrival added")
	}
	now = n.magic.ready
	start()
	b.selected.PosX += 1200
	b.publishPeer()
	respond(a, n.ready.Add(-shieldFlight))
	if len(n.magic.targets) != 1 {
		t.Fatal("escape range")
	}
	respond(a, n.ready)
	now = n.magic.ready
	b.selected.PosX = a.selected.PosX + 10
	start()
	respond(a, n.ready.Add(-shieldFlight))
	b.leave()
	b.enter()
	b.publishPeer()
	respond(a, n.ready)
	if len(b.actor.shields.pending) != 0 {
		t.Fatal("effect crossed sessions")
	}

	now = n.magic.ready
	b.selected.PosX = a.selected.PosX + 20
	start()
	if len(n.magic.targets) != 2 {
		t.Fatal("missing second target")
	}
	a.leave()
	respond(b, n.ready)
	if len(b.actor.shields.pending) != 1 || b.actor.shields.pending[0].id != 4036 {
		t.Fatal("primary logout cancelled other target")
	}
}
