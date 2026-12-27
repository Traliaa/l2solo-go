package population

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func executionFixture() (Hunter, SupplyView) {
	h := Hunter{ID: 3, Level: 40, Role: "fighter"}
	s := SupplyView{Revision: 1, Supplies: Supplies{Wallet: 80, Bag: Inventory{}},
		Hunt: HuntView{Recovery: Recovery{HP: 100, MaxHP: 100, MP: 100, MaxMP: 100}},
		Execution: &ExecutionView{Version: 1, Stations: map[int]CraftStation{
			100: {ID: 10, Recipe: 200, Reachable: true, Fee: 20, Town: "A", Revision: 1},
			101: {ID: 11, Recipe: 201, Reachable: true, Fee: 5, Town: "B", Revision: 2}}},
		Economy: &EconomyView{Gear: GearView{Candidates: []UpgradeItem{{ID: 100, Slot: 7, Grade: 2, Base: 100, PAtk: 30}}},
			Routes:  &AcquisitionView{AdenaPerKill: 2, Drops: map[int]DropSource{102: {Spot: "mine", NPC: 40, Yield: .1}}},
			Recipes: map[int]Recipe{100: {1, Inventory{101: 3}}, 101: {2, Inventory{102: 2}}}}}
	return h, s
}
func TestEquipmentReference(t *testing.T) {
	data, err := os.ReadFile("testdata/equipment.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(rows) != 48 {
		t.Fatal(len(rows))
	}
	for i, row := range rows {
		var x struct {
			Caster                       bool
			Items                        []Wearable
			Changes                      []EquipChange
			Required, Held, Ore, Batches int64
			Product                      int
		}
		if err := json.Unmarshal(row, &x); err != nil {
			t.Fatal(err)
		}
		h, s := executionFixture()
		if got := h.Upgrades(x.Items, x.Caster); !slices.Equal(got, x.Changes) {
			t.Errorf("%d got %+v want %+v", i, got, x.Changes)
		}
		s.Supplies.Wallet = 10000
		s.Economy.Recipes[100].Inputs[101] = x.Required
		s.Supplies.Bag = Inventory{101: x.Held, 102: x.Ore}
		s.Execution.Stacks = []CraftStack{{Instance: 1, Item: 101, Amount: x.Held}, {Instance: 2, Item: 102, Amount: x.Ore}, {Instance: 2, Item: 102, Amount: 300}, {Instance: 3, Item: 102, Amount: 50, Protected: true}}
		c, ok := s.craftOrder(s.Economy.Gear.Candidates[0])
		if ok != (x.Product != 0) || ok && (c.Item != x.Product || c.Craft.Batches != x.Batches) {
			t.Errorf("%d got %+v want %d x %d", i, c.Craft, x.Product, x.Batches)
		}
	}
}

func TestOreToEquipment(t *testing.T) {
	h, s := executionFixture()
	now := time.Unix(100, 0)
	var v Visit
	tick := func(action string) Command {
		t.Helper()
		c := v.Step(now, h, s)
		if c.Action != action {
			t.Fatalf("got %+v want %s", c, action)
		}
		return c
	}
	ack := func(c Command) {
		t.Helper()
		if c.Token == 0 || c.Version != s.Execution.Version {
			t.Fatal(c)
		}
		s.Ack = c.Token + 1
		tick("wait")
		s.Ack = c.Token
		if !tick("replan").Replan {
			t.Fatal("missing replan")
		}
		tick("wait")
		s.Execution.Version++
		now = now.Add(6 * time.Second)
	}
	g := Ground{ID: "normal", MinLevel: 40, MaxLevel: 40, Average: 40, Density: 8, ValueHours: 20, Matchup: Matchup{Eligible: true}}
	mine := g
	mine.ID = "mine"
	mine.ValueHours = 0
	s.Hunt.Grounds = []Ground{g, mine}
	if c := tick("travel"); c.SpotID != "mine" || s.Hunt.Grounds[1].ValueHours != 0 {
		t.Fatal(c)
	}
	h.CurrentSpot = "mine"
	m := Mob{ID: 1, TemplateID: 39, SpotID: "mine", Level: 40, Attackable: true, Matchup: Matchup{Eligible: true}}
	ore := m
	ore.ID = 2
	ore.TemplateID = 40
	ore.Distance = 500
	s.Hunt.Targets = []Mob{m, ore}
	if c := tick("hunt"); c.TargetID != 2 {
		t.Fatal(c)
	}
	s.Hunt.Targets[1].Claimed = true
	if c := tick("hunt"); c.TargetID != 1 {
		t.Fatal(c)
	}
	s.Hunt.Targets = nil
	s.Supplies.Bag[102] = 4
	s.Execution.Stacks = []CraftStack{{Instance: 1, Item: 102, Amount: 4}}
	st := s.Execution.Stations[101]
	st.Distance = 1201
	s.Execution.Stations[101] = st
	trip := tick("travel_craft")
	if trip.Town != "B" || trip.Craft.Station.ID != 11 {
		t.Fatal(trip)
	}
	ack(trip)
	st.ID = 12
	st.Distance = 1200
	st.Revision = 3
	s.Execution.Stations[101] = st
	component := tick("craft")
	if component.Fee != 10 || component.Craft.Batches != 2 || component.Craft.Inputs[102] != 4 || component.Craft.Station.ID != 12 || s.Supplies.Bag[102] != 4 {
		t.Fatal(component)
	}
	ack(component)
	s.Supplies.Bag = Inventory{101: 4}
	s.Supplies.Wallet = 70
	s.Execution.Stacks = []CraftStack{{Instance: 2, Item: 101, Amount: 4}}
	final := tick("craft")
	if final.Item != 100 || final.Craft.Batches != 1 || final.Craft.Inputs[101] != 3 || final.Fee != 20 {
		t.Fatal(final)
	}
	ack(final)
	s.Supplies.Bag = Inventory{101: 1, 100: 1}
	s.Supplies.Wallet = 50
	s.Execution.Items = []Wearable{{UpgradeItem: s.Economy.Gear.Candidates[0], Instance: 800, Suitable: true}}
	s.Fighting = true
	tick("wait")
	s.Fighting = false
	equip := tick("equip")
	if !slices.Equal(equip.Equip, []EquipChange{{800, 100, 7}}) {
		t.Fatal(equip)
	}
	ack(equip)
	s.Execution.Items[0].Worn = true
	if c := tick("travel"); c.SpotID != "normal" {
		t.Fatal(c)
	}
}

func TestCraftRefusalAndLimits(t *testing.T) {
	h, s := executionFixture()
	s.Supplies.Bag[102] = 4
	s.Execution.Stacks = []CraftStack{{Instance: 1, Item: 102, Amount: 4}}
	st := s.Execution.Stations[101]
	st.Workshop = true
	st.MP = 5
	st.MPCost = 4
	s.Execution.Stations[101] = st
	var v Visit
	now := time.Unix(50, 0)
	c := v.Step(now, h, s)
	if c.Action != "craft" || c.Craft.Batches != 1 {
		t.Fatal(c)
	}
	s.Ack = c.Token
	s.Failed = true
	if a := v.Step(now, h, s); a.Event != "equipment_failed" {
		t.Fatal(a)
	}
	if a := v.Step(now, h, s); a.Action != "wait" {
		t.Fatal(a)
	}
	s.Execution.Version++
	s.Failed = false
	s.Supplies.Wallet = 4
	if a := v.Step(now, h, s); a.Action == "craft" {
		t.Fatal(a)
	}
	s.Supplies.Wallet = 100
	s.Execution.Stacks[0].Protected = true
	if a := v.Step(now, h, s); a.Action == "craft" {
		t.Fatal(a)
	}
	s.Execution.Stacks[0].Protected = false
	s.Hunt.Recovery.HP = 10
	if a := v.Step(now, h, s); a.Action != "rest" {
		t.Fatal(a)
	}
}

func TestEquipmentGuards(t *testing.T) {
	h, s := executionFixture()
	w := Wearable{UpgradeItem: s.Economy.Gear.Candidates[0], Instance: 22, Suitable: true}
	s.Execution.Items = []Wearable{w}
	s.Supplies.Bag[100] = 1
	s.Economy.Loot = []Loot{{Instance: 22, Item: 100, Kind: "Weapon.Sword", Amount: 1, Base: 100, Tradable: true, NPCOnly: true}}
	_, p := s.plan(h)
	if len(p.Sell) > 0 {
		t.Fatal("planned item sold")
	}
	var v Visit
	now := time.Unix(300, 0)
	c := v.Step(now, h, s)
	if c.Action != "equip" {
		t.Fatal(c)
	}
	s.Ack = c.Token
	s.Failed = true
	v.Step(now, h, s)
	s.Execution.Version++
	if v.Step(now.Add(4*time.Second), h, s).Action == "equip" {
		t.Fatal("cooldown")
	}
	if v.Step(now.Add(5*time.Second), h, s).Action != "equip" {
		t.Fatal("no retry")
	}
	w.Grade = 3
	if len(h.Upgrades([]Wearable{w}, false)) != 0 {
		t.Fatal("high grade")
	}
	w.Suitable = false
	w.Grade = 1
	w.Stopgap = true
	if len(h.Upgrades([]Wearable{w}, false)) != 1 {
		t.Fatal("stopgap")
	}
	w.Reserved = true
	if len(h.Upgrades([]Wearable{w}, false)) != 0 {
		t.Fatal("reserved")
	}
}

func TestEquipmentSourceGuards(t *testing.T) {
	h, s := executionFixture()
	h.CurrentSpot = "mine"
	a := Acquisition{Status: "active", Strategy: "craft", Next: AcquisitionStep{Item: 102, Total: 4, Drop: DropSource{Spot: "mine", NPC: 40}}}
	m := Mob{ID: 1, TemplateID: 39, SpotID: "mine", Level: 40, Attackable: true, Matchup: Matchup{Eligible: true}}
	ore := m
	ore.ID = 2
	ore.TemplateID = 40
	ore.Distance = 500
	s.Hunt.Targets = []Mob{m, ore}
	a.RequiresParty = true
	if s.gearHunt(h, a).TargetID != 1 {
		t.Fatal("party source")
	}
	a.RequiresParty = false
	s.Supplies.Bag[102] = 4
	if s.gearHunt(h, a).TargetID != 1 {
		t.Fatal("material already acquired")
	}
	s.Supplies.Bag[102] = 0
	s.Hunt.Targets[1].Dead = true
	if s.gearHunt(h, a).TargetID != 1 {
		t.Fatal("dead npc")
	}
}

func TestKeyBeforeComponentAndFailedCraft(t *testing.T) {
	h, s := executionFixture()
	h.Level = 52
	s.Economy.Gear.Candidates[0].Grade = 3
	s.Economy.Routes.Keys = map[int][]int{100: {103}}
	s.Economy.Recipes[100].Inputs[103] = 1
	s.Economy.Routes.Drops[103] = DropSource{Spot: "field", NPC: 81, Yield: .8}
	s.Supplies.Bag[102] = 4
	s.Execution.Stacks = []CraftStack{{Instance: 3, Item: 102, Amount: 4}}
	var v Visit
	now := time.Unix(100, 0)
	if c := v.Step(now, h, s); c.Action == "craft" {
		t.Fatal("missing key")
	}
	s.Supplies.Bag[103] = 1
	s.Execution.Version++
	c := v.Step(now, h, s)
	if c.Action != "craft" {
		t.Fatal(c)
	}
	s.Ack = c.Token
	s.Failed = true
	v.Step(now, h, s)
	snapshot := s.Execution
	s.Execution = nil
	if c := v.Step(now, h, s); c.Action != "wait" {
		t.Fatal(c)
	}
	s.Execution = snapshot
	s.Execution.Version++
	s.Failed = false
	// A failed draw may have consumed all ore. No speculative output.
	s.Execution.Stacks = nil
	s.Supplies.Bag[102] = 0
	h.CurrentSpot = "mine"
	s.Hunt.Targets = []Mob{{ID: 9, TemplateID: 40, SpotID: "mine", Level: 52, Attackable: true, Matchup: Matchup{Eligible: true}}}
	if c := v.Step(now, h, s); c.Action != "hunt" || c.TargetID != 9 {
		t.Fatal(c)
	}
}

func TestIndependentComponentStation(t *testing.T) {
	h, s := executionFixture()
	delete(s.Execution.Stations, 100)
	s.Execution.Stacks = []CraftStack{{Instance: 1, Item: 102, Amount: 4}}
	s.Supplies.Bag[102] = 4
	var v Visit
	c := v.Step(time.Unix(100, 0), h, s)
	if c.Action != "craft" || c.Item != 101 {
		t.Fatal(c)
	}
}
