package interlude

import (
	"fmt"
	pr "l2solo/internal/interlude/profession"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Minimal synthetic trial scripts exercise the real session, journal,
// event interpreter and promotion transaction without private pack files.
func testSecondHunt(t *testing.T, g *Game, start int64) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sql := func(q string) { t.Helper(); _, err := g.db.ExecContext(ctx, q); must(err) }
	setup, err := os.ReadFile("../../scripts/world_one_second_paths.sql")
	must(err)
	sql(string(setup))
	sql(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"4"}' WHERE server_id=1;
 INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,i,1 FROM world_one_starters CROSS JOIN unnest(ARRAY[6101,6102,6103]) AS i WHERE slot=4;`)
	for i, grade := range []string{"D", "C", "B"} {
		g.defs[6101+int32(i)] = itemDef{slot: 6, grade: grade, stats: map[string]int32{"pDef": 30 + int32(i)*10}}
	}
	home := point{-71354, 258267, -3104}
	g.npcs = cells{}
	g.mobiles = nil
	g.teachers = map[int32][]int32{}
	g.defs[8870] = itemDef{slot: -1, stackable: true}
	exp := &experienceData{Max: 81, ToLevel: make([]int64, 82)}
	copy(exp.ToLevel, g.experience.ToLevel)
	g.experience = exp
	c := g.classes[11]
	c.curve = exp
	c.pAtk = 50
	c.pSpeed = 450
	for i := 21; i <= 81; i++ {
		c.gains[i] = levelGain{Level: i, HP: 100, MP: 200}
		exp.ToLevel[i] = start + int64(i-20)*100
		if i > 76 {
			exp.ToLevel[i] += 2299404
		}
	}
	g.classes[11] = c
	c.class = 12
	g.classes[12] = c
	seq := int32(910000)
	spawn := func(id, lv int32, at point) *npc {
		seq++
		n := &npc{id: seq, point: at, data: &npcData{ID: id, Type: "Trainer", pages: map[int]string{0: "<html></html>"}}, hp: 1, maxHP: 1, respawn: time.Hour}
		if lv > 0 {
			n.data.Type = "Monster"
			n.data.Level = lv
			n.data.Stats.Defence.Physical = 50
			n.data.Stats.Defence.Magic = 50
			g.mobiles = append(g.mobiles, n)
		}
		g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
		return n
	}
	for i := int32(0); i < 4; i++ {
		at := home
		at.x += i * 1100
		n := spawn(20200+i, 20+i*5, at)
		n.data.Reward.XP = 500
	}
	pack := &careerPack{rules: map[int]*pr.Rules{}, scripts: map[int]string{}, pages: map[string]map[string]string{}, dir: t.TempDir()}
	g.careers = pack
	r := pr.Routes(11)[0]
	link := func(cmd string) string { return "<a action=\"bypass Script " + cmd + "\">go</a>" }
	for i, id := range r.Quests {
		mark := r.Proofs()[i]
		g.defs[int32(mark)] = itemDef{category: 3, slot: -1, stackable: true, noSale: true}
		script := fmt.Sprintf("Q%05d_Test", id)
		npcID, mob := 31001+i, 21001+i
		spawn(int32(npcID), 0, home)
		spawn(int32(mob), 35, home)
		path := filepath.Join(pack.dir, strconv.Itoa(id))
		must(os.Mkdir(path, 0700))
		page := fmt.Sprintf("%d-01.htm", npcID)
		html := link(script + " begin")
		pack.pages[script] = map[string]string{page: html}
		must(os.WriteFile(filepath.Join(path, page), []byte(html), 0600))
		rules, err := pr.ReadRules([]byte(fmt.Sprintf(`{"Script":"%s","AddStartNpc":[%d],"AddTalkId":[%d],"AddKillId":[%d],"Events":{
 "onTalk":{"Op":"block","Args":[{"Op":"if","Args":[{"Op":"call:st.isCond","Args":[{"Op":"n:2"}]},{"Op":"block","Args":[{"Op":"call:giveItems","Args":[{"Op":"var:player"},{"Op":"n:%d"},{"Op":"n:1"}]},{"Op":"call:st.exitQuest"}]},{"Op":"return","Args":[{"Op":"s:%s"}]}]}]},
 "onEvent":{"Op":"block","Args":[{"Op":"call:st.startQuest"}]},
 "onKill":{"Op":"block","Args":[{"Op":"call:st.setCond","Args":[{"Op":"n:2"}]}]}
 }}`, script, npcID, npcID, mob, mark, page)))
		must(err)
		pack.rules[id] = &rules
		pack.scripts[id] = script
	}
	spawn(30115, 0, home)
	pack.pages[r.Script()] = map[string]string{r.Entry(): link(r.Script() + " 30115-03.htm"), "30115-03.htm": link(r.Script() + " 12"), r.Response(40, map[int]int{2674: 1, 2734: 1, 2840: 1}): "done"}
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { _ = conn.Close() }()
	w := worldTrio{g: g, conn: conn}
	must(w.refresh(ctx))
	defer func() { must(w.close()) }()
	if len(w.members) != 4 || !w.campus.populationSecond {
		t.Fatal("admission", len(w.members))
	}
	s := w.members[3]
	var party *huntingParty
	for _, p := range w.parties {
		if p.members[0] == s {
			party = p
		}
	}
	if party == nil || s.base().level != 20 || s.career == nil {
		t.Fatal("initial class")
	}
	equipped := func(s *play) int32 {
		for _, v := range s.bag() {
			if v.EquippedSlot == 6 {
				return v.ItemID
			}
		}
		return 0
	}
	now := time.Now()
	sawD, restarted := false, false
	for i := 0; i < 500; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
		if s.base().level < 40 {
			if equipped(s) != 6101 {
				t.Fatal("early gear", equipped(s))
			}
			sawD = true
		}
		if !restarted && s.journal[214] == -1 {
			if s.selected.ClassID != 11 || s.count(2674) != 1 || s.count(8870) != 0 {
				t.Fatal("premature transfer")
			}
			must(w.close())
			must(w.refresh(ctx))
			s = w.members[3]
			for _, p := range w.parties {
				if p.members[0] == s {
					party = p
				}
			}
			if party.members[0] != s || s.journal[214] != -1 || s.count(2674) != 1 {
				t.Fatal("lost trial")
			}
			restarted = true
		}
		if s.selected.ClassID == 12 && equipped(s) == 6102 {
			break
		}
	}
	if !sawD || !restarted || s.selected.ClassID != 12 || s.count(8870) != 15 || equipped(s) != 6102 {
		t.Fatal("second transfer", s.selected.ClassID, s.base().level, s.selected.Xp, equipped(s), s.journal[214], s.journal[217], s.journal[228], s.page, position(s.selected), party.home, s.target)
	}
	must(w.refresh(ctx))
	must(w.close())
	must(w.refresh(ctx))
	if len(w.members) != 4 {
		t.Fatal("re-entry")
	}
	s = w.members[3]
	for i, id := range r.Quests {
		if s.journal[id] != -1 || s.count(int32(r.Proofs()[i])) != 0 {
			t.Fatal("proof", id, s.journal[id])
		}
	}
	if s.selected.ClassID != 12 || s.base().level != 40 || s.count(8870) != 15 || equipped(s) != 6102 {
		t.Fatal("lost promotion")
	}
	t.Log("level 40, class 12, three proofs consumed, D to C gear persisted")
	must(w.close())
	w.campus = courseMap{}
	sql("DELETE FROM interlude_items WHERE item_id=57 AND character_id=(SELECT actor FROM world_one_starters WHERE slot=4); INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,57,1011 FROM world_one_starters WHERE slot=4")
	g.defs[57] = itemDef{slot: -1, stackable: true}
	g.defs[1060] = itemDef{slot: -1, price: 10, stackable: true, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}
	g.defs[6104] = itemDef{slot: 6, grade: "C", price: 200, stats: map[string]int32{"pDef": 45}}
	g.defs[6105] = itemDef{slot: 6, grade: "C", price: 900, stats: map[string]int32{"pDef": 60}}
	vendor := spawn(30101, 0, home)
	vendor.data.Type = "Merchant"
	vendor.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_Buy 89\">Buy</a></html>"
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 6104}, {ID: 6105}, {ID: 1060}}}}
	g.tax = map[int32]int32{vendor.id: 10}
	for i := int32(0); i < 3; i++ {
		at := home
		at.x += i * 1100
		n := spawn(20301+i, 40+i*4, at)
		n.data.Reward.XP = 400
	}
	must(w.refresh(ctx))
	s = w.members[3]
	for _, p := range w.parties {
		if p.members[0] == s {
			party = p
		}
	}
	if !w.campus.extended || len(w.campus.vendors) != 2 || len(w.campus.stores) != 1 || party.members[0] != s {
		t.Fatal("supply admission", len(w.campus.vendors))
	}
	for i := 0; i < 500 && s.base().level < 52; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	for i := 0; i < 90 && s.count(1060) == 0; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	if s.base().level != 52 || s.count(1060) != 1 || s.count(57) != 780 || equipped(s) != 6103 || s.count(6104) != 1 || s.count(6105) != 0 {
		t.Fatal("supply", s.base().level, s.count(57), equipped(s), s.count(6104), s.page, position(s.selected), party.home, s.base().maxLoad)
	}
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[3]
	if s.base().level != 52 || equipped(s) != 6103 || s.count(57) != 780 || s.count(6104) != 1 {
		t.Fatal("level 52 re-entry")
	}
	if s.count(1060) != 1 || s.canBuySupply(offer{id: 1060, price: 11}) {
		t.Fatal("missing or duplicate reserve after re-entry")
	}
	for _, p := range w.parties {
		if p.members[0] == s {
			party = p
		}
	}
	now = time.Now()
	s.health = 20
	must(party.pulse(now))
	if s.count(1060) != 0 || s.potion.next.IsZero() {
		t.Fatal("dose not used", s.count(1060), s.health)
	}
	must(party.pulse(now.Add(2200 * time.Millisecond)))
	if s.health < 36 || s.count(57) != 780 {
		t.Fatal("dose effect", s.health, s.count(57))
	}
	if s.canBuySupply(offer{id: 1060, price: 11}) {
		t.Fatal("restock during active effect")
	}
	must(party.pulse(now.Add(16 * time.Second)))
	if s.canBuySupply(offer{id: 1060, price: 79}) || !s.canBuySupply(offer{id: 1060, price: 78}) {
		t.Fatal("potion budget")
	}
	var remaining int
	must(g.db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=1060", s.selected.ObjectID).Scan(&remaining))
	if remaining != 0 {
		t.Fatal("dose still in storage")
	}
	// Finish the previous visit before replacing this field and its vendors.
	for i := 0; s.errand != nil && i < 120; i++ {
		must(party.pulse(now.Add(time.Duration(i+17) * time.Second)))
	}
	if s.errand != nil {
		t.Fatal("prior trip still active", s.errand)
	}
	t.Log("level 52, purchase with 10% tax, B gear persisted, emergency potion consumed")
	must(w.close())
	w.campus = courseMap{}
	if os.Getenv("TEST_TRIO_UNLOAD") == "1" {
		testUnload(t, &w, home, spawn, equipped)
		return
	}
	if os.Getenv("TEST_TRIO_TOWN") == "1" {
		testSupplyReturn(t, &w, home, spawn)
		return
	}
	// Fixture with a trained smith, a component recipe and an equipment scroll.
	sql(fmt.Sprintf("UPDATE interlude_characters SET xp=%d,class_id=57 WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=8)", exp.ToLevel[40]))
	sql("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,6201,1 FROM world_one_starters WHERE slot=8; INSERT INTO interlude_training(character_id,skill_id,skill_level) SELECT actor,172,4 FROM world_one_starters WHERE slot=8; UPDATE bot_profile SET settings=jsonb_set(settings,'{BotPopulation.maxPlayingPopulation}','8') WHERE server_id=1")
	c.class = 57
	c.training = []skillLearn{{ID: 172, Level: 4, Def: skillDefinition{ID: 172, DisplayID: 172, DisplayLevel: 4}}}
	for _, id := range []int32{254, 42} {
		c.skills = append(c.skills[:len(c.skills):len(c.skills)], skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, magicLevel: 50, cost: 1, reach: 160, escape: 300, hit: 200, reuse: 1000}})
	}
	g.classes[57] = c
	g.report.Warsmith = true
	g.defs[6201] = itemDef{slot: -1, stackable: true}
	g.defs[1867] = itemDef{slot: -1, stackable: true}
	g.defs[6202] = itemDef{slot: 6, grade: "C", stats: map[string]int32{"pDef": 50}}
	recipe := craftRecipe{ID: 99, Scroll: 6201, Level: 4, Kind: "dwarven", Chance: 100, Materials: []craftItem{{1867, 1}, {1867, 1}}, Output: craftItem{6202, 1}}
	recipe.Cost.MP = 2
	part := recipe
	part.ID, part.Scroll = 98, 6203
	part.Output = craftItem{1868, 1}
	g.defs[1868] = itemDef{slot: -1, stackable: true}
	recipe.Materials = []craftItem{{1868, 1}}
	sql("INSERT INTO interlude_recipes(character_id,recipe_id) SELECT actor,98 FROM world_one_starters WHERE slot=8")
	g.recipes = map[int32]craftRecipe{99: recipe, 98: part}
	g.scrolls = map[int32]int32{6201: 99}
	g.autoLoot = true
	quarry := spawn(20400, 40, home)
	quarry.data.Reward.XP = 10
	quarry.data.Spoil = []dropEntry{{ID: 1867, Min: 2, Max: 2, Chance: 100}}
	must(w.refresh(ctx))
	s = w.members[7]
	for _, p := range w.parties {
		if p.members[0] == s {
			party = p
		}
	}
	if party.members[0] != s || s.craftRank() != 4 || s.count(1867) != 0 {
		t.Fatal("smith admission", s.craftRank(), s.count(1867))
	}
	must(s.smithCraft())
	now = time.Now()
	trip := party.chooseCourse(now)
	if trip == nil || trip.target != quarry {
		t.Fatal("missing material not targeted", s.production(), s.count(6201), w.campus.spoil)
	}
	party.trip = trip
	// Craft cooldown is verified against wall time by recipeAction.
	for until := now.Add(32 * time.Second); time.Now().Before(until) && equipped(s) != 6202; {
		must(party.pulse(time.Now()))
		time.Sleep(100 * time.Millisecond)
	}
	if equipped(s) != 6202 || s.count(1867) != 0 || s.count(6201) != 0 || len(s.botBook) != 2 {
		t.Fatal("craft", equipped(s), s.count(1867), s.count(6201), s.botBook, s.mp, s.base().level, position(s.selected), party.trip, quarry.hp, quarry.spoil, s.target, s.botQuarry != nil, s.count(1868))
	}
	must(w.close())
	must(w.refresh(ctx))
	s = w.members[7]
	must(s.smithCraft())
	if equipped(s) != 6202 || len(s.botBook) != 2 || s.botBook[1] != 99 || s.production().ID != 0 {
		t.Fatal("craft re-entry", s.botBook)
	}
	t.Log("Warsmith used Spoil, Sweeper and intermediate recipe before crafting C helmet")
	must(w.close())
	w.campus = courseMap{}
	g.npcs = cells{}
	g.mobiles = nil
	g.defs[1867] = itemDef{slot: -1, stackable: true, price: 10}
	g.defs[6204] = itemDef{slot: 6, grade: "B", price: 1000, stats: map[string]int32{"pDef": 90}}
	order := part
	order.ID, order.Scroll = 100, 6205
	order.Output = craftItem{6204, 1}
	g.recipes[100] = order
	sql("INSERT INTO interlude_recipes(character_id,recipe_id) SELECT actor,100 FROM world_one_starters WHERE slot=8; INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,1867,3 FROM world_one_starters WHERE slot=8")
	sql(fmt.Sprintf("UPDATE interlude_characters SET pos_x=%d+CASE WHEN class_id=57 THEN 100 ELSE 0 END,pos_y=%d,pos_z=%d WHERE object_id IN (SELECT actor FROM world_one_starters WHERE slot IN (4,8))", home.x, home.y, home.z))
	for i := int32(0); i < 3; i++ {
		at := home
		at.x += i*1100 + 300
		n := spawn(20501+i, 52+i*3, at)
		n.data.Reward.XP = 300
	}
	must(w.refresh(ctx))
	buyer, smith := w.members[3], w.members[7]
	must(smith.smithCraft())
	for _, b := range []*play{buyer, smith} {
		must(b.syncNPCs())
		must(b.syncPeers())
	}
	now = time.Now()
	cash, mp := smith.count(57), smith.mp
	// Simulate stale inventory after quoting. Both sides must roll back.
	sql("UPDATE interlude_items SET quantity=2 WHERE item_id=1867 AND character_id=(SELECT actor FROM world_one_starters WHERE slot=8)")
	must(w.market(now))
	must(buyer.loadBags(ctx))
	must(smith.loadBags(ctx))
	if buyer.count(57) != 780 || buyer.count(1867) != 0 || smith.count(57) != cash || smith.count(1867) != 2 {
		t.Fatal("stale sale did not roll back")
	}
	sql("UPDATE interlude_items SET quantity=3 WHERE item_id=1867 AND character_id=(SELECT actor FROM world_one_starters WHERE slot=8)")
	must(smith.loadBags(ctx))
	now = now.Add(3 * time.Second)
	must(w.market(now))
	if buyer.count(57) != 760 || smith.count(57) != cash+20 || buyer.count(1867) != 2 || smith.count(1867) != 1 {
		t.Fatal("material sale", buyer.count(57), smith.count(57), smith.botBook, smith.shopSite(), len(buyer.peers), len(smith.peers), position(buyer.selected), position(smith.selected), buyer.gearUpgrade())
	}
	must(w.market(now.Add(3 * time.Second)))
	if buyer.count(6204) != 1 || buyer.count(1867) != 0 || buyer.count(57) != 710 || smith.count(57) != cash+70 || smith.mp != mp-2 {
		t.Fatal("commission", buyer.count(6204), buyer.count(57), smith.count(57), smith.mp)
	}
	must(w.market(now.Add(6 * time.Second)))
	if buyer.count(57) != 710 || smith.mp != mp-2 {
		t.Fatal("duplicate commission")
	}
	for _, p := range w.parties {
		if p.members[0] == buyer {
			party = p
		}
	}
	for i := 0; i < 500 && buyer.base().level < 61; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	if buyer.base().level != 61 || equipped(buyer) != 6204 {
		t.Fatal("level 61", buyer.base().level, equipped(buyer), position(buyer.selected), party.home)
	}
	must(w.close())
	must(w.refresh(ctx))
	buyer, smith = w.members[3], w.members[7]
	if buyer.base().level != 61 || equipped(buyer) != 6204 || buyer.count(57) != 710 || smith.count(57) != cash+70 || smith.count(1867) != 1 {
		t.Fatal("trade re-entry")
	}
	t.Log("material sale, paid B commission and level 61 persisted")
	must(w.close())
	w.campus = courseMap{}
	w.nextMarket = time.Time{}
	g.npcs = cells{}
	g.mobiles = nil
	// Two synthetic towns in one flat geodata tile, with normal gate menus.
	west := home
	west.x -= 8000
	gate := func(id int32, at point) {
		n := spawn(id, 0, at)
		n.data.Type = "Teleporter"
		n.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_showTeleports\">Go</a></html>"
	}
	gate(30001, home)
	gate(30002, west)
	g.gateHTML = "<html>%locations%</html>"
	route := destination{Name: "West", X: west.x + 320, Y: west.y, Z: west.z, Fee: 20, Item: 57}
	g.gates = map[int32][]destination{30001: {route}, 30002: {{Name: "East", X: home.x, Y: home.y, Z: home.z, Fee: 25, Item: 57}}}
	g.defs[6202] = itemDef{slot: 6, grade: "C", price: 1000, stats: map[string]int32{"pDef": 50}}
	sql("INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,1868,2 FROM world_one_starters WHERE slot=4")
	g.defs[1868] = itemDef{slot: -1, stackable: true, price: 14}
	sql("UPDATE interlude_items SET quantity=3 WHERE item_id=1867 AND character_id=(SELECT actor FROM world_one_starters WHERE slot=8)")
	g.defs[6206] = itemDef{slot: 6, grade: "A", price: 2000, stats: map[string]int32{"pDef": 130}}
	a := order
	a.ID, a.Scroll = 101, 6207
	a.Output = craftItem{6206, 1}
	g.recipes[101] = a
	sql("INSERT INTO interlude_recipes(character_id,recipe_id) SELECT actor,101 FROM world_one_starters WHERE slot=8; INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,1867,2 FROM world_one_starters WHERE slot=4")
	sql(fmt.Sprintf("UPDATE interlude_characters SET pos_x=CASE WHEN class_id=57 THEN %d ELSE %d END,pos_y=%d,pos_z=%d WHERE object_id IN (SELECT actor FROM world_one_starters WHERE slot IN (4,8))", west.x+420, home.x, home.y, home.z))
	for i := int32(0); i < 5; i++ {
		at := west
		at.x += 800 + i*1100
		n := spawn(20601+i, 61+i*3, at)
		n.data.Reward.XP = 300
	}
	must(w.refresh(ctx))
	buyer, smith = w.members[3], w.members[7]
	must(smith.smithCraft())
	var forge *huntingParty
	for _, p := range w.parties {
		if p.members[0] == buyer {
			party = p
		}
		if p.members[0] == smith {
			forge = p
		}
	}
	if forge == nil || party.members[0] != buyer {
		t.Fatal("missing parties")
	}
	for _, b := range []*play{buyer, smith} {
		must(b.syncNPCs())
		must(b.syncPeers())
	}
	now = time.Now()
	// A blocked outbound gate should send the idle smith instead.
	g.gates[30001][0].Min = 77
	solo := map[*play]bool{buyer: true, smith: true}
	if !w.campus.matchTown(buyer, []*play{smith}, solo, now) || !smith.bazaar.visit.moving || buyer.bazaar.visit.moving {
		t.Fatal("reverse route")
	}
	_, err = forge.marketPulse(now.Add(76 * time.Second))
	must(err)
	if buyer.bazaar.visit != nil || smith.bazaar.visit != nil {
		t.Fatal("expired trip")
	}
	now = now.Add(4 * time.Minute)
	g.gates[30001][0].Min = 0
	must(w.market(now))
	if smith.stall == nil || smith.actor.view.Load().shop != smith.stall || buyer.bazaar.visit == nil {
		t.Fatal("advertisement", smith.stall != nil, smith.shopSite(), smith.botBook, len(w.campus.gates), len(forge.members), len(party.members), buyer.count(57), buyer.base().level, position(buyer.selected), position(smith.selected))
	}
	first := smith.stall
	if v, ok := first.find(101); !ok || v.price != 100 {
		t.Fatal("public quote", v)
	}
	must(party.pulse(now))
	fare := 710 - buyer.count(57)
	if fare != 10 && fare != 20 || distance3(position(buyer.selected), west) > 500 {
		t.Fatal("gate fare", fare, position(buyer.selected), buyer.page)
	}
	for i := 0; i < 12 && buyer.count(6206) == 0; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
		must(forge.pulse(now))
		must(w.market(now))
	}
	if buyer.count(6206) != 1 || buyer.count(57) != 610-fare || smith.count(57) != cash+170 || buyer.bazaar.visit != nil {
		t.Fatal("public commission", buyer.count(6206), buyer.count(57), smith.count(57), position(buyer.selected), buyer.bazaar.visit != nil)
	}
	// Emulate an independent customer's normal selection and RecipeShop order.
	selectShop := packet{4}.ints(smith.actor.id, 0, 0, 0).bytes(0)
	must(buyer.process(ctx, selectShop))
	must(buyer.process(ctx, selectShop))
	if buyer.quote != first {
		t.Fatal("client shop menu", buyer.target, smith.actor.id)
	}
	request := packet{0xb6}.ints(smith.actor.id, 99, 1)
	result := make(chan error, 1)
	go func() { result <- buyer.process(ctx, request) }()
waitOrder:
	for {
		select {
		case err := <-result:
			must(err)
			break waitOrder
		case <-time.After(5 * time.Millisecond):
			must(smith.serveOrder())
		}
	}
	if buyer.count(6202) != 1 || buyer.count(1868) != 1 || buyer.count(57) != 560-fare || smith.count(57) != cash+220 {
		t.Fatal("client order", buyer.count(6202), buyer.count(57), smith.count(57))
	}
	must(forge.pulse(smith.bazaar.closeAt))
	if smith.stall != nil || smith.sitting || smith.ask(a) != 110 || smith.ask(order) != 45 {
		t.Fatal("reprice", smith.ask(a), smith.ask(order))
	}
	must(smith.startBazaar(smith.bazaar.reopen))
	if smith.stall == nil || smith.stall == first {
		t.Fatal("failed to reopen")
	}
	if row, ok := smith.stall.find(99); !ok || row.price != 55 {
		t.Fatal("paid public recipe", row)
	}
	must(buyer.process(ctx, request))
	if buyer.count(1868) != 1 || buyer.count(57) != 560-fare || smith.count(57) != cash+220 {
		t.Fatal("stale quote charged")
	}
	trade := func(id int32, bid bool) string {
		t.Helper()
		var cmd string
		for _, row := range smith.bazaar.stock.rows {
			if row.bid == bid && row.item == id {
				cmd = row.cmd
			}
		}
		page, e := buyer.marketBoard("_bbsmarket")
		must(e)
		if cmd == "" || !strings.Contains(page, cmd) {
			t.Fatal("stock list", page, cmd)
		}
		go func() { result <- buyer.process(ctx, packet{0x21}.text(cmd)) }()
		for {
			select {
			case e := <-result:
				must(e)
				return cmd
			case <-time.After(5 * time.Millisecond):
				must(smith.serveOrder())
			}
		}
	}
	old := trade(1867, false)
	must(buyer.process(ctx, packet{0x21}.text(old)))
	if buyer.count(1867) != 1 || buyer.count(57) != 550-fare || smith.count(1867) != 2 {
		t.Fatal("ask/replay", buyer.count(1867), buyer.count(57))
	}
	trade(1868, true)
	if buyer.count(1868) != 0 || smith.count(1868) != 1 || buyer.count(57) != 560-fare {
		t.Fatal("stock bid", buyer.count(1868), buyer.count(57))
	}
	must(smith.closeShop())
	for i := 0; i < 600 && buyer.base().level < 76; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	if buyer.base().level != 76 || equipped(buyer) != 6206 {
		t.Fatal("level 76", buyer.base().level, position(buyer.selected), party.home, equipped(buyer))
	}
	must(w.close())
	must(w.refresh(ctx))
	buyer, smith = w.members[3], w.members[7]
	if buyer.base().level != 76 || equipped(buyer) != 6206 || buyer.count(57) != 560-fare || smith.count(57) != cash+220 || smith.stall != nil {
		t.Fatal("public re-entry")
	}
	t.Log("two towns, public forge, paid travel, A commission, repricing and level 76 persisted", fare)
	must(smith.smithCraft())
	if smith.ask(a) != 110 || smith.ask(order) != 45 {
		t.Fatal("price history", smith.bazaar.rates)
	}
	var kinds int
	must(g.db.QueryRowContext(ctx, "SELECT count(DISTINCT kind) FROM public.bot_market_prices WHERE actor=$1", smith.actor.id).Scan(&kinds))
	if kinds != 4 {
		t.Fatal("market history", kinds)
	}
	t.Log("buy, sell, stale offer, four price event types and restored rates")
	must(w.close())
	w.campus = courseMap{}
	g.npcs = cells{}
	g.mobiles = nil
	loc := home
	sql(fmt.Sprintf("UPDATE interlude_characters SET pos_x=%d,pos_y=%d,pos_z=%d WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=4)", loc.x, loc.y, loc.z))
	arch := g.classes[12]
	arch.class = 94
	g.classes[94] = arch
	g.defs[6622] = itemDef{slot: -1, stackable: true}
	g.defs[7990] = itemDef{slot: -1, stackable: true, category: 3}
	q := pr.Saga{ID: 88, From: 12, To: 94}
	q.NPC[0] = 31021
	q.Item[10] = 7990
	pack.sagas = map[int]pr.Saga{88: q}
	pack.scripts[88] = "Q00088_Test"
	pack.pages[pack.scripts[88]] = map[string]string{"0-01.htm": link("Q00088_Test 0-1"), "0-05.htm": link("Q00088_Test accept"), "0-03.htm": "accepted", "0-06.htm": link("Q00088_Test 0-2"), "0-07.htm": "done"}
	spawn(31021, 0, loc)
	must(w.refresh(ctx))
	buyer = w.members[3]
	for _, p := range w.parties {
		if p.members[0] == buyer {
			party = p
		}
	}
	now = time.Now()
	for i := 0; i < 30 && buyer.journal[88] == 0; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	if buyer.journal[88] != 1 || buyer.count(7990) != 1 {
		t.Fatal("accept saga", buyer.journal[88], buyer.page, w.campus.populationThird)
	}
	must(w.close())
	// Resume from a prepared end-of-quest checkpoint. Middle stages are tested separately.
	sql("UPDATE interlude_quests SET stage=19 WHERE quest_id=88 AND character_id=(SELECT actor FROM world_one_starters WHERE slot=4)")
	g.defs[6220] = itemDef{slot: 6, grade: "S", price: 1000, stats: map[string]int32{"pDef": 170}}
	vendor = spawn(30101, 0, loc)
	vendor.data.Type = "Merchant"
	vendor.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_Buy 89\">Buy</a></html>"
	g.shops[89] = storeList{NPCs: []int32{30101}, Items: []product{{ID: 6220}}}
	for i := int32(0); i < 4; i++ {
		at := loc
		at.x += 300 + 350*i
		n := spawn(20701+i, 76+i, at)
		n.data.Reward.XP = 100
	}
	w.campus = courseMap{}
	must(w.refresh(ctx))
	buyer = w.members[3]
	for _, p := range w.parties {
		if p.members[0] == buyer {
			party = p
		}
	}
	for i := 0; i < 500 && (buyer.base().level < 80 || equipped(buyer) != 6220); i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
	}
	if buyer.selected.ClassID != 94 || buyer.journal[88] != -1 || buyer.count(6622) != 1 || buyer.count(7990) != 0 || buyer.base().level != 80 || equipped(buyer) != 6220 {
		t.Fatal("third", buyer.selected.ClassID, buyer.journal[88], buyer.base().level, equipped(buyer), buyer.page, buyer.count(57), position(buyer.selected))
	}
	must(w.close())
	must(w.refresh(ctx))
	buyer = w.members[3]
	if buyer.selected.ClassID != 94 || buyer.base().level != 80 || buyer.count(6622) != 1 || equipped(buyer) != 6220 {
		t.Fatal("third re-entry")
	}
	t.Log("Saga 88 acceptance, checkpoint 19 to Archmage, S helmet and level 80 persisted")
	must(w.close())
	w.campus = courseMap{}
	g.npcs = cells{}
	g.mobiles = nil
	g.dwarves = &dwarfPack{destiny: true}
	if g.stories == nil {
		g.stories = map[string]string{}
	}
	for _, id := range []int32{118, 5} {
		tpl := g.classes[57]
		tpl.class = id
		tpl.curve = exp
		tpl.gains = c.gains
		g.classes[id] = tpl
	}
	g.defs[7694] = itemDef{slot: 15}
	g.dwarves.talks = map[int32]map[int32]bool{247: {31745: true}}
	g.dwarves.pages = map[int32]map[string]string{247: {"31745-01.htm": link("Q00247_PossessorOfAPreciousSoul4 31745-02.htm"), "31745-02.htm": link("Q00247_PossessorOfAPreciousSoul4 31745-05.htm"), "31745-05.htm": "done"}}
	spawn(31745, 0, home).data.pages[0] = "<html><body></body></html>"
	master := spawn(30109, 0, home)
	master.data.Type = "VillageMasterFighter"
	master.data.pages[0] = "<html><body></body></html>"
	sql(fmt.Sprintf("UPDATE bot_profile SET settings=jsonb_set(settings,'{BotPopulation.maxPlayingPopulation}','\"8\"') WHERE server_id=1; UPDATE interlude_characters SET class_id=118,xp=%d,pos_x=%d,pos_y=%d,pos_z=%d WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=8); INSERT INTO interlude_quests(character_id,quest_id,stage) SELECT actor,i,-1 FROM world_one_starters CROSS JOIN unnest(ARRAY[234,235]) i WHERE slot=8", exp.ToLevel[80], home.x, home.y, home.z))
	must(w.refresh(ctx))
	change := func(want int32) {
		t.Helper()
		actor := w.members[7]
		p := huntingParty{members: []*play{actor, w.members[3], w.members[4]}, home: home, campus: &w.campus}
		for _, member := range p.members {
			g.dropPartyMember(member.actor, true)
		}
		if !p.assemble(now) {
			t.Fatal("form subclass party")
		}
		for i := 0; i < 5 && actor.activeSlot != want; i++ {
			now = now.Add(time.Second)
			must(actor.syncNPCs())
			_, e := p.coursePulse(now)
			must(e)
		}
		if !p.assemble(now) || actor.actor.roster() == nil || len(actor.actor.roster().members) != 3 {
			t.Fatal("rejoin after class change")
		}
		if actor.activeSlot != want {
			t.Fatal("class visit", actor.activeSlot, actor.page, actor.careerStep(&w.campus), actor.journal[234], actor.journal[235], w.campus.noble)
		}
		must(w.refresh(ctx))
		must(w.close())
		must(w.refresh(ctx))
		if w.members[7].activeSlot != want {
			t.Fatal("class re-entry")
		}
	}
	change(1)
	if w.members[7].base().level != 40 || w.members[7].selected.ClassID != 5 {
		t.Fatal("subclass")
	}
	must(w.close())
	sql(fmt.Sprintf("UPDATE interlude_characters SET xp=%d WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=8); INSERT INTO interlude_quests(character_id,quest_id,stage) SELECT actor,i,CASE WHEN i=247 THEN 2 ELSE -1 END FROM world_one_starters CROSS JOIN unnest(ARRAY[241,242,246,247]) i WHERE slot=8", exp.ToLevel[75]))
	must(w.refresh(ctx))
	change(0)
	if w.members[7].base().level != 80 || w.members[7].selected.ClassID != 118 || w.members[7].base().noble != 1 || w.members[7].count(7694) != 1 {
		t.Fatal("main class")
	}
	t.Log("Maestro to Paladin 40 and back to noble Maestro 80 after quest checkpoints, final tiara dialogue and re-entry")
	must(w.close())
	g.defs[6221] = itemDef{slot: 7, grade: "S", stats: map[string]int32{"pAtk": 150, "pAtkSpd": 350, "mAtk": 200}}
	g.defs[6222] = itemDef{slot: 10, grade: "S", stats: map[string]int32{"pDef": 50}}
	g.nobleSkills = []skillDefinition{{ID: 1177, DisplayID: 1177, DisplayLevel: 1, Attack: &attackSkill{id: 1177, rank: 1, hit: 500, power: 1000, magicLevel: 85, cost: 5, reach: 600}}}
	sql(fmt.Sprintf("UPDATE interlude_characters SET pos_x=%d+slot,pos_y=%d,pos_z=%d WHERE object_id IN(SELECT actor FROM world_one_starters WHERE slot IN(4,8)); INSERT INTO interlude_quests(character_id,quest_id,stage) SELECT actor,247,-1 FROM world_one_starters WHERE slot=4; INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) SELECT actor,v.i,1,v.e FROM world_one_starters CROSS JOIN (VALUES(6221,7),(6222,10)) v(i,e) WHERE slot IN(4,8)", home.x, home.y, home.z))
	must(w.refresh(ctx))
	{
		a, b := w.members[3], w.members[7]
		for _, v := range []*play{a, b} {
			v.publishPeer()
		}
		for _, v := range []*play{a, b} {
			must(v.syncPeers())
		}
		now = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
		must(w.olympiad(ctx, now))
		if len(w.league.fights) != 1 {
			t.Fatal("admission", w.campus.arena, a.arenaStatus, b.arenaStatus, a.olympiadPlan(a.base()), b.olympiadPlan(b.base()), a.marketReady(now), b.marketReady(now), len(w.league.queue), a.peers[b.actor.id].actor == b.actor)
		}
		spent := false
		for i := 0; i < 60 && len(w.league.fights) > 0; i++ {
			now = now.Add(200 * time.Millisecond)
			for _, v := range []*play{a, b} {
				must(v.tick(now))
				must(v.syncPeers())
				if float64(v.mp) < v.base().mp {
					spent = true
				}
			}
			must(w.olympiad(ctx, now))
		}
		if !spent || len(w.league.fights) != 0 || !w.league.played[pairKey(a.actor.id, b.actor.id)] {
			t.Fatal("fight", spent, a.health, b.health, a.mp, b.mp, a.target, b.target, a.seat != nil, b.seat != nil)
		}
		rows, e := g.q.BotFights(ctx, 202612)
		must(e)
		if len(rows) != 1 {
			t.Fatal("result", rows)
		}
		result := rows[0]
		sql(fmt.Sprintf("INSERT INTO bot_olympiad SELECT 20261210,%d,%d,%d,%d ON CONFLICT DO NOTHING", result.Loser, result.Winner, result.LoserClass, result.WinnerClass))
		must(w.close())
		must(w.refresh(ctx))
		must(w.league.load(ctx, g, now))
		if w.league.scores[result.Winner].wins != 1 || w.league.scores[result.Loser].games != 1 || !w.league.played[pairKey(result.Loser, result.Winner)] {
			t.Fatal("replay", w.league.scores)
		}
		sql(fmt.Sprintf("INSERT INTO bot_olympiad SELECT d,%d,%d,%d,%d FROM generate_series(20261201,20261209) d", result.Winner, result.Loser, result.WinnerClass, result.LoserClass))
		must(w.olympiad(ctx, now.AddDate(0, 1, 0)))
		if w.league.heroes[result.WinnerClass] != result.Winner || len(w.league.scores) != 0 {
			t.Fatal("rollover")
		}
		for _, v := range w.members {
			if (v.actor.id == result.Winner) != (v.base().hero == 1) {
				t.Fatal("hero flag", v.actor.id)
			}
		}
		t.Log("Two noble sessions fought, spent MP, scored once, reloaded and elected a hero after nine additional seeded wins")
	}
}
