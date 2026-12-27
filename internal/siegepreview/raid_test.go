package siegepreview

import (
	"encoding/json"
	p "l2solo/internal/bots/population"
	"os"
	"testing"
)

func raidScene() (World, RegionalTerrain) {
	w := skirmish()
	w.Battle.End = 1 << 40
	w.Raids = map[int64]*RaidPlan{7: {}}
	delete(w.Squads, 8)
	s := w.Squads[7]
	s.Clan.Members = nil
	order := w.Battle.Orders[7]
	order.End = w.Battle.End
	order.Parties = [][]int64{{}}
	for i := range 9 {
		id := int64(7 + i)
		m := p.SiegeMember{ID: id, Bot: true, Level: 23, Tank: i == 0, Healer: i == 1 || i == 2}
		u := soldier(70)
		u.Weapon = Weapon{Rank: "none", Kind: "Weapon.Sword", Soulshot: 1}
		u.Shots = map[int]int{1835: 1000}
		u.Bag = &RaidBag{Equipped: []int{18, 25, 32}}
		u.MaxMP = 100
		u.MP = 100
		u.HP = 2000
		u.MaxHP = 2000
		if m.Tank {
			u.Skills = []Skill{{ID: 28, Kind: "taunt", Range: 400, Physical: true, Cost: 20, CastMS: 1000, ReuseMS: 3000}}
		}
		if m.Healer {
			u.Heal = 200
			u.SupportRange = 1000
			u.HealCost = 10
			u.Skills = []Skill{{ID: 1040, Kind: "buff", Effect: "shield", Range: 400, Factor: 1.1, Duration: 60000}, {ID: 1068, Kind: "buff", Effect: "might", Range: 400, Factor: 1.1, Duration: 60000}}
		}
		s.Clan.Members = append(s.Clan.Members, m)
		s.Units[id] = u
		order.Parties[0] = append(order.Parties[0], id)
	}
	w.Battle.Orders[7] = order
	boss := soldier(100)
	boss.NPCType = "Boss"
	boss.NPCLevel = 23
	boss.MaxHP = 1000
	boss.HP = 1000
	add := soldier(100)
	add.NPCType = "Monster"
	b := bossData{items: map[int]raidGear{18: {Kind: "Armor.Shield", Slot: 8}, 25: {Kind: "Armor.Chain", Slot: 10}, 32: {Kind: "Armor.Chain", Slot: 11}}, sites: map[int][]Point{10001: {{X: 100}}}, packs: map[int][]raidPack{10001: {{MinionID: 10002, Min: 1, Max: 1, RespawnMS: 300000}, {MinionID: 10003, Min: 1, Max: 1, RespawnMS: 300000, Healer: true}}}}
	r := &RegionIndex{templates: map[int64]Fighter{10001: *boss, 10002: *add, 10003: *add}, boss: b}
	return w, RegionalTerrain{TrainingTerrain{ground{}, &Academy{}}, r}
}
func TestRaidFight(t *testing.T) {
	w, tr := raidScene()
	plan := w.Raids[7]
	slot := bossSlot(10001)
	for i := int64(1); i < 50 && plan.Stage != "won"; i++ {
		report, err := w.Step(0, i*1000, tr)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if plan.Boss != 10001 || len(plan.Members) != 9 || plan.Stage != "fight" {
				t.Fatal(plan)
			}
			adds := w.Guards[slot].Roam.Children
			if len(adds) != 2 || w.Guards[adds[1]].Unit.HP > 0 || w.Guards[adds[0]].Unit.HP != 100 {
				t.Fatal("healer priority", report.Combat)
			}
		}
	}
	if plan.Stage != "won" || plan.Next != w.At+raidDelay {
		t.Fatal("result", plan, w.Guards[slot].Unit.HP)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var restored World
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	for _, at := range []int64{plan.Next - 1, plan.Next} {
		e, err := restored.encounter(at, tr)
		if err != nil || e.byID[-slot].present() != (at == plan.Next) {
			t.Fatal("timer", at, err)
		}
	}
}

func TestRaidRecruitment(t *testing.T) {
	w, tr := raidScene()
	s := w.Squads[7]
	s.Clan.Members[3].Level = 31
	if _, err := w.encounter(1000, tr); err != nil || len(w.Raids[7].Members) > 0 {
		t.Fatal("recruitment margin", err)
	}
	s.Clan.Members[3].Level = 30
	s.Units[7].Skills = nil
	if _, err := w.encounter(1000, tr); err != nil || len(w.Raids[7].Members) > 0 {
		t.Fatal("no aggression", err)
	}
}
func TestRaidRefillAndRetreat(t *testing.T) {
	w, tr := raidScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	slot := bossSlot(10001)
	id := w.Guards[slot].Roam.Children[0]
	e.damage(blow{e.byID[7], e.byID[-id], 200}, "hit")
	for _, at := range []int64{300999, 301000} {
		e.at = at
		e.refillRaids()
		if w.Guards[id].Unit.Actor.Alive != (at == 301000) {
			t.Fatal("minion respawn", at)
		}
	}
	e.byID[8].Actor.Alive = false
	e.raidOrders()
	if w.Raids[7].Stage != "withdraw" {
		t.Fatal("lost healer", w.Raids[7])
	}
}
func TestRaidCT0(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	r, err := ReadRegions(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.boss.sites) != 186 || r.templates[10001].MaxHP != 17784 {
		t.Fatal("catalog", len(r.boss.sites), r.templates[10001].MaxHP)
	}
	for _, v := range [][4]int{{12001, 19, 53, 42}, {12052, 37, 83, 19}, {12169, 28, 68, 11}} {
		id := v[0]
		if r.boss.delay(id, 0) != int64(v[1])*3600000 || r.boss.delay(id, 1) != int64(v[2])*3600000 {
			t.Fatal("delay", id)
		}
		w, tr := raidScene()
		tr.RegionIndex = r
		w.Raids[7].Boss = id
		e, err := w.encounter(1000, tr)
		if err != nil {
			t.Fatal(err)
		}
		slot := bossSlot(id)
		g := w.Guards[slot]
		if g == nil || len(g.Roam.Children) != v[3] {
			t.Fatal("escort count", id, g != nil, len(w.Guards))
		}
		if id == 12169 {
			o := e.byID[-slot]
			e.damage(blow{e.byID[7], o, o.HP/2 + 1}, "hit")
			if !g.Raid.Lair || o.Actor.Position != r.boss.lair {
				t.Fatal("lair")
			}
		}
	}
}

func TestRaidCurseAndControl(t *testing.T) {
	w, tr := raidScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	c := e.byID[7]
	boss := e.byID[-bossSlot(10001)]
	c.member.Level = 31
	if e.raidBlocked(c, boss, false) {
		t.Fatal("curse at +8")
	}
	c.member.Level++
	if !e.raidBlocked(c, boss, false) || !c.has("paralyze") {
		t.Fatal("no petrification")
	}
	if !e.raidBlocked(c, boss, true) || !c.has("silence") {
		t.Fatal("no curse")
	}
	tr.boss.hours = map[int][2]int{10001: {36, 17}}
	if e.raidBlocked(c, boss, false) {
		t.Fatal("curse on epic")
	}
	adds := w.Guards[-boss.id].Roam.Children
	e.byID[-adds[1]].Effects = []Status{{Skill: Skill{Effect: "sleep"}, Until: 3000}}
	if e.raidTarget(c) != e.byID[-adds[0]] {
		t.Fatal("woke controlled healer")
	}
}
