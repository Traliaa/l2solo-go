package interlude

import (
	"fmt"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func qaMidHunter(t *testing.T, path qaPath) *play {
	t.Helper()
	s := stockHunter(t, 0, 0)
	t.Cleanup(s.leave)
	s.qaPilot = true
	s.user, s.selected.OwnerName, s.actor.owner = path.login, path.login, path.login
	s.selected.ClassID = path.first
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	tpl := s.game.classes[0]
	tpl.curve = &experienceData{Max: 52, ToLevel: make([]int64, 52)}
	tpl.gains = map[int]levelGain{}
	for level := 2; level <= 51; level++ {
		tpl.curve.ToLevel[level] = int64(level) * 100
		tpl.gains[level] = levelGain{Level: level, HP: 100, MP: 100}
	}
	for _, class := range []int32{path.first, path.second} {
		tpl.class = class
		s.game.classes[class] = tpl
	}
	return s
}

func TestQAMidTrial(t *testing.T) {
	for i, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			id := [...]int{212, 212, 212, 211, 216}[i]
			start := [...]int32{30109, 30109, 30109, 30644, 30103}[i]
			m := &courseMap{racial: true, populationSecond: true, byID: map[int32][]*npc{start: {{data: &npcData{ID: start}}}}}
			var proofs [3]int32
			if id == 216 {
				s.game.dwarves = &dwarfPack{}
				s.game.report.Warsmith = true
				copy(proofs[:], warsmithPath.proofs)
			} else {
				for _, route := range pr.Routes(int(path.first)) {
					if route.Class == int(path.second) {
						for k, v := range route.Proofs() {
							proofs[k] = int32(v)
						}
					}
				}
				// Minimal server rules exercise Propose and the advertised link.
				script := fmt.Sprintf("Q%05d_Test", id)
				rules, err := pr.ReadRules([]byte(fmt.Sprintf(`{"Script":"%s","AddStartNpc":[%d],"AddTalkId":[%d],"Events":{"onTalk":{"Op":"block","Args":[{"Op":"return","Args":[{"Op":"s:start.htm"}]}]},"onEvent":{"Op":"block","Args":[{"Op":"call:st.startQuest"}]},"onKill":{"Op":"block"}}}`, script, start, start)))
				if err != nil {
					t.Fatal(err)
				}
				s.game.careers = &careerPack{rules: map[int]*pr.Rules{id: &rules}, pages: map[string]map[string]string{script: {"start.htm": `<a action="bypass Script ` + script + ` begin">`}}}
				s.career = &career{}
			}
			s.selected.Xp = 3400
			if step := s.careerStep(m); step.npc != 0 || step.trial != 0 {
				t.Fatal("early trial", step)
			}
			s.selected.Xp = 3500
			if id == 216 {
				s.bag()[0].Quantity = 1999
				if s.careerStep(m).npc != 0 {
					t.Fatal("guild fee bypass")
				}
				s.bag()[0].Quantity++
			}
			if step := s.careerStep(m); step.npc != start || step.trial != id || len(step.commands) < 2 {
				t.Fatal("start", step)
			}
			// A fresh actor reads committed inventory, not the previous trip.
			a := qaActor{path: path, session: worldTrio{members: []*play{s}}}
			s.journal[id] = 1
			a.snapshot()
			if a.current.quest != int32(id) || a.current.stage != 1 {
				t.Fatal(a.current)
			}
			for k, proof := range proofs {
				var item held
				item.ItemID, item.Quantity, item.EquippedSlot = proof, 1, -1
				s.bags[1] = append(s.bags[1], item)
				a.party.trip = &courseTrip{actor: s, step: courseStep{trial: int(a.current.quest)}}
				a.snapshot()
				if a.current.quest != 0 {
					t.Fatal("premature trial", k, a.current)
				}
				now := time.Now()
				var watch qaWatch
				watch.observe(now, path, a.current)
				a.party.trip = nil
				for window := 1; window <= qaLimit; window++ {
					s.selected.PosX += 300
					a.party.home = point{x: s.selected.PosX + 500}
					a.snapshot()
					reason, stop := watch.observe(now.Add(time.Duration(window)*qaInterval), path, a.current)
					if reason != "no_progress" || stop != (window == qaLimit) {
						t.Fatal("travel or expired trip counted as progress", window, reason)
					}
				}
				if k < 2 {
					s.selected.Xp += 200
					a.snapshot()
					want := [5][2]int32{{217, 226}, {218, 226}, {219, 229}, {220, 223}, {221, 231}}[i][k]
					if a.current.quest != want {
						t.Fatal("trial", want, a.current)
					}
				}
			}
		})
	}
}

func TestQAMidFieldAndGate(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.game.geo = geo
			s.selected.Xp = 2000
			from := position(s.selected)
			mob := func(id, level, x int32) *npc {
				n := &npc{id: id, data: &npcData{ID: 20000 + id, Level: level, Type: "Monster"}, point: point{x, from.y, from.z}, hp: 1, maxHP: 1}
				n.data.Reward.XP = 10
				return n
			}
			near, other := mob(1, 20, from.x+6000), mob(2, 20, from.x+8000)
			m := &courseMap{grounds: map[int32][]*npc{10: {mob(3, 10, from.x)}, 20: {near, other}}}
			p := huntingParty{members: []*play{s}, campus: m}
			p.qaAnchor(s)
			p.chooseField(now)
			if p.home != near.point || !p.fieldFound {
				t.Fatal("wrong field", p.home)
			}
			gate := &npc{id: 71, data: &npcData{ID: 30001}, point: point{from.x - 500, from.y, from.z}}
			m.gates = []*npc{gate}
			s.game.gates = map[int32][]destination{30001: {{X: near.x, Y: near.y, Z: near.z, Item: 57, Fee: 5000}}}
			if n, _ := m.gate(s, p.home, now); n != gate {
				t.Fatal("free gate skipped")
			}
			p.qaAvoidField(now, gate)
			s.selected.PosX -= 150
			if p.qaAvoidField(now.Add(time.Minute), gate) {
				t.Fatal("moving toward gate")
			}
			now2 := now.Add(2 * time.Minute)
			if !p.qaAvoidField(now2, gate) || p.home != near.point {
				t.Fatal("gate stalled")
			}
			if n, _ := m.gate(s, p.home, now2); n != nil {
				t.Fatal("retried gate")
			}
			before := now2.Add(time.Minute - time.Nanosecond)
			n, _ := m.gate(s, p.home, before)
			if n != nil || p.qaAvoidField(before, n) {
				t.Fatal("early gate retry or field retirement")
			}
			at := now2.Add(time.Minute)
			n, _ = m.gate(s, p.home, at)
			if n != gate || !p.qaAvoidField(at, n) || s.qaTravel.failedField != near.point {
				t.Fatal("gate retry renewed the field deadline")
			}
			p.survey.avoid = from
			p.chooseField(now2.Add(time.Minute))
			if p.home != other.point {
				t.Fatal("reselected blocked field", p.home)
			}
			s.selected.Xp = 3900
			if n, _ := m.gate(s, p.home, now2.Add(time.Minute)); n != gate {
				t.Fatal("gate cooldown")
			}
			s.selected.Xp = 4100
			if n, _ := m.gate(s, p.home, now2.Add(time.Minute)); n != nil {
				t.Fatal("unfunded fare")
			}
		})
	}
}

func TestQARefusedGate(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, qa := range []bool{false, true} {
		s := qaMidHunter(t, qaPaths[0])
		s.qaPilot = qa
		s.game.geo = geo
		s.selected.PosX = regionX + 5
		s.selected.Xp = 2000
		from := position(s.selected)
		// In talk range, but no surface on the other side of the tile.
		gate := &npc{id: 71, data: &npcData{ID: 30001, Type: "Teleporter"}, point: point{regionX - 5, from.y, from.z}}
		s.visible = map[int32]*npc{gate.id: gate}
		m := courseMap{gates: []*npc{gate}}
		dest := point{from.x + 6000, from.y, from.z}
		s.game.gates = map[int32][]destination{30001: {{X: dest.x, Y: dest.y, Z: dest.z}}}
		if err := m.walk(s, dest, now); err != nil || position(s.selected) != from {
			t.Fatal("unexpected teleport", err)
		}
		if n, _ := m.gate(s, dest, now); (n == nil) != qa {
			t.Fatal("incorrect retry policy", qa)
		}
	}
}
