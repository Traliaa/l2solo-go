package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

// Independent, in-memory snapshots. Nothing is granted to a session in storage.
func ordinaryPathFixture(t *testing.T, slot, first, level int32) (*play, *courseMap) {
	t.Helper()
	s := stockHunter(t, 0, 0)
	t.Cleanup(s.leave)
	s.user = fmt.Sprintf("w1_starter_%d", slot)
	s.selected.OwnerName, s.actor.owner = s.user, s.user
	s.selected.ClassID = first
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	s.visible = map[int32]*npc{}
	tpl := s.game.classes[0]
	tpl.class = first
	tpl.curve = &experienceData{Max: 41, ToLevel: make([]int64, 41)}
	tpl.gains = map[int]levelGain{}
	for i := 2; i <= 40; i++ {
		tpl.curve.ToLevel[i] = int64(i) * 100
		tpl.gains[i] = levelGain{Level: i, HP: 100, MP: 100}
	}
	s.selected.Xp = tpl.curve.ToLevel[level]
	tpl.pSpeed = 450
	tpl.pAtk = 50
	tpl.reach = 60
	s.game.classes[first] = tpl
	for _, r := range pr.Routes(int(first)) {
		c := tpl
		c.class = int32(r.Class)
		s.game.classes[c.class] = c
	}
	s.career = &career{objects: map[*npc]int{}}
	s.game.careers = &careerPack{rules: map[int]*pr.Rules{}, pages: map[string]map[string]string{}}
	s.game.geo = &region{}
	s.bags[1] = nil
	if s.qaPilot || !s.ownsCharacter() || s.base().level != level {
		t.Fatal("invalid snapshot", s.base().level)
	}
	return s, &courseMap{racial: true, populationSecond: true, extended: true, byID: map[int32][]*npc{}}
}
func pathSnapshotItem(id int32) held {
	return held{InterludeItem: storage.InterludeItem{ItemID: id, ObjectID: id + 1000, Quantity: 1, EquippedSlot: -1}}
}
func pathSnapshotRules(t *testing.T, s *play, m *courseMap, r pr.Second) {
	t.Helper()
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled CT0 trial rules")
	}
	pages := func(name string) map[string]string {
		files, e := filepath.Glob(filepath.Join(root, name, "*.htm*"))
		if e != nil || len(files) == 0 {
			t.Fatal(name, e)
		}
		out := map[string]string{}
		for _, p := range files {
			b, e := os.ReadFile(p)
			if e != nil {
				t.Fatal(e)
			}
			out[filepath.Base(p)] = string(b)
		}
		return out
	}
	for _, id := range r.Quests {
		b, e := os.ReadFile(filepath.Join(root, fmt.Sprintf("%d.json", id)))
		if e != nil {
			t.Fatal(e)
		}
		q, e := pr.ReadRules(b)
		if e != nil {
			t.Fatal(e)
		}
		s.game.careers.rules[id] = &q
		s.game.careers.pages[q.Script] = pages(fmt.Sprint(id))
		for _, npcID := range q.AddTalkId {
			n := int32(npcID)
			m.byID[n] = []*npc{{id: n, data: &npcData{ID: n, Type: "Trainer"}, point: position(s.selected)}}
		}
	}
	s.game.careers.pages[r.Script()] = pages(r.Script())
	for n := int32(30000); n < 33000; n++ {
		if r.Master(int(n)) {
			m.byID[n] = []*npc{{id: n, data: &npcData{ID: n, Type: "Trainer"}, point: position(s.selected)}}
			break
		}
	}
}

func TestOrdinaryPathTrials(t *testing.T) {
	for _, v := range []struct{ slot, first, second int32 }{
		{19, 4, 6}, {25, 4, 5}, {4, 11, 12}, {14, 11, 13}, {26, 11, 14}, {9, 15, 16}, {20, 15, 17},
		{5, 19, 20}, {15, 19, 21}, {10, 22, 23}, {21, 22, 24}, {6, 32, 33}, {16, 32, 34},
		{11, 35, 36}, {22, 35, 37}, {7, 45, 46},
	} {
		t.Run(fmt.Sprint(v.slot), func(t *testing.T) {
			s, m := ordinaryPathFixture(t, v.slot, v.first, 34)
			target := s.specialization(m, v.first)
			var route pr.Second
			for _, r := range pr.Routes(int(v.first)) {
				if int32(r.Class) == target {
					route = r
				}
			}
			if route.Class != int(v.second) {
				t.Fatal("specialization", route.Class, v.second)
			}
			pathSnapshotRules(t, s, m, route)
			proofs := route.Proofs()
			for i := 0; i <= 3; i++ {
				at := []int32{35, 37, 39, 40}[i]
				s.selected.Xp = s.game.classes[v.first].curve.ToLevel[at-1]
				if step := s.careerStep(m); step.npc != 0 || len(step.mobs) != 0 {
					t.Fatal("early", at, step.npc)
				}
				s.selected.Xp = s.game.classes[v.first].curve.ToLevel[at]
				p := huntingParty{members: []*play{s}, campus: m}
				trip := p.chooseCourse(time.Now())
				if trip == nil || trip.target == nil || len(trip.step.commands) < 2 {
					t.Fatal("unreachable", v.first, target, at, s.careerStep(m).npc)
				}
				if i == 3 {
					if !route.Master(int(trip.step.npc)) {
						t.Fatal("master", trip.step.npc)
					}
					break
				}
				if trip.step.trial != route.Quests[i] {
					t.Fatal("wrong trial", trip.step.trial)
				}
				s.bags[1] = append(s.bag(), pathSnapshotItem(int32(proofs[i])))
			}
		})
	}
}
func TestOrdinaryPathActive(t *testing.T) {
	for _, tc := range []struct{ level, quest, mob int32 }{{35, 212, 27119}, {37, 217, 20013}, {40, 217, 20013}} {
		t.Run(fmt.Sprint(tc.level), func(t *testing.T) {
			s, m := ordinaryPathFixture(t, 25, 4, tc.level)
			for _, r := range pr.Routes(4) {
				if r.Class == 5 {
					pathSnapshotRules(t, s, m, r)
				}
			}
			now := time.Now()
			n := lessonMob(s, 821025, 0, 45)
			n.data.ID = tc.mob
			s.journal[tc.quest] = 2
			if tc.quest == 212 {
				sword := pathSnapshotItem(3027)
				sword.EquippedSlot = 7
				sword.def.slot = 7
				s.bags[1] = bag{sword}
				s.career.objects[n] = 212
				s.game.spirits.live = map[*npc]time.Time{n: now.Add(2 * time.Minute)}
			} else {
				s.bags[1] = bag{pathSnapshotItem(2633), pathSnapshotItem(2745)}
				m.byID[tc.mob] = []*npc{n}
			}
			p := huntingParty{members: []*play{s}, campus: m}
			if trip := p.chooseCourse(now); trip == nil || trip.target != n || trip.step.trial != int(tc.quest) {
				step := s.careerStep(m)
				t.Fatal("active trial", tc.quest, step.npc, step.mobs)
			}
		})
	}
}

func TestOrdinaryPathTraining(t *testing.T) {
	g, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	for _, level := range []int32{20, 29, 34} {
		s, m := ordinaryPathFixture(t, 21, 22, level)
		s.game.geo = g
		now := time.Now()
		p := huntingParty{members: []*play{s}, campus: m}
		target := lessonMob(s, 821022, 0, 45)
		low := lessonMob(s, 821023, -10, 20)
		m.grounds = map[int32][]*npc{level: {target}, level - 10: {low}}
		p.chooseField(now)
		if !p.fieldFound || p.home != target.point || p.chooseCourse(now) != nil {
			t.Fatal("pre-trial hunt", level, p.home, p.fieldFound)
		}
		if level == 20 {
			// ElvenScout.xml rank 10, SkillLearn.xml 30107. No purchase here.
			v := skillLearn{ID: 16, Level: 10, Required: 20, Cost: 1200, NPC: true, Def: skillDefinition{ID: 16, DisplayLevel: 10, Attack: &attackSkill{id: 16, rank: 10, power: 10}}}
			tpl := s.game.classes[22]
			tpl.training = []skillLearn{v}
			tpl.skills = []skillDefinition{{ID: 16, DisplayLevel: 9}}
			s.game.classes[22] = tpl
			s.game.teachers = map[int32][]int32{30107: {22}}
			teacher := &npc{id: 30107, data: &npcData{ID: 30107, Type: "Trainer"}, point: position(s.selected)}
			m.teachers = map[int32][]*npc{22: {teacher}}
			s.selected.Sp = 1199
			if s.nextLesson().ID != 0 {
				t.Fatal("unaffordable lesson")
			}
			s.selected.Sp = 1200
			if trip := p.chooseCourse(now); trip == nil || trip.target != teacher || trip.step.lesson.ID != 16 {
				t.Fatal("no lesson", s.nextLesson().ID)
			}
		}
		if err := s.engageMob(target, now); err != nil || s.auto != target || len(s.pending) == 0 {
			t.Fatal("attack", level, err)
		}
	}
}

func TestOrdinaryPathBowScope(t *testing.T) {
	s, _ := ordinaryPathFixture(t, 22, 35, 39)
	tpl := s.game.classes[35]
	tpl.pAtk = 5 // The ordinary scorer would prefer this bow over empty hands.
	s.game.classes[35] = tpl
	bow, arrows := pathSnapshotItem(3028), pathSnapshotItem(17)
	bow.def = itemDef{slot: 7, bow: true, stats: map[string]int32{"pAtk": 34, "pAtkSpd": 293, "pAtkRange": 500}}
	arrows.def.arrow = true
	s.bags[1] = bag{bow, arrows}
	standard := s.gearUpgrade()
	if standard != bow.ObjectID {
		t.Fatal("missing ordinary upgrade baseline")
	}
	s.journal[224] = 12
	if s.gearUpgrade() != 0 {
		t.Fatal("bow before Leto")
	}
	s.journal[224] = 13
	k := lessonMob(s, 821002, 0, 45)
	k.data.ID = 27090
	now := time.Now()
	s.game.spirits.live = map[*npc]time.Time{k: now.Add(time.Minute)}
	if s.gearUpgrade() != 0 {
		t.Fatal("foreign summon")
	}
	s.career.objects[k] = 224
	if !s.needsKadeshBow(now) || s.needsKadeshBow(now.Add(time.Minute)) {
		t.Fatal("summon lifetime")
	}
	delete(s.visible, k.id)
	if s.gearUpgrade() != 0 {
		t.Fatal("not visible")
	}
	s.visible[k.id] = k
	s.bags[1][1].def.grade = "D"
	if s.gearUpgrade() != 0 {
		t.Fatal("arrows of a different grade")
	}
	s.bags[1][1].def.grade = ""
	k.hp = 0
	if s.gearUpgrade() != 0 {
		t.Fatal("dead summon")
	}
	s.qaPilot = true
	if s.reserveKadeshBow() || s.gearUpgrade() != bow.ObjectID {
		t.Fatal("changed QA equipment priority")
	}
	s.qaPilot = false
	s.journal[224] = 0
	if s.reserveKadeshBow() || s.gearUpgrade() != standard {
		t.Fatal("changed ordinary equipment outside Q224")
	}
}

func TestOrdinaryPathBow(t *testing.T) {
	s, m := ordinaryPathFixture(t, 21, 22, 39)
	s.journal[224] = 13
	bow := pathSnapshotItem(3028)
	bow.def = itemDef{slot: 7, mask: 16384, bow: true, weaponType: "BOW", stats: map[string]int32{"pAtk": 34, "pAtkSpd": 293, "pAtkRange": 500}}
	arrows := pathSnapshotItem(17)
	arrows.Quantity = 10
	arrows.def.arrow = true
	s.bags[1] = bag{pathSnapshotItem(2673), pathSnapshotItem(3140), bow, arrows}
	if s.gearUpgrade() == bow.ObjectID {
		t.Error("spends trial arrows on the Leto hunt before Kadesh appears")
	}
	for _, r := range pr.Routes(22) {
		if r.Class == 24 {
			pathSnapshotRules(t, s, m, r)
		}
	}
	leto := lessonMob(s, 821000, 0, 20)
	leto.data.ID = 20577
	m.byID[20577] = []*npc{leto}
	now := time.Now()
	p := huntingParty{members: []*play{s}, campus: m}
	p.trip = p.chooseCourse(now)
	if p.trip == nil || p.trip.target != leto || p.trip.step.trial != 224 {
		t.Fatal("Leto hunt", s.careerStep(m).mobs)
	}
	k := lessonMob(s, 821001, 0, 55)
	k.data.ID = 27090
	s.career.objects[k] = 224
	s.game.spirits.live = map[*npc]time.Time{k: now.Add(5 * time.Minute)}
	if e := p.continueCourse(now); e != nil || p.trip != nil {
		t.Error("skipped bow pass", e)
	}
	if s.gearUpgrade() != bow.ObjectID {
		t.Error("owned Kadesh needs the bow")
	}
	if p.chooseCourse(now) != nil {
		t.Error("attacking before the bow is equipped")
	}
	// A separate snapshot of a confirmed equip, without a grant or DB.
	s.findItem(3028).EquippedSlot = 7
	if trip := p.chooseCourse(now); trip == nil || trip.target != k {
		t.Fatal("did not target owned Kadesh", s.careerStep(m).mobs)
	}
}

func TestOrdinaryPathHerod(t *testing.T) {
	s, m := ordinaryPathFixture(t, 25, 4, 35)
	for _, r := range pr.Routes(4) {
		if r.Class == 5 {
			pathSnapshotRules(t, s, m, r)
		}
	}
	now := time.Now()
	s.journal[212] = 2
	sword := pathSnapshotItem(3027)
	sword.def.slot = 7
	s.bags[1] = bag{sword}
	n := lessonMob(s, 821026, 0, 45)
	n.data.ID = 27119
	s.career.objects[n] = 212
	s.game.spirits.live = map[*npc]time.Time{n: now.Add(2 * time.Minute)}
	p := huntingParty{members: []*play{s}, campus: m, nextGear: now.Add(time.Minute)}
	p.trip = &courseTrip{actor: s, step: courseStep{trial: 212}}
	if e := p.continueCourse(now); e != nil || p.trip != nil || p.nextGear.After(now) {
		t.Error("chained Q212 skipped equipment pass", e)
	}
	if s.gearUpgrade() != sword.ObjectID {
		t.Fatal("missing trial sword")
	}
	if trip := p.chooseCourse(now); trip != nil && trip.target == n {
		t.Error("attacking Herod before equip")
	}
	// Independent snapshot after a confirmed UseItem.
	s.findItem(3027).EquippedSlot = 7
	if trip := p.chooseCourse(now); trip == nil || trip.target != n {
		t.Fatal("Herod unavailable after equip")
	}
}

func TestOrdinaryPathWeaponGates(t *testing.T) {
	for _, tc := range []struct{ class, quest, stage, id int32 }{
		{4, 212, 2, 3027}, {19, 212, 2, 3027}, {32, 212, 2, 3027},
		{19, 218, 18, 3026}, {32, 229, 9, 3029},
	} {
		t.Run(fmt.Sprintf("%d-%d", tc.class, tc.quest), func(t *testing.T) {
			s, _ := ordinaryPathFixture(t, 25, tc.class, 39)
			s.journal[tc.quest] = tc.stage
			if s.needsTrialWeapon() {
				t.Fatal("blocked without weapon")
			}
			v := pathSnapshotItem(tc.id)
			s.bags[1] = bag{v}
			if s.needsTrialWeapon() {
				t.Fatal("blocked on unusable definition")
			}
			s.bags[1][0].def.slot = 7
			if !s.needsTrialWeapon() || s.gearUpgrade() != v.ObjectID {
				t.Fatal("weapon gate")
			}
			s.localMapBot = true
			if s.needsTrialWeapon() {
				t.Fatal("local bot")
			}
			s.localMapBot = false
			s.journal[tc.quest]--
			if s.needsTrialWeapon() {
				t.Fatal("premature gate")
			}
			s.journal[tc.quest]++
			s.bags[1][0].EquippedSlot = 7
			if s.needsTrialWeapon() || s.gearUpgrade() != 0 {
				t.Fatal("already worn")
			}
		})
	}
}
