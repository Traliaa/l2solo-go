package interlude

import (
	"testing"
	"time"
)

func checkSeed(t *testing.T, d skillDefinition) {
	a, b := shieldPair(t, d, 32)
	a.mp = 500
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("seed", d.ID, a.mp)
	}
	now = a.ready
	tickShield(t, a, now)
	tickShield(t, b, now)
	buff := b.boosts[d.ID]
	if a.mp != 250 || !buff.until.After(now) || b.seeds.permits(d.ID+4, now) {
		t.Fatal("seed delivery", d.ID, a.mp, buff)
	}
	n := &npc{data: &npcData{}}
	w := &attackSkill{element: d.ID - 1285, elementPower: 20}
	if b.spellAttribute(n, w, now) <= b.spellAttribute(n, w, buff.until) || w.elementPower != 20 {
		t.Fatal("power")
	}
}
func TestSeedWindows(t *testing.T) {
	now := time.Now()
	var s play
	for _, id := range []int32{1285, 1285, 1286} {
		s.applyModifier(now, herbEffect{id: id, group: "HOLY_ATTACK", until: now.Add(5 * time.Second)})
		now = now.Add(time.Second)
	}
	if len(s.boosts) != 1 || !s.seeds.permits(1288, now) || !s.seeds.permits(1289, now) || s.seeds.permits(1290, now) || s.seeds.permits(1289, now.Add(2*time.Second)) || s.seeds.permits(1288, now.Add(3*time.Second)) {
		t.Fatal(s.seeds)
	}
}
func TestFrostWall(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 3)
	a.selected.PosY += 80
	a.visible[30].y += 90
	list := a.spellTargets(a.visible[29], &attackSkill{id: 1174, area: 200}, time.Now(), func(int) int { return 0 })
	if len(list) != 2 || list[0].id != 29 || list[1].id != 31 {
		t.Fatal(list)
	}
}

func TestSeedInbox(t *testing.T) {
	_, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	q := &b.actor.shields
	q.mu.Lock()
	for _, id := range []int32{1285, 1285, 1286} {
		q.enqueue(now, shieldDelivery{herbEffect: herbEffect{id: id, level: 1, group: "HOLY_ATTACK", priority: 1, until: now.Add(5 * time.Second)}, from: 1})
	}
	q.mu.Unlock()
	if err := b.updateLife(now); err != nil {
		t.Fatal(err)
	}
	if !b.seeds.permits(1288, now) || !b.seeds.permits(1289, now) || b.boosts[1286].id != 1286 || len(b.boosts) != 1 {
		t.Fatal("merged seed counters", b.seeds, b.boosts)
	}
}

func TestOffenseRunAwayBoundary(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	w := &attackSkill{id: 1381, activation: 30}
	now := time.Now()
	n.ready = now.Add(201 * time.Millisecond)
	n.magic = &monsterMagic{target: a.actor}
	a.instantArea(n, w, now, func(int) int { return 31 })
	if n.fleeOnce != nil || n.magic.target == nil {
		t.Fatal("failed roll affected cast")
	}
	a.instantArea(n, w, now, func(int) int { return 30 })
	if n.fleeOnce == nil || n.magic.target != nil {
		t.Fatal("inclusive RunAway threshold")
	}
	n.data.Stats.Run.Speed = 500
	_, _ = a.counterWithRoll(n, now.Add(2*time.Second), func(int32) int32 { return 0 })
	if n.fleeOnce != nil || n.running || len(n.curses) != 0 {
		t.Fatal("fear renewed on arrival")
	}
}

func TestEnergyBoltSeedResistance(t *testing.T) {
	now := time.Now()
	w := &attackSkill{id: 1274, element: -1}
	n := &npc{data: &npcData{elementDefence: [6]int32{30, 50, 70}}}
	s := play{life: life{boosts: make(map[int32]herbEffect)}}
	until := now.Add(5 * time.Second)
	s.seeds.add(1285, until)
	check := func(at time.Time, want float64) {
		t.Helper()
		if got := s.spellAttribute(n, w, at); got != want || w.element != -1 || w.elementPower != 0 {
			t.Fatal("Energy Bolt attribute", got, want, w)
		}
	}
	check(now, 1)
	for i := range int32(3) {
		s.boosts[1285+i] = herbEffect{amount: 20, until: until}
		check(now, attributeFactor(float64(20-n.data.elementDefence[i])))
		check(until, 1)
		delete(s.boosts, 1285+i)
	}
	s.boosts[423] = herbEffect{spirit: &spiritSpec{}, amount: 10, until: until}
	s.boosts[1286] = herbEffect{amount: 20, until: until}
	check(now, attributeFactor(-30))
	delete(s.boosts, 1286)
	s.boosts[1285] = herbEffect{amount: 20, until: until}
	check(now, 1)
}
