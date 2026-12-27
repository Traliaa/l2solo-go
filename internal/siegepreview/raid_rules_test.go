package siegepreview

import (
	"encoding/json"
	"os"
	"testing"
)

func TestRaidCoverage(t *testing.T) {
	root := os.Getenv("SIEGE_DATA")
	if root == "" {
		t.Skip("requires CT0")
	}
	r, err := ReadRegions(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]struct {
		rank   string
		md, mp float64
	}{6660: {"b", 48, 21}, 6661: {"a", 71, 31}, 6662: {"a", 48, 21}} {
		g := r.boss.items[id]
		if g.Kind != "Armor.Jewel" || g.Rank != want.rank || g.Stats.MDef != want.md || g.Stats.MaxMP != want.mp {
			t.Fatal("epic jewel", id, g)
		}
	}
	ids := map[int]bool{}
	ranks := map[[2]int]bool{}
	for _, spells := range r.boss.skills {
		for _, s := range spells {
			a := raidRules[[2]int{s.ID, s.Level}]
			if s.Kind != "raid_spell" || a.Kind == "" || s.Effect != "" && s.Duration <= 0 || a.Period > 0 && a.Tick == 0 {
				t.Fatalf("unresolved %+v", s)
			}
			ids[s.ID] = true
			ranks[[2]int{s.ID, s.Level}] = true
		}
	}
	if len(ids) != 120 || len(ranks) != 361 {
		t.Fatal(len(ids), len(ranks))
	}
	for npc, item := range map[int]int{12001: 6660, 12052: 6662, 12169: 6661} {
		count := 0
		for _, g := range r.boss.loot[npc] {
			for _, x := range g.Items {
				if x.SelfID == item {
					count++
					if g.Overall != 30 || x.Max != 1 || x.Min != 1 || len(g.Items) != 1 {
						t.Fatal(g)
					}
					if id, n := g.raidRoll(0, func() float64 { return .29 }); id != item || n != 1 {
						t.Fatal(id, n)
					}
					if id, _ := g.raidRoll(0, func() float64 { return .30 }); id != 0 {
						t.Fatal("chance boundary")
					}
					if id, _ := g.raidRoll(9, func() float64 { return .1 }); id != 0 {
						t.Fatal("deep blue")
					}
				}
			}
		}
		if count != 1 {
			t.Fatal(npc, count)
		}
	}
	for id := range r.boss.sites {
		if len(r.boss.loot[id]) == 0 {
			t.Error("no loot table", id)
		}
	}
}

func TestRaidSupply(t *testing.T) {
	w, tr := raidScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	p := w.Raids[7]
	s := p.Review.Stock[0]
	u := e.byID[s.Actor]
	u.Shots = nil
	u.PetPlan = &PetPlan{Reserve: 100, Adena: 99 + int64(s.Required)*3}
	w.RaidOffers = []RaidOffer{{Item: s.Item, Count: s.Required, Price: 3, Position: u.Actor.Position}}
	e.raidOrders()
	if p.Stage != "supply" || p.Review.Reason != "raid_consumables_funds" || u.Shots[s.Item] != 0 {
		t.Fatal(p)
	}
	clear(e.used)
	u.PetPlan.Adena++
	e.at += 1000
	e.raidOrders()
	if u.PetPlan.Adena != 100 || u.Shots[s.Item] != s.Required || w.RaidOffers[0].Count != 0 {
		t.Fatal(p, u.Shots)
	}
	other := e.byID[p.Members[3]]
	other.PetPlan = &PetPlan{Adena: 10000}
	other.Shots = nil
	clear(e.used)
	e.raidOrders()
	if p.Review.Reason != "raid_supplies_unavailable" || other.PetPlan.Adena != 10000 {
		t.Fatal("resold stock", p)
	}
	e.at = p.PrepareUntil
	e.raidOrders()
	if p.Stage != "failed" {
		t.Fatal("unbounded preparation")
	}
}

func TestRaidReadiness(t *testing.T) {
	for _, reason := range []string{"raid_equipment", "raid_tank_shield", "raid_tank_body", "raid_tank_survival", "raid_damage_below_regeneration", "raid_fight_too_long", "raid_healing_mana", "raid_shot_reserve"} {
		w, tr := raidScene()
		u := w.Squads[7].Units
		switch reason {
		case "raid_equipment":
			u[11].Weapon.Kind = ""
		case "raid_tank_shield":
			u[7].Bag.Equipped = []int{25, 32}
		case "raid_tank_body":
			u[7].Bag.Equipped = []int{18, 25}
		case "raid_tank_survival":
			u[7].HP = 1
			u[7].MaxHP = 1
		case "raid_damage_below_regeneration":
			tr.boss.regen = map[int]float64{10001: 5000}
		case "raid_fight_too_long":
			v := tr.templates[10001]
			v.MaxHP = 100000000
			tr.templates[10001] = v
		case "raid_healing_mana":
			u[8].Heal = 1
			u[9].Heal = 1
		case "raid_shot_reserve":
			u[7].Weapon.Soulshot = 0
		}
		if _, err := w.encounter(1000, tr); err != nil || w.Raids[7].Review.Reason != reason {
			t.Fatal(reason, err, w.Raids[7])
		}
	}
}

func TestRaidDistribution(t *testing.T) {
	w, tr := raidScene()
	tr.boss.items[69] = raidGear{Kind: "Weapon.Sword", Slot: 7, Stats: equipmentStats{PAtk: 50}}
	tr.boss.loot = map[int][]dropGroup{10001: {
		{100, []materialDrop{{69, 1, 1, 100}}},
		{100, []materialDrop{{69, 1, 1, 100}}},
		{100, []materialDrop{{2021, 3, 3, 100}}},
		{100, []materialDrop{{57, 70, 70, 100}}},
	}}
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	e.raidOrders()
	c := e.byID[7]
	c.Bag.Limit = 1
	c.Bag.Items = map[int]int{111: 1}
	e.byID[11].Bag.Target = 69
	o := e.byID[-bossSlot(10001)]
	e.damage(blow{c, o, 5000}, "hit")
	e.damage(blow{c, o, 5000}, "hit")
	p := w.Raids[7]
	if len(p.Drops) != 3 || p.Drops[0].Recipient != 11 || p.Drops[1].Recipient != 10 || len(w.Unclaimed) != 1 || w.Unclaimed[0].Item != 2021 || c.PetPlan.Adena != 70 {
		t.Fatal(p.Drops, w.Unclaimed)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved World
	if err = json.Unmarshal(data, &saved); err != nil || saved.Squads[7].Units[11].Bag.Items[69] != 1 || len(saved.Unclaimed) != 1 {
		t.Fatal("snapshot", err)
	}
}

func TestRaidEffects(t *testing.T) {
	w, tr := raidScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	boss := e.byID[-bossSlot(10001)]
	o := e.byID[7]
	e.raidOrders()
	boss.HP = 200
	e.raidImpact(boss, boss, Skill{ID: 4784, Level: 5, Effect: "boss_chant_of_life", Duration: 15000})
	e.at += 1000
	e.periodic()
	if boss.HP != 867 {
		t.Fatal("hot", boss.HP)
	}
	e.raidImpact(boss, o, Skill{ID: 4182, Level: 2, Effect: "poison", BaseChance: 100, Radius: 200, Duration: 30000})
	e.at += 3000
	e.periodic()
	if o.HP != 1982 || e.byID[9].HP != 1982 {
		t.Fatal("aura", o.HP, e.byID[9].HP)
	}
}
