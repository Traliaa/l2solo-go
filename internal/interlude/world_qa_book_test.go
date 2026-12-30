package interlude

import (
	"encoding/xml"
	"fmt"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQAKnightBookTrip(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	for _, tc := range []struct {
		path                                           int
		class, skill, book, level, sp, vendor, teacher int32
	}{
		{1, 18, 91, 1294, 5, 160, 31414, 30155},
		{1, 18, 77, 1095, 10, 910, 31414, 30155},
		{2, 31, 91, 1294, 5, 160, 31415, 30360},
		{2, 31, 77, 1095, 10, 910, 31415, 30360},
		{0, 4, 70, 1097, 20, 2300, 31670, 30691},
		{0, 4, 45, 1378, 28, 4000, 30094, 30691},
		{1, 18, 58, 1096, 15, 1100, 31414, 30155},
		{2, 31, 70, 1097, 15, 1400, 31415, 30360},
	} {
		t.Run(fmt.Sprintf("%d-%d", tc.class, tc.skill), func(t *testing.T) {
			s := qaMidHunter(t, qaPaths[tc.path])
			now := time.Now()
			g := s.game
			tpl := g.classes[s.selected.ClassID]
			tpl.class = tc.class
			s.selected.ClassID, s.selected.Sp, s.selected.Xp = tc.class, tc.sp, int64(tc.level)*100
			g.teachers = map[int32][]int32{tc.teacher: {tc.class}}
			var v skillLearn
			if err := xml.Unmarshal([]byte(fmt.Sprintf(`<skill skillId="%d" skillLevel="1" getLevel="%d" levelUpSp="%d" learnedByNpc="true"><item id="%d" count="1"/></skill>`, tc.skill, tc.level, tc.sp, tc.book)), &v); err != nil {
				t.Fatal(err)
			}
			v.Def = skillDefinition{ID: v.ID, DisplayLevel: 1, Attack: &attackSkill{id: v.ID, rank: 1, cost: 10, hit: 3000, heal: 40, drain: .2, power: 20}}
			base, price := int32(550), int32(605)
			if v.ID == 45 {
				g.careers = &careerPack{}
				v.Def = qaDivineHeal(t, 1)
				base, price = 1550, 1705
			}
			aura := v.ID == 77 || v.ID == 91
			if aura {
				base, price = 75, 82
				v.Def.Attack.modifier = &attackModifier{group: map[int32]string{77: "PA_UP", 91: "PD_UP"}[v.ID], factor: 1.08, priority: 1}
			}
			next := v
			next.Level, next.Def.DisplayLevel, next.Books = 2, 2, nil
			w := *v.Def.Attack
			w.rank = 2
			next.Def.Attack = &w
			if v.ID == 45 {
				next.Def = qaDivineHeal(t, 2)
				tpl.gains[28] = levelGain{Level: 28, HP: 100, MP: 200}
			}
			tpl.training = []skillLearn{next, v}
			if aura {
				tpl.training = []skillLearn{v}
				next.Required, next.Cost = 20, 4100
				if tc.class == 31 {
					next.Cost = 4700
				}
				if v.ID == 77 {
					next.Required, next.Cost = 28, 15000
					if tc.class == 31 {
						next.Cost = 13000
					}
				}
			}
			g.classes[tc.class] = tpl
			if qaKnightSpell(46, v) || qaKnightSpell(57, v) {
				t.Fatal("unrelated class")
			}
			for _, class := range []int32{qaPaths[tc.path].first, qaPaths[tc.path].second} {
				if !qaKnightSpell(class, v) {
					t.Fatal("missing inherited book", class)
				}
			}
			bad := v
			bad.Books = nil
			if qaKnightSpell(tc.class, bad) {
				t.Fatal("free first rank")
			}
			list := tc.vendor * 100
			n := &npc{id: 71, point: position(s.selected), data: &npcData{Type: "Merchant", ID: tc.vendor, pages: map[int]string{}}}
			master := &npc{id: 72, point: n.point, data: &npcData{Type: "Trainer", ID: tc.teacher}}
			g.defs[tc.book] = itemDef{price: base, weight: 1}
			g.shops = map[int32]storeList{list: {NPCs: []int32{tc.vendor}, Items: []product{{ID: tc.book}}}}
			g.tax = map[int32]int32{n.id: 10}
			m := &courseMap{qaEquipment: true}
			m.indexVendor(g, n)
			if len(m.books) != 0 {
				t.Fatal("unadvertised shop")
			}
			n.data.pages[0] = fmt.Sprintf(`<a action="bypass -h npc_%%objectId%%_Buy %d">`, list)
			m.indexVendor(g, n)
			s.findItem(57).Quantity = price
			if s.qaBookTrip(m, now).restock != nil || s.nextLesson().ID != 0 {
				t.Fatal("missing teacher or book")
			}
			m.teachers = map[int32][]*npc{tc.class: {master}}
			s.selected.Sp--
			if s.qaBookTrip(m, now).restock != nil {
				t.Fatal("insufficient SP")
			}
			s.selected.Sp++
			s.selected.Xp--
			if s.qaBookTrip(m, now).restock != nil {
				t.Fatal("too early")
			}
			s.selected.Xp++
			s.findItem(57).Quantity--
			if s.qaBookTrip(m, now).restock != nil {
				t.Fatal("short by one adena")
			}
			s.findItem(57).Quantity++
			step := s.qaBookTrip(m, now)
			if step.restock == nil || step.restock.vendor != n || step.buy != (offer{id: tc.book, price: price, count: 1}) || step.lesson.ID != 0 || step.list != list {
				t.Fatal("missing taxed single-book trip", step.buy)
			}
			s.shop, s.merchant = list, n.id
			if !s.qaBookOrder(n, step, now) {
				t.Fatal("valid order refused")
			}
			g.tax[n.id] = 11
			if s.qaBookOrder(n, step, now) {
				t.Fatal("stale quote")
			}
			g.tax[n.id] = 10
			s.selected.Sp--
			if s.qaBookOrder(n, step, now) {
				t.Fatal("spent SP en route")
			}
			s.selected.Sp++
			t.Setenv("L2SOLO_BARTZ_STOCK", "1")
			if s.qaBookOrder(n, step, now) {
				t.Fatal("spent reserve")
			}
			t.Setenv("L2SOLO_BARTZ_STOCK", "0")
			s.journal[212] = 1
			if s.qaBookOrder(n, step, now) {
				t.Fatal("spent trial funds")
			}
			s.journal[212] = 0
			step.restock.back.fare = 1
			if s.qaBookOrder(n, step, now) {
				t.Fatal("spent return fare")
			}
			step.restock.back.fare = 0
			if s.count(57) != price || s.count(tc.book) != 0 || s.selected.Sp != tc.sp {
				t.Fatal("planning changed balances")
			}
			// Simulate the inventory refresh after RequestBuyItem, then the
			// training refresh after RequestAcquireSkill. No database in this test.
			s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: tc.book, ObjectID: 3, Quantity: 1, EquippedSlot: -1}, g.defs[tc.book]})
			if s.qaBookOrder(n, step, now) || s.qaBookTrip(m, now).restock != nil || s.nextLesson().Level != 1 {
				t.Fatal("duplicate purchase or skipped first rank")
			}
			s.bags[1] = s.bags[1][:1]
			s.learned = []skillDefinition{v.Def}
			if aura {
				class := qaPaths[tc.path].first
				if !firstBoonRank(class, v.ID, 2) || firstBoonRank(class, v.ID, 1) || firstBoonRank(4, v.ID, 2) || !advancedModifier(v.ID) {
					t.Fatal("aura binding")
				}
				tpl.class = class
				tpl.training = []skillLearn{next, v}
				g.classes[class] = tpl
				s.selected.ClassID = class
				g.teachers[tc.teacher] = []int32{class}
				s.selected.Xp, s.selected.Sp = int64(next.Required)*100-1, next.Cost
				if s.nextLesson().ID != 0 {
					t.Fatal("early aura")
				}
				s.selected.Xp++
			}
			if s.nextLesson().Level != 2 || len(s.qaMissingBooks()) != 0 {
				t.Fatal("expected second rank without a book")
			}
			tpl.training = []skillLearn{next}
			g.classes[s.selected.ClassID] = tpl
			s.learned = nil
			if s.nextLesson().ID != 0 {
				t.Fatal("rank gap")
			}
		})
	}
}

func TestQAKnightFirstSpellRanks(t *testing.T) {
	for _, r := range [][4]int32{{19, 58, 4, 18}, {32, 70, 3, 16}, {4, 70, 1, 13}} {
		for rank := int32(0); rank <= r[3]+1; rank++ {
			if firstCombatSkill(r[0], r[1], rank) != (rank >= r[2] && rank <= r[3]) {
				t.Fatal(r, rank)
			}
		}
	}
	if firstCombatSkill(4, 58, 4) || firstCombatSkill(19, 70, 3) || firstCombatSkill(32, 58, 4) {
		t.Fatal("wrong tree")
	}
}

func TestQAElfAuraUpgrade(t *testing.T) {
	now := time.Now()
	for _, path := range qaPaths[1:3] {
		s := qaMidHunter(t, path)
		s.health, s.mp = 100, 100
		tpl := template{class: path.first, hp: 100, mp: 100, mSpeed: 333}
		for _, a := range []struct {
			id, initial, cost int32
			group             string
		}{{91, 2, 8, "PD_UP"}, {77, 3, 10, "PA_UP"}} {
			tpl.skills = append(tpl.skills, skillDefinition{ID: a.id, DisplayLevel: 2, Attack: &attackSkill{id: a.id, rank: 2, initial: a.initial, cost: a.cost, modifier: &attackModifier{group: a.group, priority: 2, factor: 1.12}}})
		}
		check := func(want int32) {
			t.Helper()
			if got := s.qaSelfSkill(now, tpl); got != want {
				t.Fatalf("class %d got %d want %d", tpl.class, got, want)
			}
		}
		check(91)
		until := now.Add(time.Minute)
		s.boosts = map[int32]herbEffect{91: {group: "PD_UP", priority: 1, until: until}}
		check(91)
		s.boosts[91] = herbEffect{group: "PD_UP", priority: 2, until: until}
		check(77)
		s.boosts[1068] = herbEffect{group: "PA_UP", priority: 3, until: until}
		check(0)
		s.boosts[1068] = herbEffect{group: "PA_UP", priority: 1, until: until}
		s.mp = 37
		check(0)
		s.mp = 38
		check(77)
		s.skillReuse = map[int32]time.Time{77: until}
		check(0)
		tpl.class = 4
		s.skillReuse = nil
		check(0)
	}
}

func TestQAElfCompetingBooks(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	now := time.Now()
	for _, path := range qaPaths[1:3] {
		s := qaMidHunter(t, path)
		s.selected.Xp, s.selected.Sp = 2000, 1070
		s.findItem(57).Quantity = 75
		tpl := s.game.classes[path.first]
		for _, a := range []struct{ id, level, sp, book int32 }{{77, 10, 910, 1095}, {91, 5, 160, 1294}} {
			var v skillLearn
			if err := xml.Unmarshal([]byte(fmt.Sprintf(`<skill skillId="%d" skillLevel="1" getLevel="%d" levelUpSp="%d" learnedByNpc="true"><item id="%d" count="1"/></skill>`, a.id, a.level, a.sp, a.book)), &v); err != nil {
				t.Fatal(err)
			}
			v.Def = skillDefinition{ID: v.ID, DisplayLevel: 1, Attack: &attackSkill{id: v.ID, rank: 1, cost: 5, hit: 4000, modifier: &attackModifier{priority: 1}}}
			tpl.training = append(tpl.training, v)
			s.game.defs[a.book] = itemDef{price: 75, weight: 1}
		}
		s.game.classes[path.first] = tpl
		master := &npc{id: 71, point: position(s.selected), data: &npcData{Type: "Trainer", ID: 30155}}
		vendor := &npc{id: 72, point: master.point, data: &npcData{Type: "Merchant", ID: 31414}}
		if path.first == 32 {
			master.data.ID, vendor.data.ID = 30360, 31415
		}
		s.game.teachers = map[int32][]int32{master.data.ID: {path.first}}
		m := &courseMap{teachers: map[int32][]*npc{path.first: {master}}}
		for _, id := range []int32{1095, 1294} {
			m.books = append(m.books, qaOutfit{townStore{vendor, vendor.data.ID * 100}, offer{id: id, price: 75}})
		}
		if s.qaBookTrip(m, now).buy.id != 1294 {
			t.Fatal("defense first")
		}
		m.books = m.books[:1]
		if s.qaBookTrip(m, now).buy.id != 1095 {
			t.Fatal("unavailable book blocked attack aura")
		}
	}
}
