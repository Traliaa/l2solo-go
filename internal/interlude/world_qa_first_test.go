package interlude

import (
	"testing"
	"time"

	q402 "l2solo/internal/interlude/quest402"
)

func TestQAFirstTransferAfterAdmission(t *testing.T) {
	for i, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := stockHunter(t, 0, 0)
			t.Cleanup(s.leave)
			s.qaPilot = true
			s.user, s.selected.OwnerName, s.actor.owner = path.login, path.login, path.login
			g := s.game
			g.report.KnightQuest, g.report.ElvenPaths, g.report.DarkFighters = true, true, true
			g.report.OrcPaths, g.report.Artisan = true, true
			tpl := g.classes[0]
			tpl.curve = &experienceData{Max: 21, ToLevel: make([]int64, 21)}
			tpl.gains = map[int]levelGain{}
			for level := 2; level <= 20; level++ {
				tpl.curve.ToLevel[level] = int64(level) * 100
				tpl.gains[level] = levelGain{Level: level, HP: 100, MP: 100}
			}
			for _, class := range []int32{path.starter, path.first} {
				tpl.class = class
				g.classes[class] = tpl
			}
			s.selected.ClassID, s.selected.Xp = path.starter, 1800
			s.knight = &route402{}
			m := &courseMap{racial: true, knight: true, populationSecond: true}
			// Only the second CT0 master is present. Both commands must use
			// its own pages and the final link must match the intended class.
			const script = "Script ElfHumanFighterChange1"
			link := func(arg string) string { return `<a action="bypass -h ` + script + arg + `"></a>` }
			g.fighters = map[int32]fighterMenu{30288: {fighterStep: fighterSteps[0], root: link(""), pages: map[string]string{
				"30288-01.htm": link(" 30288-05.htm"), "30288-05.htm": link(" 4"),
				"30288-11.htm": link(" 30288-12.htm"), "30288-12.htm": link(" 19"),
			}}}
			m.byID = map[int32][]*npc{30288: {{data: &npcData{ID: 30288, Type: "VillageMasterFighter"}}}}
			if step := s.careerStep(m); step.npc != 0 || len(step.mobs) != 0 {
				t.Fatal("early start", step)
			}
			s.selected.Xp = 1900
			if step := s.careerStep(m); step.npc != [...]int32{30417, 30327, 30329, 30570, 30527}[i] {
				t.Fatal("start", step)
			}
			if path.quest == 402 {
				state, _ := s.knight.saved.Choose(q402.Vasper, 8, 0, 19)
				s.knight.saved.State = state
				if step := s.careerStep(m); step.npc != 30332 || step.choice != knightScript+"talk" {
					t.Fatal("shared knight menu", step)
				}
				for _, job := range []struct {
					npc, mob    int32
					page, total int
				}{{30332, 20775, 2, 10}, {30289, 27024, 3, 12}, {30379, 20038, 2, 20}} {
					state, _ = state.Choose(job.npc, job.page, 0, 19)
					for range job.total {
						state = state.Kill(job.mob, 0)
					}
					state, _ = state.Talk(job.npc)
				}
				s.knight.saved.State, _ = state.Choose(q402.Vasper, 14, 0, 19)
			} else {
				if path.quest == 418 {
					s.journal[418] = 8
					if step := s.careerStep(m); step.npc != 32052 || step.choice != artisanScript+"talk" {
						t.Fatal("shared artisan menu", step)
					}
					s.journal[418] = 0
				}
				state := completeFirstPath(t, path.starter, firstPaths[path.starter])
				ids := elvenItems[path.quest]
				last := len(ids) - 1
				var proof held
				proof.ItemID, proof.Quantity, proof.EquippedSlot = ids[last], state.items[last], -1
				if proof.ItemID != [...]int32{1161, 1204, 1244, 1592, 1635}[i] {
					t.Fatal("wrong proof", proof.ItemID)
				}
				s.bags[s.selected.ObjectID] = bag{proof}
			}
			a := qaActor{path: path, session: worldTrio{members: []*play{s}}}
			a.party.members = a.session.members
			a.snapshot()
			if step := s.careerStep(m); !a.current.goal.proof || step.npc != 0 || len(step.mobs) != 0 {
				t.Fatal("expected hunt until 20", step, a.current)
			}
			now := time.Now()
			if reason, err := a.reselectHunt(now); err != nil || reason != "unconfirmed" {
				t.Fatal("hunt protected", reason, err)
			}
			s.selected.Xp = 2000
			a.snapshot()
			if reason, err := a.reselectHunt(now); err != nil || reason != "protected" {
				t.Fatal("transfer interrupted", reason, err)
			}
			step := s.careerStep(m)
			if step.npc != [...]int32{30288, 30288, 30290, 30500, 30499}[i] || len(step.commands) != 3 {
				t.Fatal("master", step)
			}
			g.knightPages = map[string]string{"start": "present"}
			start := [...]int32{30417, 30327, 30329, 30570, 30527}[i]
			m.byID[start] = []*npc{{}}
			if i >= 2 {
				m.byID[step.npc] = []*npc{{}}
			}
			if err := a.firstRoute(g, m); err != nil {
				t.Fatal(err)
			}
			if i < 2 {
				page := [...]string{"30288-05.htm", "30288-12.htm"}[i]
				if step.commands[1] != script+" "+page || step.commands[2] != script+[...]string{" 4", " 19"}[i] {
					t.Fatal("wrong transfer command", step)
				}
				delete(g.fighters[30288].pages, page)
				if a.firstRoute(g, m) == nil || s.careerStep(m).npc != 0 {
					t.Fatal("missing class-specific final link")
				}
			}
			s.selected.ClassID = path.first
			a.snapshot()
			if step := s.careerStep(m); a.current.quest != 0 || step.npc != 0 || len(step.mobs) != 0 {
				t.Fatal("repeat transfer", step, a.current)
			}
		})
	}
}

func TestQAFailedOptionalWalk(t *testing.T) {
	now := time.Now()
	for _, step := range []courseStep{{npc: 30527, lesson: skillLearn{ID: 42, Level: 1}}, {npc: 30561, restock: &supplyRun{}}} {
		s := stockHunter(t, 0, 0)
		t.Cleanup(s.leave)
		s.qaPilot = true
		p := huntingParty{members: []*play{s}, campus: &courseMap{}, trip: &courseTrip{actor: s, step: step, until: now}}
		if busy, err := p.coursePulse(now); busy || err != nil || p.trip != nil || s.qaTravel.reason != "deadline" {
			t.Fatal("deadline", err)
		}
		if !s.qaHunting(now.Add(2*qaInterval)) || s.qaHunting(now.Add(qaLimit*qaInterval)) {
			t.Fatal("optional trip reopened or blocked indefinitely")
		}
		s.selected.Xp++
		if s.qaHunting(now.Add(time.Second)) {
			t.Fatal("gain failed to release hold")
		}
	}
}

func TestQARouteDiagnostics(t *testing.T) {
	s := stockHunter(t, 0, 0)
	t.Cleanup(s.leave)
	s.qaPilot = true
	s.qaTravel = qaTravel{hasClick: true, lastGoal: point{4, 5, 6}, lastClick: point{7, 8, 9}, hasFailedField: true, failedField: point{10, 11, 12}}
	a := qaActor{session: worldTrio{members: []*play{s}}}
	a.party.home = point{1, 2, 3}
	a.party.trip = &courseTrip{actor: s, target: &npc{point: point{13, 14, 15}, id: 71, data: &npcData{ID: 30527}}}
	args := a.huntDetails(time.Now())
	fields := map[any]any{}
	for i := 0; i < len(args); i += 2 {
		fields[args[i]] = args[i+1]
	}
	for i, prefix := range []string{"field", "last_goal", "last_click", "failed_field", "target"} {
		for j, axis := range []string{"_x", "_y", "_z"} {
			if got := fields[prefix+axis]; got != int32(i*3+j+1) {
				t.Fatal(prefix, axis, got)
			}
		}
	}
}
