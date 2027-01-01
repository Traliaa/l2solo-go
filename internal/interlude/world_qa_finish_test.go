package interlude

import (
	"fmt"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func TestQASecondMaster(t *testing.T) {
	for i, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			master := [...]int32{30109, 30109, 30474, 30513, 30677}[i]
			action := [...]int{5, 20, 0, 46, 57}[i]
			proofs := [...][3]int32{{2633, 2734, 2820}, {2633, 3140, 2820}, {2633, 3172, 3307}, {2627, 3203, 3276}, {3119, 3238, 2867}}[i]
			m := &courseMap{racial: true, populationSecond: true, byID: map[int32][]*npc{master: {{data: &npcData{ID: master}}}}}
			script := warsmithScript
			if path.first == 56 {
				s.game.dwarves = &dwarfPack{}
				s.game.report.Warsmith = true
			} else {
				s.career = &career{}
				for _, route := range pr.Routes(int(path.first)) {
					if route.Class != int(path.second) {
						continue
					}
					script = "Script " + route.Script()
					bag := map[int]int{}
					for _, id := range proofs {
						bag[int(id)] = 1
					}
					pages := map[string]string{route.Entry(): fmt.Sprintf(`<a action="bypass %s %d">`, script, action), route.Response(40, bag): "done"}
					s.game.careers = &careerPack{pages: map[string]map[string]string{route.Script(): pages}}
					if got, ok := pr.Promotion(int(master), int(path.first), action, 40, bag); !ok || got.Class != int(path.second) {
						t.Fatal("server promotion", got)
					}
				}
			}
			for j, id := range proofs {
				s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, ObjectID: int32(10 + j), Quantity: 1, EquippedSlot: -1}})
			}
			s.selected.Xp = 3900
			if s.careerStep(m).npc == master {
				t.Fatal("early promotion")
			}
			s.selected.Xp = 4000
			for _, id := range proofs {
				item := s.findItem(id)
				item.Quantity = 0
				if s.careerStep(m).npc == master {
					t.Fatal("missing proof", id)
				}
				item.Quantity = 1
			}
			step := s.careerStep(m)
			if step.npc != master || len(step.commands) < 2 || step.commands[len(step.commands)-1] != fmt.Sprintf("%s %d", script, action) {
				t.Fatal("promotion", step)
			}
			if path.first == 56 && step.commands[1] != warsmithScript+" 30512-03.htm" {
				t.Fatal("shared blacksmith dialogue", step)
			}
			if path.first == 56 {
				// Reuse the synthetic proof/level fixture to exercise the ordinary planner.
				s.qaPilot = false
				s.user = "w1_starter_000024"
				s.selected.OwnerName, s.actor.owner = s.user, s.user
				verifySmith := func(want int32) {
					t.Helper()
					got := s.careerStep(m)
					if got.npc != want || want != 0 && (len(got.commands) != 3 || got.commands[1] != warsmithScript+" 30512-03.htm" || got.commands[2] != warsmithScript+" 57") {
						t.Fatalf("ordinary smith wanted %d, got %+v", want, got)
					}
				}
				verifySmith(master)
				delete(m.byID, master)
				m.byID[30511] = []*npc{{data: &npcData{ID: 30511}, point: position(s.selected)}}
				verifySmith(0)
				for _, id := range []int32{30512, 30677, 30687, 30847, 30897, 31272, 31317, 31961} {
					m.byID[id] = []*npc{{data: &npcData{ID: id}, point: position(s.selected)}}
					verifySmith(id)
					delete(m.byID, id)
				}
				m.byID[30512] = []*npc{{data: &npcData{ID: 30512}}}
				m.byID[30677] = []*npc{{data: &npcData{ID: 30677}, point: position(s.selected)}}
				verifySmith(30677)
			}
			s.selected.ClassID = path.second
			s.bags[1] = s.bags[1][:1]
			if step := s.careerStep(m); step.npc != 0 || len(step.mobs) != 0 {
				t.Fatal("replayed transfer", step)
			}
		})
	}
}

func TestQAFinalAward(t *testing.T) {
	for _, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.selected.ClassID, s.selected.Xp = path.second, 4900
			now := time.Now()
			a := qaActor{path: path, session: worldTrio{members: []*play{s}}}
			a.snapshot()
			a.watch.observe(now, path, a.current)
			for i := 1; i < qaLimit; i++ {
				if reason, stop := a.watch.observe(now.Add(time.Duration(i)*qaInterval), path, a.current); reason != "no_progress" || stop {
					t.Fatal(reason, stop)
				}
			}
			s.actor.publishAward(storage.AwardInterludeRow{Xp: 5000})
			a.snapshot()
			if reason, stop := a.watch.observe(now.Add(qaLimit*qaInterval), path, a.current); reason != "complete" || !stop || a.current.xp != 5000 || s.selected.Xp != 4900 {
				t.Fatal(reason, stop, a.current)
			}
			for _, class := range []int32{path.first, path.second} {
				fresh := qaActor{path: path, id: trioID{class: class}, current: qaProgress{class: class, xp: 5000}}
				if err := fresh.prepare(s.game, &courseMap{}); err != nil {
					t.Fatal(err)
				}
				want := "complete"
				if class != path.second {
					want = "missing_transfer"
				}
				if reason, stop := fresh.watch.observe(now, path, fresh.current); reason != want || !stop {
					t.Fatal("readmission", reason)
				}
			}
		})
	}
}

func TestQAPromotedGear(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "")
	for _, path := range qaPaths {
		s := qaMidHunter(t, path)
		s.selected.ClassID, s.selected.Xp = path.second, 4000
		for i, kind := range []string{"BLUNT", "DAGGER", "BLUNT"} {
			d := bartzTestWeapon(kind, int32(50+i*50))
			d.grade = []string{"C", "C", "B"}[i]
			id := int32(11 + i)
			s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{ItemID: id, ObjectID: id, Quantity: 1, EquippedSlot: -1}, def: d})
		}
		if id := s.gearUpgrade(); id != 11 {
			t.Fatal(path.name, id)
		}
		s.qaPilot = false
		if id := s.gearUpgrade(); id != 12 {
			t.Fatal("normal gear score changed", path.name, id)
		}
	}
}

func TestQAPaidGateFallback(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s := qaMidHunter(t, qaPaths[0])
	s.game.geo = geo
	s.selected.ClassID, s.selected.PosX = qaPaths[0].second, regionX+5
	from := position(s.selected)
	dest := point{from.x + 6000, from.y, from.z}
	// Both gates are in range across the region boundary, without sight.
	g1 := &npc{id: 71, data: &npcData{ID: 30001, Type: "Teleporter"}, point: point{regionX - 5, from.y, from.z}}
	g2 := &npc{id: 72, data: &npcData{ID: 30002, Type: "Teleporter"}, point: point{regionX - 15, from.y, from.z}}
	s.visible = map[int32]*npc{71: g1, 72: g2}
	s.game.gates = map[int32][]destination{
		30001: {{X: dest.x, Y: dest.y, Z: dest.z, Fee: 5000, Item: 57}},
		30002: {{X: dest.x, Y: dest.y, Z: dest.z, Fee: 3000, Item: 57}},
	}
	m := &courseMap{gates: []*npc{g1, g2}}
	p := huntingParty{members: []*play{s}, campus: m, home: dest}
	now := time.Date(2026, 1, 7, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		xp    int64
		money int32
		want  *npc
	}{{4000, 0, g1}, {4100, 2999, nil}, {4100, 3000, g2}, {4100, 5000, g1}} {
		s.selected.Xp, s.bag()[0].Quantity = tc.xp, tc.money
		if n, _ := m.gate(s, dest, now); n != tc.want {
			t.Fatal("fare", tc)
		}
	}
	a := qaActor{path: qaPaths[0], session: worldTrio{members: p.members}}
	a.snapshot()
	a.watch.observe(now, a.path, a.current)
	for i, want := range m.gates {
		at := now.Add(time.Duration(i) * time.Second)
		n, index := m.gate(s, dest, at)
		if n != want || p.qaAvoidField(at, n) {
			t.Fatal("gate selection", i)
		}
		if err := s.walkViaGate(dest, n, index, at); err != nil {
			t.Fatal(err)
		}
	}
	at := now.Add(time.Minute)
	if n, _ := m.gate(s, dest, at); n != g1 || !p.qaAvoidField(at, n) || s.qaTravel.failedField != dest || s.qaTravel.failures != 3 || position(s.selected) != from || s.count(57) != 5000 {
		t.Fatal("second refusal renewed deadline or charged fare", s.qaTravel)
	}
	for i := 1; i <= qaLimit; i++ {
		a.snapshot()
		if reason, stop := a.watch.observe(now.Add(time.Duration(i)*qaInterval), a.path, a.current); reason != "no_progress" || stop != (i == qaLimit) {
			t.Fatal(i, reason, stop)
		}
	}
}

func TestQATeacherApproachDeadline(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.selected.ClassID, s.selected.Xp = 53, 1400
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 125093, -192776, -2816
	from := position(s.selected)
	dest := point{from.x + 6000, from.y, from.z}
	trip := &courseTrip{actor: s, step: courseStep{npc: 30527, lesson: skillLearn{ID: 42, Level: 1}}}
	p := huntingParty{members: []*play{s}, trip: trip}
	now := time.Now()
	s.qaTravel.stalled(now, from, dest)
	s.qaTravel.rejectGate(&npc{data: &npcData{ID: 30001}}, from, dest, now.Add(59*time.Second))
	at := now.Add(time.Minute)
	if busy, err := p.qaTripWalk(dest, at); busy || err != nil || p.trip != nil || s.qaTravel.npc != 30527 || s.qaTravel.reason != "no_approach" || !s.qaHunting(at.Add(2*qaInterval)) {
		t.Fatal("teacher retry", busy, err, s.qaTravel)
	}
}

func TestQAPromotedFields(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, path := range qaPaths {
		s := qaMidHunter(t, path)
		s.game.geo = geo
		s.selected.ClassID = path.second
		from := position(s.selected)
		m := &courseMap{grounds: map[int32][]*npc{}}
		p := huntingParty{members: []*play{s}, campus: m}
		for _, level := range []int32{40, 44, 49} {
			at := point{from.x + 6000 + (level-40)*250, from.y, from.z}
			n := &npc{id: level, data: &npcData{ID: 20000 + level, Level: level, Type: "Monster"}, point: at, hp: 1, maxHP: 1}
			n.data.Reward.XP = 10
			m.grounds[level] = []*npc{n}
			s.selected.Xp = int64(level) * 100
			p.chooseField(now)
			if !p.fieldFound || p.home != at {
				t.Fatal(path.name, level, p.home)
			}
			p.qaAnchor(s)
			p.chooseField(now)
			if !p.fieldFound || p.home != at {
				t.Fatal("readmission", path.name, level, p.home)
			}
		}
	}
}
