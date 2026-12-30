package interlude

import (
	"fmt"
	"testing"
	"time"
)

func supplyVisit(t *testing.T, s *play, id int32) {
	t.Helper()
	for _, group := range s.game.npcs {
		for _, n := range group {
			if n.data.ID != id {
				continue
			}
			for dx := int32(-176); dx <= 176; dx += 16 {
				for dy := int32(-176); dy <= 176; dy += 16 {
					a := point{n.x + dx, n.y + dy, n.z}
					h, ok := s.game.geo.nearest(a)
					a.z = h.z
					if !ok || h.mask == 0 || distance3(a, n.point) > 200 || !s.game.geo.canSeeTarget(a, n.point) {
						continue
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					s.actor.here.Store(&presence{a, s.base().level})
					if err := s.syncNPCs(); err != nil {
						t.Fatal(err)
					}
					s.target = 0
					for range 2 {
						if err := s.process(s.ctx, packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)); err != nil {
							t.Fatal(err)
						}
					}
					if s.pageSource == n {
						return
					}
				}
			}
		}
	}
	t.Fatal("no accessible supply NPC", id)
}
func supplyTalk(t *testing.T, s *play, q, id int32, steps ...string) {
	t.Helper()
	supplyVisit(t, s, id)
	prefix := ""
	for _, v := range dwarfQuests {
		if v.id == q {
			prefix = "Script " + v.name + " "
		}
	}
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatal("missing action", id, q, s.journal[q], cmd)
		}
		if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
			t.Fatal(err)
		}
	}
	click("Script")
	if hasBypass(s.page, prefix+"talk") {
		click(prefix + "talk")
	}
	for _, a := range steps {
		click(prefix + a)
	}
}
func buySagaKey(t *testing.T, s *play, qty int32) {
	t.Helper()
	supplyVisit(t, s, 30004)
	before := s.count(57)
	if err := s.process(s.ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_Buy 3000400", s.target))); err != nil {
		t.Fatal(err)
	}
	if err := s.process(s.ctx, packet{0x1f}.ints(3000400, 1, 1661, qty)); err != nil {
		t.Fatal(err)
	}
	if s.count(1661) != qty || s.count(57) >= before {
		t.Fatal("key purchase", s.count(1661), before, s.count(57))
	}
}
func sagaIce(t *testing.T, s *play) {
	t.Helper()
	supplyTalk(t, s, 624, 31521, "31521-02.htm")
	if s.journal[624] != 1 {
		t.Fatal("start 624")
	}
	for _, id := range []int32{21319, 21314, 21321} {
		for range 50 {
			careerStrike(t, s, id, true)
		}
	}
	if s.journal[624] != 2 {
		t.Fatal("ingredients", s.count(7202), s.count(7203), s.count(7204))
	}
	supplyTalk(t, s, 624, 31521, "31521-05.htm")
	if s.count(7080) != 1 || s.count(7205) != 1 || s.count(7202)+s.count(7203)+s.count(7204) != 0 {
		t.Fatal("ice")
	}
}
func sagaStone(t *testing.T, s *play, id int) {
	t.Helper()
	q, mob := int32(605), int32(21350)
	if id%2 == 1 {
		q, mob = 611, 21324
	}
	r := routeFor(q)
	buySagaKey(t, s, 1)
	supplyTalk(t, s, q, r.agent, fmt.Sprint(r.agent, "-04.htm"))
	if s.journal[q] != 1 {
		t.Fatal("alliance", q)
	}
	s.pathDraw = func(int) int { return 0 }
	for range 100 {
		careerStrike(t, s, mob, true)
	}
	if s.count(r.badge) != 100 {
		t.Fatal("badges", s.count(r.badge))
	}
	supplyTalk(t, s, q, r.agent, fmt.Sprint(r.agent, "-12.html"))
	if s.count(r.mark) != 1 {
		t.Fatal("mark", q)
	}
	q += 4
	supplyTalk(t, s, q, r.agent, fmt.Sprint(r.agent, "-02.html"))
	supplyTalk(t, s, q, r.shaman)
	supplyTalk(t, s, q, r.chest, "open_box")
	supplyTalk(t, s, q, r.shaman)
	if s.count(7081) != 1 || s.count(1661) != 0 {
		t.Fatal("wisdom", q, s.journal[q])
	}
	s.pathDraw = nil
}
func sagaFish(t *testing.T, s *play, item int32) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	menu := func(cmd string) {
		supplyVisit(t, s, 31562)
		must(s.process(s.ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_%s", s.target, cmd))))
	}
	menu("FishSkillList")
	for _, id := range []int32{1312, 1315, 1313} {
		for rank := int32(1); rank <= 24; rank++ {
			must(s.process(s.ctx, packet{0x6c}.ints(id, rank, 1)))
			if id == 1312 {
				break
			}
		}
	}
	lure := int32(6520)
	if item == 6482 {
		lure = 6523
	}
	menu("Buy 3156200")
	must(s.process(s.ctx, packet{0x1f}.ints(3156200, 2, 6531, 1, lure, 5)))
	use := func(id int32) {
		v := s.findItem(id)
		if v == nil {
			t.Fatal("purchase", id, s.count(57))
		}
		must(s.process(s.ctx, packet{0x14}.ints(v.ObjectID, 0)))
	}
	use(6531)
	use(lure)
	var cast, pump skillDefinition
	for _, d := range s.learned {
		switch d.ID {
		case 1312:
			cast = d
		case 1313:
			pump = d
		}
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ, s.selected.Heading = 2868, 95180, -3632, 32768
	zero := func(int) int { return 0 }
	must(s.useFishing(cast, time.Now(), zero))
	a := s.fishingSession
	if a == nil || a.kind.Item != item {
		t.Fatal("fish", item, a, cast.ID, pump.ID)
	}
	must(s.fishTick(a.next, zero))
	for i := 0; i < 120 && s.fishingSession != nil; i++ {
		must(s.useFishing(pump, a.next.Add(-time.Millisecond), func(n int) int { return min(85, n-1) }))
		if s.fishingSession != nil {
			must(s.fishTick(a.next, zero))
		}
	}
	if s.count(item) != 1 {
		t.Fatal("failed catch", item, a, s.mp)
	}
	rod, _ := s.fishingGear()
	if rod == nil {
		t.Fatal("missing rod")
	}
	must(s.process(s.ctx, packet{0x14}.ints(rod.ObjectID, 0)))
}
func sagaMeat(t *testing.T, s *play) {
	t.Helper()
	supplyTalk(t, s, 631, 31537, "31537-03.htm")
	if s.journal[631] != 1 {
		t.Fatal("no farm quest")
	}
	supplyVisit(t, s, 31366)
	send := func(b packet) {
		t.Helper()
		if err := s.process(s.ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	send(packet{0x21}.text(fmt.Sprintf("npc_%d_Buy 3136600", s.target)))
	send(packet{0x1f}.ints(3136600, 1, 6643, 3))
	if s.count(6643) != 3 {
		t.Fatal("no spice")
	}
	beast := findFarmBeast(t, s)
	s.pathDraw = func(int) int { return 0 }
	defer func() { s.pathDraw = nil }()
	for _, id := range []int32{21452, 21460} {
		a := position(s.selected)
		send(packet{4}.ints(beast.id, a.x, a.y, a.z).bytes(0))
		if s.target != beast.id {
			t.Fatal("cannot target", beast.data.ID)
		}
		send(packet{0x14}.ints(s.findItem(6643).ObjectID, 0))
		for n := range s.career.objects {
			if n.data.ID == id {
				beast = n
			}
		}
		if beast.data.ID != id {
			t.Fatal("growth", id, s.count(6643))
		}
	}
	careerStrike(t, s, 21460, true)
	if s.count(7546) != 1 || s.count(6643) != 1 {
		t.Fatal("farm drop", s.count(7546))
	}
}

func liveFarmBeast(n *npc) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hp > 0
}

func findFarmBeast(t *testing.T, s *play) *npc {
	t.Helper()
	var beast *npc
	for _, cell := range s.game.npcs {
		for _, n := range cell {
			if n.data.ID != 21451 || !liveFarmBeast(n) {
				continue
			}
			h, ok := s.game.geo.nearest(n.location())
			if !ok || h.mask == 0 {
				continue
			}
			a := n.location()
			a.z = h.z
			if distance3(a, n.location()) > 40 || !s.game.geo.canSeeTarget(a, n.location()) {
				continue
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
			s.actor.here.Store(&presence{a, s.base().level})
			if err := s.syncNPCs(); err != nil {
				t.Fatal(err)
			}
			beast = n
			break
		}
		if beast != nil {
			break
		}
	}
	if beast == nil {
		t.Fatal("no accessible beast")
	}
	return beast
}
