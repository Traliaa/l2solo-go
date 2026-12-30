package interlude

import (
	"os"
	"testing"
	"time"
)

// Entered only through the empty loopback PostgreSQL fixture. No refills,
// direct inventory edits or synthetic trades after admission.
func testGroupEconomy(t *testing.T, g *Game, home point, spawn func(int32, point) *npc) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g.experience.ToLevel[21] = 10000000
	for id, c := range g.classes {
		c.maxLoad = 1000
		c.curve = g.experience
		g.classes[id] = c
	}
	g.defs[57] = itemDef{slot: -1, stackable: true}
	g.defs[6701] = itemDef{slot: 7, grade: "D", ss: 1, weaponType: "SWORD", stats: map[string]int32{"pAtk": 30, "pAtkSpd": 450, "pAtkRange": 60}}
	g.defs[6702] = itemDef{slot: -1, grade: "D", price: 1, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true}
	helm := discardHelmet()
	helm.grade = "NONE"
	g.defs[6801] = helm
	g.defs[6802] = itemDef{slot: 6, grade: "D", kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}
	_, err := g.db.ExecContext(ctx, `UPDATE interlude_characters SET xp=2000 WHERE object_id IN (SELECT actor FROM world_one_population_ready);
 INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot)
 SELECT actor,v.id,v.qty,v.slot FROM world_one_population_ready CROSS JOIN (VALUES(57,100,-1),(6701,1,7),(6802,1,6)) v(id,qty,slot)`)
	must(err)
	town := home
	town.x += 620
	vendor := spawn(30101, town)
	vendor.data.Type = "Merchant"
	vendor.data.pages[0] = `<html><a action="bypass -h npc_%objectId%_Buy 89">Buy</a><a action="bypass -h npc_%objectId%_Sell">Sell</a></html>`
	g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 6702}}}}
	var mobs []*npc
	for i := range 16 {
		at := home
		at.x += int32(i%4-2) * 40
		at.y += int32(i/4-2) * 40
		n := spawn(20101, at)
		n.data.Reward.XP = 12
		n.hp, n.maxHP = 140, 140
		n.data.Stats.HP.Value = 140
		n.respawn = 18 * time.Second
		n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 6801, Min: 1, Max: 1, Chance: 100}}}}
		mobs = append(mobs, n)
	}
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { must(conn.Close()) }()
	w := worldTrio{g: g, conn: conn}
	defer func() { must(w.close()) }()
	for tries := 0; tries < 8 && len(w.members) < 30; tries++ {
		must(w.refresh(ctx))
	}
	if len(w.parties) != 10 || !w.campus.errands {
		t.Fatal("admission", len(w.parties))
	}
	type ledger struct {
		income, expense, sales, buys, cycles int
		sold                                 map[*play]bool
		runner                               *play
		cash                                 int32
		returned, assisted                   map[*play]bool
	}
	var books [10]ledger
	now := time.Now()
	for i, p := range w.parties {
		books[i].sold = map[*play]bool{}
		books[i].returned = map[*play]bool{}
		books[i].assisted = map[*play]bool{}
		if len(p.members) != 3 || !p.assemble(now) {
			t.Fatal("formation", i)
		}
		for _, s := range p.members {
			must(s.syncNPCs())
			if s.count(57) != 100 {
				t.Fatal("funds", s.user, s.count(57))
			}
		}
		if i < 3 {
			target := p.members[2]
			for _, s := range p.members {
				if fieldRole(s) == 2 {
					target = s
				}
			}
			mobs[i].provoke(target.actor)
			if p.safeDeparture() {
				t.Fatal("unsafe dispatch", i)
			}
			if step := p.chooseCourse(now); step != nil && step.step.restock != nil {
				t.Fatal("ignored threat", i)
			}

		}
	}
	start := time.Now()
	realtime := os.Getenv("TEST_HUNT_REALTIME") == "1"
	for tick := range 9000 {
		if realtime {
			time.Sleep(time.Until(start.Add(time.Duration(tick+1) * 200 * time.Millisecond)))
			now = time.Now()
		} else {
			now = now.Add(200 * time.Millisecond)
		}
		w.beginHunts()
		for offset := range w.parties {
			i := w.huntIndex(offset)
			p := w.parties[i]
			b := &books[i]
			before := p.trip
			must(w.hunt(p, now))
			if before != nil && before.step.restock != nil && p.trip != before {
				if !before.back || distance3(position(before.actor.selected), before.step.restock.field) >= 240 {
					t.Fatal("abandoned", i, tick)
				}
				b.returned[before.actor] = true
				if before.step.sale == nil && b.sold[before.actor] {
					b.cycles++
					delete(b.sold, before.actor)
				}
			}
			active := 0
			for _, s := range p.members {
				if s.errand != nil {
					active++
					if p.trip == nil || p.trip.actor != s {
						t.Fatal("lost runner")
					}
				}
				if b.returned[s] && p.focus != nil && s.auto == p.focus {
					b.assisted[s] = true
				}
			}
			if active > 1 {
				t.Fatal("parallel departures")
			}
			if p.trip != nil && p.trip.step.restock != nil {
				trip := p.trip
				if trip.back && b.runner == trip.actor {
					b.runner = nil
					if trip.step.sale != nil {
						if !trip.step.sale.sent {
							t.Fatal("sale refused", i)
						}
						b.income += 50 * len(trip.step.sale.lines)
						b.sales++
						b.sold[trip.actor] = true
						if trip.actor.count(57)-b.cash != 50*int32(len(trip.step.sale.lines)) {
							t.Fatal("sale credit", i)
						}
					} else {
						v := trip.step.restock.cart[1]
						b.expense += int(v.price * v.count)
						b.buys++
						if b.cash-trip.actor.count(57) != v.price*v.count || v.count <= 0 || trip.actor.count(v.id) != v.count {
							t.Fatal("charge purchase", i, v)
						}
					}
				} else if !trip.back {
					b.runner = trip.actor
					b.cash = trip.actor.count(57)
				}
			}
		}
		if (tick+1)%1500 == 0 {
			for i, b := range books {
				t.Log("progress", tick, i, b.sales, b.buys, b.cycles, len(b.assisted))
			}
		}
	}
	for i, p := range w.parties {
		b := books[i]
		end := 0
		for _, s := range p.members {
			end += int(s.count(57))
			var db int
			must(g.db.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=57", s.selected.ObjectID).Scan(&db))
			if db != int(s.count(57)) {
				t.Fatal("DB balance", i)
			}
		}
		t.Log("group", i, "initial", 300, "sales", b.sales, "buys", b.buys, "cycles", b.cycles, "income", b.income, "spent", b.expense, "balance", end, "assisted", len(b.assisted))
		if end != 300+b.income-b.expense || b.cycles < 2 || len(b.assisted) != 3 || end < 300 {
			t.Error("economy", i)
		}
	}
	t.Log("9000 ticks, realtime", realtime, time.Since(start))
}
