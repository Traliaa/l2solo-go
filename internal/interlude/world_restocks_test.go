package interlude

import (
	"testing"
	"time"
)

func TestWorldPartyChargeForecast(t *testing.T) {
	var use huntConsumption
	if use.packs() != 20 {
		t.Fatal("opening reserve")
	}
	for range 4 {
		use.record(123, 1)
	}
	if use.packs() != 32 {
		t.Fatal("heavy fight", use.packs())
	}
	use.record(123, 2)
	if use.packs() != 20 {
		t.Fatal("respawn", use.packs())
	}
	for i := range 8 {
		use.record(int32(i+1), 3)
	}
	if use.packs() != 8 {
		t.Fatal("rolling reserve", use.packs())
	}
	for range 1000 {
		use.record(9, 4)
	}
	if use.packs() != 60 {
		t.Fatal("outlier", use.packs())
	}
}

// Extend the disposable level 52 hunt with two separate magic shopping trips.
// The first pays both gatekeepers. The second loses both routes after planning.
func testMageRoutes(t *testing.T, w *worldTrio, field point, spawn func(int32, int32, point) *npc) {
	ctx := t.Context()
	g := w.g
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(w.close())
	c := g.classes[12]
	c.magic = 30
	c.mAtk = 30
	c.mSpeed = 333
	spell := skillDefinition{ID: 1177, DisplayID: 1177, DisplayLevel: 1, Attack: &attackSkill{id: 1177, rank: 1, magicLevel: 52, power: 20, hit: 900, reach: 600, cost: 8, initial: 2, reuse: 1800}}
	c.training = append(c.training, skillLearn{ID: 1177, Level: 1, Required: 1, Def: spell})
	g.classes[12] = c
	_, err := g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) SELECT actor,1177,1 FROM world_one_starters WHERE slot=4 ON CONFLICT DO NOTHING")
	must(err)
	weapon := g.defs[6701]
	weapon.stats["mAtk"] = 30
	g.defs[6701] = weapon
	for _, id := range []int32{6704, 6705} {
		must(w.close())
		w.campus = courseMap{}
		g.npcs = cells{}
		g.mobiles = nil
		_, err = g.db.ExecContext(ctx, "DELETE FROM interlude_items WHERE item_id IN (6704,6705) AND character_id=(SELECT actor FROM world_one_starters WHERE slot=4)")
		must(err)
		_, err = g.db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3 WHERE object_id=(SELECT actor FROM world_one_starters WHERE slot=4)", field.x, field.y, field.z)
		must(err)
		town := field
		town.x -= 8000
		gate := func(id int32, at point) {
			n := spawn(id, 0, at)
			n.data.Type = "Teleporter"
			n.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_showTeleports\">Go</a></html>"
		}
		gate(30001, field)
		gate(30002, town)
		g.gateHTML = "<html>%locations%</html>"
		g.gates = map[int32][]destination{30001: {{Name: "Town", X: town.x, Y: town.y, Z: town.z, Fee: 10, Item: 57}}, 30002: {{Name: "Field", X: field.x, Y: field.y, Z: field.z, Fee: 12, Item: 57}}}
		vendor := spawn(30101, 0, town)
		vendor.data.Type = "Merchant"
		vendor.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_Buy 89\">Buy</a></html>"
		near := field
		near.x += 4000
		alternative := spawn(30102, 0, near)
		alternative.data.Type = "Merchant"
		alternative.data.pages[0] = "<html><a action=\"bypass -h npc_%objectId%_Buy 90\">Buy</a></html>"
		item := g.defs[id]
		item.price = 3
		g.defs[id] = item
		expensive := int32(12)
		g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: id}}}, 90: {NPCs: []int32{30102}, Items: []product{{ID: id, Price: &expensive}}}}
		g.tax = map[int32]int32{}
		mob := spawn(20323, 52, field)
		mob.data.Reward.XP = 10
		mob.hp, mob.maxHP = 20, 20
		must(w.refresh(ctx))
		s := w.members[3]
		var p *huntingParty
		for _, party := range w.parties {
			if party.members[0] == s {
				p = party
			}
		}
		if p == nil || s.huntShotKind() != 2 {
			t.Fatal("missing learned spell", len(s.learned))
		}
		start, cash := s.selected.Xp, s.count(57)
		now := time.Now()
		p.trip = p.chooseCourse(now)
		if p.trip == nil || p.trip.step.restock == nil {
			t.Fatal("missing magic route", cash, s.count(1060))
		}
		run := p.trip.step.restock
		if run.vendor != vendor || run.out.gate == nil || run.back.gate == nil || run.cart[1].id != id || run.cart[1].count <= 0 {
			t.Fatal("unprofitable route", id, run)
		}
		price := run.cart[1].count * run.cart[1].price
		fares := run.out.fare + run.back.fare
		if price+fares > cash/10 {
			t.Fatal("return fare not reserved")
		}
		if id == 6705 {
			g.gates[30001][0].Min = 77
			g.gates[30002][0].Min = 77
			fares = 0
		}
		bought, cast, returned := false, false, false
		for range 600 {
			now = now.Add(500 * time.Millisecond)
			before := position(s.selected)
			must(p.pulse(now))
			if id == 6705 && distance3(before, position(s.selected)) > float64(s.speed())*.5+3 {
				t.Fatal("teleported after gate closed")
			}
			if !bought && s.count(id) > 0 {
				if s.count(id) != run.cart[1].count || distance3(position(s.selected), town) > 220 {
					t.Fatal("wrong purchase", id, s.count(id))
				}
				bought = true
			}
			if bought && p.trip == nil && distance3(position(s.selected), field) < 240 {
				returned = true
			}
			for _, h := range s.pending {
				if h.target == mob && h.spell != nil && h.spell.id == 1177 && h.charged && s.shots.loaded[2] == id {
					cast = true
				}
			}
			if s.selected.Xp > start {
				break
			}
		}
		left := s.count(id)
		if !returned || !cast || left > run.cart[1].count-2 || s.shotUse[2].packs() != min(60, 8*(run.cart[1].count-left-1)) || s.selected.Xp <= start || s.count(57) != cash-price-fares {
			t.Log("mob", mob.hp, mob.damage[s.actor], s.actor.here.Load(), s.selected.Xp, s.selected.Sp, s.shots.loaded, s.shots.auto)
			t.Fatal("magic trip", id, bought, returned, cast, left, run.cart[1].count, s.shotUse[2], s.selected.Xp-start, s.count(57), cash, fares, position(s.selected), s.mp, p.trip != nil)
		}
		xp := s.selected.Xp
		must(w.close())
		must(w.refresh(ctx))
		s = w.members[3]
		if s.count(id) != left || s.count(57) != cash-price-fares || s.selected.Xp != xp {
			t.Fatal("lost magic inventory", id)
		}
		t.Log("town mage", item.handler, "bought", run.cart[1].count, "left", left, "fares", fares, "XP", xp-start, "re-entry ok")
	}
}
