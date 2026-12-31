package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

func TestQAFirstProfessionLessons(t *testing.T) {
	for i, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.game.teachers = map[int32][]int32{1: {path.first}}
			s.game.careers = &careerPack{}
			cost := [...]int32{2300, 2100, 2300, 1100, 1200}[i]
			v := skillLearn{ID: 147, Level: 1, Required: 20, NPC: true, Cost: cost}
			v.Def = skillDefinition{ID: 147, Mode: "P", DisplayLevel: 1, Bonus: 19}
			if path.first == 45 || path.first == 56 {
				v.ID = 100
				v.Def = skillDefinition{ID: 100, Mode: "A2", DisplayLevel: 1, Attack: &attackSkill{
					id: 100, rank: 1, cost: 20, hit: 1000, weapons: []string{"BLUNT"},
				}}
			}
			tpl := s.game.classes[path.first]
			tpl.training = []skillLearn{v}
			s.game.classes[path.first] = tpl
			s.selected.Xp, s.selected.Sp = 2000, cost
			if v.ID == 100 {
				equipTestWeapon(s, itemDef{weaponType: "SWORD"})
				if s.nextLesson().ID != 0 {
					t.Fatal("Stun Attack without BLUNT")
				}
				equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
			}
			s.selected.Sp--
			if s.nextLesson().ID != 0 {
				t.Fatal("insufficient SP")
			}
			s.selected.Sp++
			if got := s.nextLesson(); got.ID != v.ID || got.Level != 1 || got.Cost != cost || s.selected.Sp != cost {
				t.Fatal("wrong first lesson", got)
			}
			s.learned = []skillDefinition{v.Def}
			if s.nextLesson().ID != 0 {
				t.Fatal("repeated rank")
			}
			if v.ID == 100 {
				boost := skillLearn{ID: 211, Level: 1, Required: 20, NPC: true, Cost: 3400}
				if path.first == 56 {
					boost.Cost = 3700
				}
				boost.Def = skillDefinition{ID: 211, Mode: "P", DisplayLevel: 1}
				tpl.training = []skillLearn{boost}
				s.game.classes[path.first] = tpl
				s.selected.Sp = boost.Cost
				if s.nextLesson().ID != 0 {
					t.Fatal("missing passive effect")
				}
				tpl.training[0].Def.passive = []passiveOp{{stat: "maxHp", value: 1}}
				if got := s.nextLesson(); got.ID != 211 || got.Cost != boost.Cost {
					t.Fatal("Boost HP", got)
				}
			}
		})
	}
}

func TestQAMasteryAtSecondTransfer(t *testing.T) {
	for i, path := range qaPaths {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.game.careers = &careerPack{}
			s.game.teachers = map[int32][]int32{1: {path.first, path.second}}
			id := [...]int32{217, 217, 217, 257, 205}[i]
			for j, class := range []int32{path.first, path.second} {
				cost := [2][5]int32{{19000, 19000, 14000, 13000, 17000}, {12000, 10000, 9000, 11000, 14000}}[j][i]
				v := skillLearn{ID: id, Level: int32(8 + j), Required: int32(36 + 4*j), Cost: cost, NPC: true}
				v.Def = skillDefinition{ID: id, DisplayLevel: v.Level, Mode: "P", Bonus: 1}
				if id != 217 {
					v.Def.passive = []passiveOp{{stat: "pAtk", when: "BLUNT", value: 1}}
				}
				tpl := s.game.classes[class]
				tpl.training = []skillLearn{v}
				s.game.classes[class] = tpl
				s.selected.ClassID, s.selected.Sp = class, cost
				s.selected.Xp = int64(v.Required) * 100
				equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
				s.learned = nil
				if s.nextLesson().ID != 0 {
					t.Fatal("skipped previous rank", class)
				}
				s.learned = []skillDefinition{{ID: id, DisplayLevel: v.Level - 1, Mode: "P"}}
				s.selected.Xp--
				if s.nextLesson().ID != 0 {
					t.Fatal("early mastery", class)
				}
				s.selected.Xp++
				equipTestWeapon(s, itemDef{weaponType: "BOW"})
				if s.nextLesson().ID != 0 {
					t.Fatal("unusable mastery", class)
				}
				equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
				if got := s.nextLesson(); got.ID != id || got.Level != v.Level || got.Cost != cost {
					t.Fatal("mastery", class, got)
				}
			}
		})
	}
}

func TestQALessonWeaponAndRank(t *testing.T) {
	s, _ := peerPair(t)
	s.worldBot = true
	s.game.teachers = map[int32][]int32{1: {0}}
	s.selected.Sp = 50
	strike := func(id, cost int32, weapons ...string) skillLearn {
		return skillLearn{ID: id, NPC: true, Required: 1, Level: 1, Cost: cost, Def: skillDefinition{ID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, cost: 5, hit: 800, weapons: weapons}}}
	}
	c := s.game.classes[0]
	c.training = []skillLearn{strike(16, 10, "DAGGER"), strike(56, 15, "BOW"), strike(3, 50, "SWORD", "BLUNT")}
	s.game.classes[0] = c
	check := func(id int32) {
		t.Helper()
		if got := s.nextLesson(); got.ID != id {
			t.Fatalf("lesson %d, want %d", got.ID, id)
		}
	}
	equipTestWeapon(s, itemDef{weaponType: "SWORD"})
	check(16) // existing population
	s.qaPilot = true
	check(3)
	equipTestWeapon(s, itemDef{weaponType: "DAGGER"})
	check(16)
	equipTestWeapon(s, itemDef{weaponType: "BOW"})
	check(56)
	equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
	s.selected.Sp = 49
	check(0)
	s.selected.Sp = 50
	s.learned = []skillDefinition{c.training[2].Def}
	check(0)
	var next skillLearn
	if err := xml.Unmarshal([]byte(`<skill skillId="3" skillLevel="2" levelUpSp="50" learnedByNpc="true" getLevel="1"><item id="999" count="1"/></skill>`), &next); err != nil {
		t.Fatal(err)
	}
	next.Def = strike(3, 50, "BLUNT").Def
	next.Def.DisplayLevel = 2
	next.Def.Attack.rank = 2
	c.training = append(c.training, next)
	s.game.classes[0] = c
	check(0)
	var book held
	book.ItemID, book.Quantity, book.EquippedSlot = 999, 1, -1
	s.bags[s.selected.ObjectID] = append(s.bag(), book)
	check(3)
	if s.nextLesson().Level != 2 || s.count(999) != 1 || s.selected.Sp != 50 {
		t.Fatal("selection changed inventory or rank")
	}
}

func TestQAElfSelfSkills(t *testing.T) {
	s, _ := peerPair(t)
	now := time.Now()
	s.health, s.mp = 90, 80
	c := s.game.classes[0]
	c.class = 18
	c.skills = []skillDefinition{
		{ID: 91, DisplayLevel: 1, Attack: &attackSkill{id: 91, rank: 1, cost: 5, hit: 800, modifier: &attackModifier{group: "PD_UP"}}},
		{ID: 58, DisplayLevel: 1, Attack: &attackSkill{id: 58, rank: 1, cost: 10, hit: 800, heal: 40}},
	}
	check := func(want int32) {
		t.Helper()
		if got := s.qaSelfSkill(now, c); got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
	check(91)
	s.boosts = map[int32]herbEffect{1040: {group: "PD_UP", until: now.Add(time.Minute)}}
	check(0)
	s.health = 45
	check(58)
	s.mp = 29
	check(0)
	s.mp = 80
	c.class = 19
	check(58)
	c.class = 31
	check(0)
}

func TestQADwarfLessonViaRoxxy(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.game.classes[53] = s.game.classes[56]
	s.selected.ClassID, s.selected.Xp = 53, 1500
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = -87393, 249585, -3856
	from := position(s.selected)
	tile := func(z int16) *region {
		r, err := parseRegion(flatMap(z))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{17, 25}: tile(-3856), {17, 22}: tile(-3120), {23, 12}: tile(-896)}}
	// The Dwarven Village trainers stand below the landing.
	for _, at := range []point{{115315, -182155, -1440}, {114832, -179520, -856}} {
		i := 3 * ((at.x&32767)/128*256 + (at.y&32767)/128)
		le.PutUint16(s.game.geo.tiles[[2]int32{23, 12}].data[i+1:], uint16(at.z))
	}
	gate := &npc{id: 71, data: &npcData{ID: 30006, Type: "Teleporter"}, point: point{-84108, 244604, -3728}}
	s.game.gates = map[int32][]destination{30006: {{X: -80749, Y: 149834, Z: -3043, Fee: 18000}, {X: 115120, Y: -178112, Z: -916, Fee: 46000}}}
	kluto := &npc{id: 72, data: &npcData{ID: 30317, Type: "Trainer"}, point: point{-83172, 155483, -3174}}
	brunon := &npc{id: 73, data: &npcData{ID: 30526, Type: "Trainer"}, point: point{115315, -182155, -1440}}
	airy := &npc{id: 74, data: &npcData{ID: 30522, Type: "Warehouse"}, point: point{114832, -179520, -856}}
	m := &courseMap{teachers: map[int32][]*npc{53: {kluto, airy, brunon}}, gates: []*npc{gate}}
	step := courseStep{lesson: skillLearn{ID: 42, Level: 1}}
	now := time.Now()
	if got := m.find(s, step, now); got != brunon {
		t.Fatal("walking distance via Roxxy", got)
	}
	if n, i := m.gate(s, brunon.point, now); n != gate || i != 1 {
		t.Fatal("wrong flight")
	}
	s.qaPilot = false
	if m.find(s, step, now) != kluto {
		t.Fatal("ordinary selection changed")
	}
	s.qaPilot = true
	local := &npc{id: 75, data: &npcData{ID: 1, Type: "Trainer"}, point: point{from.x + 160, from.y, from.z}}
	m.teachers[53] = append(m.teachers[53], local)
	if m.find(s, step, now) != local {
		t.Fatal("missed local teacher")
	}
	s.deferQAErrand(&courseTrip{actor: s, step: step, target: local}, now, "lesson_not_learned")
	s.selected.Xp++
	if m.find(s, step, now.Add(qaInterval)) != nil {
		t.Fatal("repeated declined lesson after XP")
	}
	if m.find(s, step, now.Add(qaLimit*qaInterval)) != local {
		t.Fatal("permanent block")
	}
	m.teachers[53] = m.teachers[53][:3]
	s.qaTravel = qaTravel{}
	s.qaTravel.rejectGate(gate, from, brunon.point, now)
	if m.find(s, step, now) != nil {
		t.Fatal("walk across ocean")
	}
}
