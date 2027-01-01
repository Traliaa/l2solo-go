package interlude

import (
	"path/filepath"
	"testing"
	"time"
)

// The generator and session are ordinary. Terrain, NPC placement and training
// through the first transfer are fixtures shared with TestOrdinaryTransferCT0.
func TestOrdinaryKnightContinuity(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "0")
	transferSession(t, 402, true, nil, true)
}

func knightContinuity(t *testing.T, p *huntingParty, root string, n *npc) time.Time {
	s := p.members[0]
	g := s.game
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	loadKnightSpawn(t, g, root, n)
	if n.respawn != 30*time.Second || n.data.Level != 17 || s.count(57) != 0 || s.count(1097) != 0 {
		t.Fatal("field setup", n.respawn, n.data.Level, s.count(57))
	}
	knightLessonNPCs(t, s, root)
	cell := cellID(n.point)
	g.npcs[cell] = append(g.npcs[cell], n)
	g.mobiles = []*npc{n}
	p.campus = &courseMap{racial: true, knight: true, populationSecond: true, errands: true}
	p.campus.index(g)
	if len(p.campus.books) == 0 {
		t.Fatal("no vendor")
	}
	return earnKnightDrain(t, p, n, must)
}

func loadKnightSpawn(t *testing.T, g *Game, root string, n *npc) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var spawns spawnList
	must(readDataXML(filepath.Join(root, "data/spawns/Others/19_21.xml"), &spawns))
	n.respawn = 0
	for _, group := range spawns.Groups {
		for _, v := range group.NPCs {
			if v.ID == n.data.ID {
				n.respawn = time.Duration(v.Delay) * time.Second
			}
		}
	}
	if n.respawn == 0 || len(n.data.Groups) == 0 {
		t.Fatal("incomplete spawn", n.data.ID)
	}
	for _, group := range n.data.Groups {
		for _, item := range group.Items {
			d, err := g.readItem(root, item.ID)
			must(err)
			g.defs[item.ID] = d
		}
	}
}

func earnKnightDrain(t *testing.T, p *huntingParty, n *npc, must func(error)) time.Time {
	s := p.members[0]
	g := s.game
	s.combatRoll = func(k int32) int32 { return k / 2 }
	xp, sp := s.selected.Xp, s.selected.Sp
	start := time.Now()
	now := start
	// A pulse may collect adena and pay for a book. Observe committed
	// deltas separately in the disposable ct0_knight database.
	_, err := g.db.ExecContext(s.ctx, `CREATE TABLE knight_cash(actor integer, delta integer);
    CREATE FUNCTION knight_cash_log() RETURNS trigger LANGUAGE plpgsql AS $$
    BEGIN
      INSERT INTO knight_cash VALUES(COALESCE(NEW.character_id,OLD.character_id),
        COALESCE(NEW.quantity,0)-COALESCE(OLD.quantity,0));
      RETURN NULL;
    END $$;
    CREATE TRIGGER knight_cash_change AFTER INSERT OR UPDATE OF quantity ON interlude_items
      FOR EACH ROW WHEN(NEW.item_id=57) EXECUTE FUNCTION knight_cash_log();
    CREATE TRIGGER knight_cash_delete AFTER DELETE ON interlude_items
      FOR EACH ROW WHEN(OLD.item_id=57) EXECUTE FUNCTION knight_cash_log();`)
	must(err)
	defer func() {
		_, e := g.db.ExecContext(s.ctx, `DROP TRIGGER knight_cash_change ON interlude_items;
        DROP TRIGGER knight_cash_delete ON interlude_items;
        DROP FUNCTION knight_cash_log(); DROP TABLE knight_cash;`)
		must(e)
	}()
	var earned, spent, rank int32
	engaged := false
	weapon, coupons := s.itemObject(8821), s.count(8869)
	var defeats int64
	for i := 0; i < 32000; i++ {
		now = now.Add(500 * time.Millisecond)
		n.health(now, 0)
		beforeBook := s.count(1097)
		alive := n.hp > 0
		must(p.pulse(now))
		if alive && n.hp == 0 {
			defeats++
		}
		next := s.itemObject(8821)
		if next != 0 && next != weapon {
			if s.count(8869) != coupons-1 {
				t.Fatal("unpaid replacement", weapon, next, coupons, s.count(8869))
			}
			coupons--
		} else if s.count(8869) != coupons {
			t.Fatal("unmatched coupon", coupons, s.count(8869))
		}
		weapon = next
		if p.focus == n && s.auto == n {
			engaged = true
		}
		if s.health <= 0 {
			t.Fatal("defeated", s.selected.Xp-xp, n.hp, s.dutyHand(), earned, now.Sub(start))
		}
		if s.count(1097) > beforeBook {
			if spent != 0 || s.count(1097) != 1 {
				t.Fatal("duplicate book purchase")
			}
			spent = 605
		}
		for _, v := range s.learned {
			if v.ID == 70 && v.DisplayLevel > rank {
				if v.DisplayLevel != rank+1 || spent != 605 || s.count(1097) != 0 {
					t.Fatal("rank", v.DisplayLevel, rank, spent)
				}
				rank = v.DisplayLevel
			}
		}
		// EndMS is absolute across login. Finish the current cooldown via
		// ordinary pulses before crossing from simulated to wall time.
		if rank == 2 && s.base().level == 21 && s.dutyHand() == 8821 && s.auto == nil && len(s.pending) == 0 && !now.Before(s.skillReuse[70]) {
			break
		}
	}
	var paid, charges int32
	must(g.db.QueryRowContext(s.ctx, `SELECT coalesce(sum(delta) FILTER(WHERE delta>0),0),
        coalesce(-sum(delta) FILTER(WHERE delta<0),0),count(*) FILTER(WHERE delta<0)
        FROM knight_cash WHERE actor=$1`, s.selected.ObjectID).Scan(&earned, &paid, &charges))
	if paid != 605 || paid != spent || charges != 1 {
		t.Fatal("book debits", paid, charges)
	}
	kills := defeats
	if !engaged || s.base().level != 21 || s.selected.Xp < 1023775 || coupons >= 14 || kills < 2 || rank != 2 || s.selected.Xp != xp+kills*599 || s.selected.Sp != sp+int32(kills)*25-4600 || earned-spent != s.count(57) || s.count(1169) != 0 {
		t.Fatal("field", engaged, kills, rank, s.selected.Xp-xp, s.selected.Sp-sp, earned, spent, s.health, n.hp, s.dutyHand(), p.trip != nil, p.resting, now.Sub(start))
	}
	t.Log("coupons", coupons, "actor", s.selected.ObjectID, "class", s.selected.ClassID, "level", s.base().level, "XP", xp, s.selected.Xp, "SP", sp, s.selected.Sp, "kills", kills, "adena", earned, spent, s.count(57), "Drain", rank, "elapsed", now.Sub(start))
	return now
}

// Keep the old spawn alive and closer. Only the field planner chooses the
// next target. The two camps are local offsets on the flat test map.
func knightNextField(t *testing.T, p *huntingParty, root string, old *npc, logout time.Time) time.Time {
	s := p.members[0]
	g := s.game
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if until := s.skillReuse[70]; until.After(time.Now()) {
		t.Fatal("unexpected Drain reuse", time.Until(until))
	}
	t.Log("transition start", position(s.selected), s.dutyHand(), s.health, s.mp)
	// Let the original field respawn during the offline interval.
	if old.health(logout.Add(time.Minute), 0) <= 0 {
		t.Fatal("old camp unavailable")
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20300-20399.xml"))
	must(err)
	start := position(s.selected)
	var n *npc
	for _, d := range rows {
		if d.ID != 20359 {
			continue
		}
		hp := int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
		n = &npc{id: 992359, data: d, point: point{start.x + 1200, start.y, start.z}, hp: hp, maxHP: hp}
		break
	}
	if n == nil || n.data.Level != 19 || n.maxHP < 320 || n.data.Reward.XP != 678 {
		t.Fatal("Ratman Warrior template")
	}
	loadKnightSpawn(t, g, root, n)
	if n.respawn != 20*time.Second {
		t.Fatal("respawn", n.respawn)
	}
	cell := cellID(n.point)
	g.npcs[cell] = append(g.npcs[cell], n)
	g.mobiles = append(g.mobiles, n)
	p.campus = &courseMap{racial: true, knight: true, populationSecond: true, errands: true}
	p.campus.index(g)
	s.combatRoll = func(k int32) int32 { return k / 2 }
	xp, sp := s.selected.Xp, s.selected.Sp
	kills := 0
	planned, cast := false, false
	t.Log("transition camps", old.point, n.point, n.maxHP, n.respawn)
	// Keep persisted skill reuse and the respawn on the same simulated clock.
	now := logout.Add(time.Minute)
	for i := 0; i < 1200; i++ {
		now = now.Add(250 * time.Millisecond)
		alive := n.health(now, 0) > 0
		must(p.pulse(now))
		if i == 0 || i == 90 || i == 300 {
			t.Log("transition decision", i, p.fieldFound, p.home, p.fieldLevel, position(s.selected), n.hp, s.health, s.mp, cast, kills, p.focus == n)
		}
		if p.fieldFound && p.home == n.point {
			planned = true
		}
		if p.focus == old || old.hp != old.maxHP || s.health <= 0 {
			t.Fatal("wrong field or defeated", i, p.fieldLevel, p.home, old.hp, s.health, n.hp, s.dutyHand(), kills, cast, position(s.selected))
		}
		if alive && n.hp == 0 {
			kills++
		}
		for _, hit := range s.pending {
			if hit.spell != nil && hit.spell.id == 70 && hit.spell.rank == 2 {
				cast = true
			}
		}
		if kills == 3 && s.selected.Xp >= xp+3*678 && !now.Before(s.skillReuse[70]) {
			break
		}
	}
	walk := distance3(start, position(s.selected))
	if !planned || !cast || kills != 3 || walk < 700 || s.selected.Xp != xp+3*678 || s.selected.Sp != sp+3*30 {
		t.Fatal("second field", planned, cast, kills, walk, p.fieldLevel, p.home, s.selected.Xp-xp, s.selected.Sp-sp, s.health, s.mp, n.hp, s.dutyHand())
	}
	t.Log("transition", s.selected.ObjectID, "walk", walk, "kills", kills, "XP", s.selected.Xp, "SP", s.selected.Sp, "Drain II", cast)
	return now
}
