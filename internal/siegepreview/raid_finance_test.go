package siegepreview

import (
	"encoding/json"
	pop "l2solo/internal/bots/population"
	"slices"
	"testing"
)

func storeScene() (World, RegionalTerrain, *RaidStore) {
	w, tr := scheduledScene()
	store := &RaidStore{Stock: pop.Inventory{}, Reserved: pop.Inventory{}}
	w.Squads[7].RaidStore = store
	return w, tr, store
}

func TestRaidFinance(t *testing.T) {
	w, tr, store := storeScene()
	e, err := w.encounter(1000, tr)
	if err != nil {
		t.Fatal(err)
	}
	p := w.Raids[7]
	a, b := p.Review.Stock[0], p.Review.Stock[1]
	x, y := e.byID[a.Actor], e.byID[b.Actor]
	x.Shots = nil
	y.Shots = nil
	x.PetPlan = &PetPlan{Adena: 102, Reserve: 100}
	store.Stock[a.Item] = int64(a.Required)
	store.Reserved[a.Item] = 1
	cost := int64(1+b.Required)*3 - 2
	store.Stock[57] = cost + 100
	store.Reserved[57] = 100
	store.Limit = cost - 1
	w.RaidOffers = []RaidOffer{{Item: a.Item, Price: 3, Count: b.Required, Position: x.Actor.Position}}
	e.raidOrders()
	if p.Review.Reason != "raid_supplies_unavailable" || len(x.Shots) > 0 || w.RaidOffers[0].Count != b.Required {
		t.Fatal("overcommitted", p)
	}
	w.RaidOffers[0].Count++
	clear(e.used)
	e.raidOrders()
	if p.Review.Reason != "raid_consumables_funds" || p.Finance.Needed != cost || store.Stock[57] != cost+100 || x.PetPlan.Adena != 102 {
		t.Fatal("overspent", p)
	}
	store.Limit++
	clear(e.used)
	e.raidOrders()
	if p.Finance.Spent != cost || p.Finance.Personal != 2 || store.Stock[57] != 100 || store.Stock[a.Item] != 1 || x.PetPlan.Adena != 100 || w.RaidOffers[0].Count != 0 || x.Shots[a.Item] != a.Required || y.Shots[b.Item] != b.Required {
		t.Fatal(p.Finance, store, x.Shots, y.Shots)
	}
	clear(e.used)
	e.raidOrders()
	if p.Stage != "fight" || store.Stock[57] != 100 {
		t.Fatal(p)
	}
}

func TestRaidFinanceTravel(t *testing.T) {
	w, tr, store := storeScene()
	store.Stock[57] = 10000
	store.Limit = 10000
	w.Squads[7].Units[7].Shots = nil
	w.RaidOffers = []RaidOffer{{Item: 1835, Price: 3, Count: 1000, Position: Point{X: 600}}}
	calendarStep(t, &w, tr, 1000)
	p := w.Raids[7]
	if p.Finance.PriceCap[7] != 3 || store.Stock[57] != 10000 {
		t.Fatal(p.Finance)
	}
	w.RaidOffers[0].Price++
	calendarStep(t, &w, tr, 2000)
	if p.Review.Reason != "raid_supplies_unavailable" || store.Stock[57] != 10000 {
		t.Fatal("stale quote", p)
	}
	calendarStep(t, &w, tr, p.PrepareUntil)
	if p.Review.Reason != "raid_supply_timeout" || store.Stock[57] != 10000 {
		t.Fatal("expiry", p)
	}
}

func TestRaidWarehouse(t *testing.T) {
	w, tr, store := storeScene()
	store.Demand = pop.Inventory{2021: 2}
	store.Resources = map[int]bool{2021: true}
	tr.boss.items[6660] = raidGear{Kind: "Armor.Jewel", Slot: 4, Rank: "b", Stats: equipmentStats{MDef: 48, MaxMP: 21}}
	tr.boss.items[6661] = raidGear{Kind: "Armor.Jewel", Slot: 1, Rank: "a", Stats: equipmentStats{MDef: 71, MaxMP: 31}}
	tr.boss.loot = map[int][]dropGroup{10001: {{100, []materialDrop{{6660, 1, 1, 100}}}, {100, []materialDrop{{6661, 1, 1, 100}}}, {100, []materialDrop{{2021, 3, 3, 100}}}}}
	for i := range w.Squads[7].Clan.Members {
		w.Squads[7].Clan.Members[i].Level = 52
	}
	boss := tr.templates[10001]
	boss.NPCLevel = 52
	tr.templates[10001] = boss
	e := calendarStep(t, &w, tr, 1000)
	tank := e.byID[7]
	before := tank.mDef()
	o := e.byID[-bossSlot(10001)]
	e.damage(blow{tank, o, 2000}, "hit")
	e.damage(blow{tank, o, 2000}, "hit")
	if !slices.Contains(tank.Bag.Equipped, 6660) || tank.mDef() != before+48 || tank.MaxMP != 121 || store.Stock[6660] != 0 || store.Stock[6661] != 1 || store.Stock[2021] != 2 || tank.Bag.Items[2021] != 1 {
		t.Fatal(tank.Bag, store, w.Raids[7].Drops)
	}
	if len(w.Raids[7].Drops) != 4 || w.Raids[7].Drops[0].Recipient != 7 || w.Raids[7].Drops[1].Recipient != 0 {
		t.Fatal(w.Raids[7].Drops)
	}
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved World
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	saved.Squads[7].Clan.Members[1].Level = 61
	calendarStep(t, &saved, tr, w.Guards[-o.id].ReturnAt)
	if saved.Squads[7].RaidStore.Stock[6661] != 0 || !slices.Contains(saved.Squads[7].Units[8].Bag.Equipped, 6661) || saved.Squads[7].Units[7].MaxMP != 121 {
		t.Fatal("reissue", saved.Raids[7])
	}
}

func TestRaidWarehouseExchange(t *testing.T) {
	w, tr, store := storeScene()
	tr.boss.items[6660] = raidGear{Rank: "b", Kind: "Armor.Jewel", Slot: 4, Stats: equipmentStats{MDef: 48, MaxMP: 21}}
	for i := range 2 {
		tr.boss.items[100+i] = raidGear{Kind: "Armor.Jewel", Slot: 4 + i, Stats: equipmentStats{MDef: float64(40 - 10*i)}}
	}
	store.Stock[6660] = 2
	store.Reserved[6660] = 1
	w.Squads[7].Clan.Members[0].Level = 52
	u := w.Squads[7].Units[7]
	u.Bag.Equipped = append(u.Bag.Equipped, 100, 101)
	calendarStep(t, &w, tr, 1000)
	if !slices.Contains(u.Bag.Equipped, 6660) || slices.Contains(u.Bag.Equipped, 101) || store.Stock[101] != 1 || store.Stock[6660] != 1 || u.Bag.JewelDef != 18 {
		t.Fatal(u.Bag, store)
	}
}

func TestRaidDues(t *testing.T) {
	w, tr, store := storeScene()
	store.CollectDues = true
	q := &PetPlan{Adena: 500, Reserve: 495}
	w.Squads[7].Units[7].PetPlan = q
	for i := int64(1); i <= 3; i++ {
		calendarStep(t, &w, tr, i*1000)
	}
	if store.Stock[57] != 0 {
		t.Fatal("charged initial savings")
	}
	q.Adena += 1000
	calendarStep(t, &w, tr, store.Dues.NextAt)
	if store.Stock[57] <= 0 || q.Adena+store.Stock[57] != 1500 || q.Adena < q.Reserve {
		t.Fatal(q.Adena, store)
	}
}

func TestRaidWarehousePriority(t *testing.T) {
	w, tr, store := storeScene()
	tr.boss.items[6662] = raidGear{Rank: "a", Kind: "Armor.Jewel", Slot: 4, Stats: equipmentStats{MDef: 48, MaxMP: 21}}
	tr.boss.items[111] = raidGear{Rank: "b", Kind: "Armor.Jewel", Slot: 5, Stats: equipmentStats{MDef: 35}}
	for i := range 4 {
		w.Squads[7].Clan.Members[i].Level = 61
	}
	w.Squads[7].Units[7].Bag.Equipped = append(w.Squads[7].Units[7].Bag.Equipped, 111)
	w.Squads[7].Units[9].Bag.Target = 6662
	store.Stock[6662] = 2
	e := calendarStep(t, &w, tr, 1000)
	if store.Stock[6662] != 0 || !slices.Contains(e.byID[9].Bag.Equipped, 6662) || !slices.Contains(e.byID[8].Bag.Equipped, 6662) || slices.Contains(e.byID[7].Bag.Equipped, 6662) || e.byID[9].Bag.Target != 0 {
		t.Fatal("priority or duplicate", e.events)
	}
	first := int64(0)
	for _, ev := range e.events {
		if ev.Action == "raid_equip" {
			first = ev.Actor
			break
		}
	}
	if first != 9 {
		t.Fatal("active goal should break healer tie", first)
	}
}
