package interlude

import (
	"math"
	"testing"
	"time"
)

func TestFieldRates(t *testing.T) {
	d := npcData{Level: 1, Groups: []dropGroup{{Chance: 70, Items: []dropEntry{{ID: 57, Chance: 100}, {ID: 18, Chance: 50}}}}}
	for _, tc := range []struct {
		level int32
		roll  float64
		want  int
	}{{1, .34, 2}, {1, .35, 1}, {1, .7, 0}, {11, .25, 1}, {16, .11, 0}, {16, .09, 2}} {
		if v := d.roll(tc.level, func() float64 { return tc.roll }); len(v) != tc.want {
			t.Fatal(tc, v)
		}
	}
}
func checkField(t *testing.T, p gamePack) {
	t.Helper()
	counts := map[int32]int{}
	var wolf *npc
	for _, n := range p.mobiles {
		counts[n.data.ID]++
		if n.data.ID == 20120 {
			wolf = n
		}
		for _, g := range n.data.Groups {
			for _, d := range g.Items {
				if _, ok := p.defs[d.ID]; !ok {
					t.Fatal("unresolved drop", d.ID)
				}
			}
		}
	}
	if len(counts) != 21 || counts[18342] != 80 || counts[20120] != 32 || counts[20432] != 8 || counts[20545] != 13 {
		t.Fatal(counts)
	}
	bad := *wolf.data
	bad.Stats.Defence.Physical = 0
	if bad.validStarter() {
		t.Fatal("zero defence accepted")
	}
	s := testFighter(p, 0, wolf)
	now := time.Now()
	if err := s.land(wolf, now, 4); err != nil {
		t.Fatal(err)
	}
	if err := s.respond(wolf, now); err != nil || wolf.victim != s.actor {
		t.Fatal("wolf did not retaliate", err)
	}
	wolf.battle = battle{}
	wolf.hp = wolf.maxHP
	before, _, _ := s.attributes()
	s.health = 2
	s.setMana(1)
	for id := int32(8600); id <= 8614; id++ {
		if len(p.defs[id].herb) == 0 {
			t.Fatal(id)
		}
	}
	apply := func(id int32, at time.Time) {
		if err := s.applyHerb(&pile{id: 100, item: id}, p.defs[id].herb, at); err != nil {
			t.Fatal(err)
		}
	}
	apply(8614, now)
	if s.health != before.hp || float64(s.mp) != before.mp {
		t.Fatal("recovery", s.health, s.mp)
	}
	apply(8612, now)
	buff, _, _ := s.attributes()
	if len(s.boosts) != 3 || buff.pSpeed <= before.pSpeed || buff.attack <= before.attack || buff.crit <= before.crit {
		t.Fatal("warrior")
	}
	apply(8612, now.Add(time.Second))
	apply(8613, now)
	apply(8611, now)
	if len(s.boosts) != 6 || s.speed() <= int(before.run) {
		t.Fatal("combined buffs")
	}
	if err := s.updateLife(now.Add(300 * time.Second)); err != nil || len(s.boosts) != 3 {
		t.Fatal("refresh", err)
	}
	if err := s.updateLife(now.Add(301 * time.Second)); err != nil || len(s.boosts) != 0 {
		t.Fatal("expiration", err)
	}
	after, _, _ := s.attributes()
	if after.attack != before.attack || after.pSpeed != before.pSpeed {
		t.Fatal("buff leaked")
	}
}
func checkLootDB(t *testing.T, s *play, now time.Time) {
	t.Helper()
	for i, id := range []int32{1864, 1864, 11, 11, 1060, 1060, 8613} {
		o := int32(0x30001000 + i)
		v := &pile{point: position(s.selected), id: o, item: id, at: now, duration: time.Minute, count: 1}
		s.game.ground.items[o] = v
		s.seen[o] = v
		if err := s.pick(o, now); err != nil {
			t.Fatal(id, err)
		}
	}
	if err := s.loadBags(s.ctx); err != nil {
		t.Fatal(err)
	}
	var pot int32
	stacks := map[int32]int{}
	for _, v := range s.bag() {
		stacks[v.ItemID]++
		if v.ItemID == 1060 {
			pot = v.ObjectID
		}
		if v.ItemID == 1864 && v.Quantity != 2 {
			t.Fatal("material quantity")
		}
	}
	if stacks[11] != 2 || stacks[1864] != 1 || stacks[1060] != 1 || stacks[8613] != 0 || len(s.boosts) != 2 {
		t.Fatal(stacks)
	}
	s.health = 2
	use := func(at time.Time) {
		for i := range s.bag() {
			v := &s.bag()[i]
			if v.ObjectID == pot {
				if err := s.drink(s.ctx, v, at); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatal("missing potion")
	}
	use(now)
	use(now)
	if s.potion.period() != 1998*time.Millisecond {
		t.Fatal("period")
	}
	s.healOverTime(now.Add(1998*time.Millisecond), 200)
	if math.Abs(s.health-17.984) > .001 {
		t.Fatal("potion tick", s.health)
	}
	use(now.Add(10 * time.Second))
	if err := s.loadBags(s.ctx); err != nil {
		t.Fatal(err)
	}
	for _, v := range s.bag() {
		if v.ItemID == 1060 {
			t.Fatal("empty stack")
		}
	}
}
