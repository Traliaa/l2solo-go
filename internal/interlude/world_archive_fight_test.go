package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Q404 handles promotion. Reload the regular CT0 definitions before testing
// inheritance, field decisions and inventory persistence across sessions.
func TestArchiveWizardAfterTransfer(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "0")
	checkTransferCT0WithFollowup(t, 404, func(s *play, root string) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		g, ctx, actor, user := s.game, s.ctx, s.selected.ObjectID, s.user
		if s.qaPilot || !s.worldBot || s.base().level != 20 || s.selected.ClassID != 11 || s.count(8869) != 15 || s.dutyHand() != 6 || s.journal[404] != 0 {
			t.Fatal("Wizard after Q404", s.selected.ClassID, s.dutyHand(), s.count(8869))
		}
		s.leave()
		classes, err := loadRoster(root, g.experience.Max)
		must(err)
		g.classes = classes
		must(g.applyBonuses(root))
		parent := g.classes[10]
		parent.curve = g.experience
		g.classes = roster{10: parent}
		must(g.classes.loadSkills(root))
		must(g.enableWizard(root))
		must(g.loadShadowWeapons(root))
		var teachers struct {
			Rows []struct {
				ID      int32   `xml:"id,attr"`
				Classes []int32 `xml:"classId"`
			} `xml:"npc"`
		}
		must(readDataXML(filepath.Join(root, "data/SkillLearn.xml"), &teachers))
		g.teachers = map[int32][]int32{}
		for _, v := range teachers.Rows {
			g.teachers[v.ID] = v.Classes
		}
		people, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/30000-30099.xml"))
		must(err)
		page, err := os.ReadFile(filepath.Join(root, "data/html/trainer/30033.htm"))
		must(err)
		for _, d := range people {
			if d.ID == 30033 {
				d.pages = map[int]string{0: string(page)}
				teacher := &npc{id: 930033, data: d, point: position(s.selected)}
				k := cellID(teacher.point)
				g.npcs[k] = append(g.npcs[k], teacher)
			}
		}
		if g.shadow == nil || g.shadow.minutes[8824] != 90 {
			t.Fatal("missing D staff")
		}
		login := func() {
			t.Helper()
			s = &play{game: g, ctx: ctx, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(0)))
			must(s.process(ctx, packet{3}))
			if s.selected.ObjectID != actor || s.selected.ClassID != 11 || !s.ownsCharacter() || s.qaPilot || s.health <= 0 {
				t.Fatal("Wizard reentry", actor)
			}
			s.publishPeer()
			s.combatRoll = func(k int32) int32 { return k / 2 }
		}
		login()
		defer func() { s.leave() }()
		start := position(s.selected)
		campus := &courseMap{racial: true, populationSecond: true}
		campus.index(g)
		party := huntingParty{members: []*play{s}, campus: campus, home: start}
		now := time.Now()
		beforeSP := s.selected.Sp
		for i := 0; i < 3000 && (s.dutyHand() != 8824 || s.nextLesson().ID != 0); i++ {
			now = now.Add(250 * time.Millisecond)
			must(party.pulse(now))
		}
		if s.dutyHand() != 8824 || s.count(8869) != 14 || s.count(6) != 1 {
			t.Fatal("missing Levian exchange", s.dutyHand(), s.count(8869), s.count(6))
		}
		t.Log("SP", beforeSP, s.selected.Sp, "HP/MP", s.health, s.mp, "next lesson", s.nextLesson().ID)
		// Wind Strike II–V, Weapon Mastery I–II and Armor Mastery I–III.
		const lessons = 240 + 240 + 1100 + 1100 + 470 + 2100 + 470 + 1100 + 1100
		if beforeSP-s.selected.Sp != lessons {
			t.Fatal("Wizard training", beforeSP, s.selected.Sp, s.nextLesson().ID)
		}
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20700-20799.xml"))
		must(err)
		var n *npc
		for _, d := range rows {
			if d.ID == 20775 {
				hp := int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
				n = &npc{id: 992775, data: d, point: point{start.x + 160, start.y, start.z}, hp: hp, maxHP: hp}
				break
			}
		}
		if n == nil || n.maxHP < 282 || n.data.Level != 17 || n.data.Reward.XP != 599 || n.data.Reward.SP != 25 {
			t.Fatal("Bugbear Raider")
		}
		loadKnightSpawn(t, g, root, n)
		if n.respawn != 30*time.Second {
			t.Fatal("respawn", n.respawn)
		}
		cell := cellID(n.point)
		g.npcs[cell] = append(g.npcs[cell], n)
		g.mobiles = []*npc{n}
		xp, sp := s.selected.Xp, s.selected.Sp
		staff, coupons := s.itemObject(8824), s.count(8869)
		kills := int64(0)
		for pass := range 2 {
			campus = &courseMap{racial: true, populationSecond: true}
			campus.index(g)
			party = huntingParty{members: []*play{s}, campus: campus, home: start}
			cast, spent := false, false
			mp := s.mp
			for i := 0; i < 36000; i++ {
				now = now.Add(500 * time.Millisecond)
				alive := n.health(now, 0) > 0
				must(party.pulse(now))
				if s.health <= 0 {
					t.Fatal("Wizard defeated", kills, s.dutyHand(), s.mp, n.hp, cast, spent)
				}
				if alive && n.hp == 0 {
					kills++
				}
				for _, hit := range s.pending {
					if party.focus == n && hit.spell != nil && hit.spell.id == 1177 && hit.spell.rank == 5 && s.dutyHand() == 8824 {
						cast = true
					}
				}
				// Compare adjacent pulses. MP can regenerate above the login value.
				if cast && s.mp < mp {
					spent = true
				}
				mp = s.mp
				next := s.itemObject(8824)
				if next != 0 && next != staff {
					staff = next
					coupons--
				}
				if s.count(8869) != coupons {
					t.Fatal("coupon mismatch", coupons, s.count(8869))
				}
				if (pass == 0 && kills >= 3 || pass == 1 && s.base().level == 21) && s.selected.Xp == xp+kills*599 && s.dutyHand() == 8824 && s.auto == nil && len(s.pending) == 0 {
					break
				}
			}
			if !cast || !spent || kills < 3 || pass == 1 && s.base().level != 21 || s.selected.Xp != xp+kills*599 || s.selected.Sp != sp+int32(kills)*25 {
				t.Fatal("field", pass, cast, spent, kills, s.selected.Xp-xp, s.selected.Sp-sp, s.base().level, s.health, s.mp, n.hp, s.dutyHand())
			}
			at, cash, level := position(s.selected), s.count(57), s.base().level
			t.Log("Wizard", actor, "level", level, "kills", kills, "XP", s.selected.Xp, "SP", s.selected.Sp, "adena", cash, "coupons", coupons, "staff", staff, "Wind Strike", cast)
			must(s.saveSkillState(ctx, now))
			s.leave()
			must(s.savePosition(ctx))
			login()
			if position(s.selected) != at || s.count(57) != cash || s.base().level != level || s.selected.Xp != xp+kills*599 || s.selected.Sp != sp+int32(kills)*25 || s.dutyHand() != 8824 || s.itemObject(8824) != staff || s.count(8869) != coupons || s.count(6) != 1 || s.shadowDue[staff].IsZero() {
				t.Fatal("lost progress", pass, level, s.dutyHand(), s.count(8869), s.selected.Xp)
			}
		}
	})
}
