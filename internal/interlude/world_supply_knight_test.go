package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSupplyKnight(t *testing.T) {
	if os.Getenv("TEST_TUTORIAL_DB") == "" || os.Getenv("QA_TUTORIAL_DATA") == "" {
		t.Skip("requires disposable CT0 tutorial database")
	}
	t.Setenv("L2SOLO_BARTZ_KIT", "")
	checkTransferCT0WithFollowup(t, 402, func(s *play, root string) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		if s.qaPilot || !s.worldBot || s.base().level != 20 || s.selected.ClassID != 4 || !s.ownsCharacter() {
			t.Fatal("ordinary Knight required")
		}
		g := s.game
		dir := filepath.Join(root, "data")
		load := func(id int32) {
			if _, ok := g.defs[id]; !ok {
				d, e := g.readItem(root, id)
				must(e)
				g.defs[id] = d
			}
		}
		templateFor := func(id int32) *npcData {
			start := id / 100 * 100
			rows, e := readXMLNPCBatch(filepath.Join(dir, "stats/npcs", fmt.Sprintf("%d-%d.xml", start, start+99)))
			must(e)
			for _, d := range rows {
				if d.ID == id {
					return d
				}
			}
			t.Fatal("missing NPC", id)
			return nil
		}
		at := position(s.selected)
		g.tax = map[int32]int32{}
		g.shops = map[int32]storeList{}
		var merchants []*npc
		for _, id := range []int32{30001, 30060} {
			d := templateFor(id)
			page, e := os.ReadFile(filepath.Join(dir, "html/merchant", fmt.Sprintf("%d.htm", id)))
			must(e)
			d.pages = map[int]string{0: string(page)}
			n := &npc{id: 900000 + id, point: at, data: d}
			// Base taxes for Talking Island and Dion in MerchantPriceConfig.xml.
			g.tax[n.id] = map[int32]int32{30001: 15, 30060: 20}[id]
			var list storeList
			must(readDataXML(filepath.Join(dir, "buylists", fmt.Sprintf("%d00.xml", id)), &list))
			for _, v := range list.Items {
				load(v.ID)
			}
			g.shops[id*100] = list
			merchants = append(merchants, n)
			g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
			s.visible[n.id] = n
		}
		// The training target has simplified defenses, but keeps all original
		// CT0 reward groups, random rolls and XP/SP. Use the ordinary
		// auto-collection path in this test's private Game.
		g.autoLoot = true
		d := templateFor(20048)
		for _, group := range d.Groups {
			for _, v := range group.Items {
				load(v.ID)
			}
		}
		n := lessonMob(s, 935048, 0, 16)
		n.data.ID, n.data.Level, n.data.Reward, n.data.Groups = d.ID, d.Level, d.Reward, d.Groups
		n.hp, n.maxHP, n.respawn = 3, 3, time.Second
		g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
		g.mobiles = []*npc{n}
		now := time.Now().Add(time.Minute)
		fight := func() {
			now = now.Add(6 * time.Second)
			n.health(now, 0)
			must(s.engageMob(n, now))
			must(s.tick(now.Add(time.Second)))
			must(s.action(packet{0x37}.short(0), now.Add(2*time.Second)))
			must(s.tick(now.Add(3 * time.Second)))
			must(s.syncLoot(now.Add(4 * time.Second)))
			must(s.tick(now.Add(5 * time.Second)))
		}
		start := s.count(57)
		for i := 0; i < 320 && s.base().level == 20 && s.count(57) < 15000; i++ {
			fight()
		}
		wallet := s.count(57)
		t.Log("before/after farming", start, wallet, "xp", s.selected.Xp, "hand", s.dutyHand(), "budget", s.kitBudget())
		if start != 0 || wallet < 15000 || s.base().level != 20 || s.dutyHand() != 2369 {
			t.Fatal("unexpected training result")
		}
		checkBalance := func(want int32) {
			t.Helper()
			var total int32
			must(g.db.QueryRowContext(s.ctx, "SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=57", s.selected.ObjectID).Scan(&total))
			if total != want || s.count(57) != want {
				t.Fatal("balance", total, s.count(57), want)
			}
		}
		plan := func() *courseTrip {
			m := &courseMap{racial: true, populationSecond: true, knight: true, byID: map[int32][]*npc{}}
			for _, n := range merchants {
				m.byID[n.data.ID] = []*npc{n}
				m.indexVendor(g, n)
			}
			party := huntingParty{members: []*play{s}, campus: m, home: at}
			now = now.Add(time.Minute)
			return party.chooseCourse(now)
		}
		if trip := plan(); trip != nil && trip.step.buy.id != 0 {
			t.Fatal("unexpected purchase without KIT", trip.step.buy)
		}
		checkBalance(wallet)
		t.Setenv("L2SOLO_BARTZ_KIT", "1")
		var saber offer
		for _, v := range g.buyOffers(merchants[1], 3006000) {
			if v.id == 123 {
				saber = v
			}
		}
		if saber.price != 490800 || g.defs[123].grade != "D" || s.canBuySupply(saber) || s.candidateScore()(123) <= 0 {
			t.Fatal("D quote", saber, s.candidateScore()(123))
		}
		trip := plan()
		if trip == nil {
			t.Fatal("no KIT plan", s.stockReady(now), s.auto != nil, s.gearUpgrade(), s.candidateScore()(1), s.partyIdle())
		}
		v := trip.step.buy
		if trip.target != merchants[0] || v.id != 1 || v.price != 883 || s.count(v.id) != 0 {
			t.Fatal("unexpected quote", v)
		}
		must(s.visitCourse(trip.target, trip.step, now))
		checkBalance(wallet - v.price)
		if s.count(v.id) != 1 || s.dutyHand() != 2369 {
			t.Fatal("purchase", s.count(v.id), s.dutyHand())
		}
		party := huntingParty{members: []*play{s}}
		must(party.upgradeGear(now.Add(time.Second)))
		if s.count(v.id) != 0 || s.dutyHand() != v.id {
			t.Fatal("equip", s.count(v.id), s.dutyHand())
		}
		if retry := plan(); retry != nil && retry.step.buy.id != 0 {
			t.Fatal("duplicate purchase", retry.step.buy)
		}
		checkBalance(wallet - v.price)
		var swords, hand, gradeD int32
		must(g.db.QueryRowContext(s.ctx, `SELECT count(*) FILTER(WHERE item_id=1),
 count(*) FILTER(WHERE item_id=1 AND equipped_slot=7 AND quantity=1),
 count(*) FILTER(WHERE item_id=123) FROM interlude_items WHERE character_id=$1`, s.selected.ObjectID).Scan(&swords, &hand, &gradeD))
		if swords != 1 || hand != 1 || gradeD != 0 {
			t.Fatal("storage", swords, hand, gradeD)
		}
		xp := s.selected.Xp
		for i := 0; i < 10 && s.selected.Xp == xp; i++ {
			fight()
		}
		if s.selected.Xp <= xp || s.dutyHand() != v.id {
			t.Fatal("no combat after purchase")
		}
		t.Log("purchase", v, "balance", wallet-v.price, "combat XP", s.selected.Xp-xp)
	})
}
