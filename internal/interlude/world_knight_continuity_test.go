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
	var spawns spawnList
	must(readDataXML(filepath.Join(root, "data/spawns/Others/19_21.xml"), &spawns))
	n.respawn = 0
	for _, group := range spawns.Groups {
		for _, v := range group.NPCs {
			if v.ID == 20775 {
				n.respawn = time.Duration(v.Delay) * time.Second
			}
		}
	}
	if n.respawn != 30*time.Second || n.data.Level != 17 || len(n.data.Groups) == 0 || s.count(57) != 0 || s.count(1097) != 0 {
		t.Fatal("field setup", n.respawn, n.data.Level, len(n.data.Groups), s.count(57))
	}
	for _, group := range n.data.Groups {
		for _, item := range group.Items {
			d, err := g.readItem(root, item.ID)
			must(err)
			g.defs[item.ID] = d
		}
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
	s.combatRoll = func(k int32) int32 { return k / 2 }
	xp, sp := s.selected.Xp, s.selected.Sp
	start := time.Now()
	now := start
	var earned, spent, rank int32
	engaged := false
	weapon, coupons := s.itemObject(8821), s.count(8869)
	var defeats int64
	for i := 0; i < 32000; i++ {
		now = now.Add(500 * time.Millisecond)
		n.health(now, 0)
		before := s.count(57)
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
		if delta := s.count(57) - before; delta > 0 {
			earned += delta
		} else if delta < 0 {
			if spent != 0 || delta != -605 || s.count(1097) != 1 {
				t.Fatal("unexpected purchase", delta, spent, before, s.count(1097))
			}
			spent -= delta
		}
		for _, v := range s.learned {
			if v.ID == 70 && v.DisplayLevel > rank {
				if v.DisplayLevel != rank+1 || spent != 605 || s.count(1097) != 0 {
					t.Fatal("rank", v.DisplayLevel, rank, spent)
				}
				rank = v.DisplayLevel
			}
		}
		if rank == 2 && s.base().level == 21 && s.dutyHand() == 8821 && s.auto == nil && len(s.pending) == 0 {
			break
		}
	}
	kills := defeats
	if !engaged || s.base().level != 21 || s.selected.Xp < 1023775 || coupons >= 14 || kills < 2 || rank != 2 || s.selected.Xp != xp+kills*599 || s.selected.Sp != sp+int32(kills)*25-4600 || earned-spent != s.count(57) || s.count(1169) != 0 {
		t.Fatal("field", engaged, kills, rank, s.selected.Xp-xp, s.selected.Sp-sp, earned, spent, s.health, n.hp, s.dutyHand(), p.trip != nil, p.resting, now.Sub(start))
	}
	t.Log("coupons", coupons, "actor", s.selected.ObjectID, "class", s.selected.ClassID, "level", s.base().level, "XP", xp, s.selected.Xp, "SP", sp, s.selected.Sp, "kills", kills, "adena", earned, spent, s.count(57), "Drain", rank, "elapsed", now.Sub(start))
	return now
}
