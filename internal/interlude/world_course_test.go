package interlude

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestWorldCourseTeams(t *testing.T) {
	w := worldTrio{}
	var members []*play
	for _, c := range []int32{4, 4, 11, 11, 15, 15} {
		members = append(members, &play{selected: &storage.InterludeCharacter{ClassID: c}})
	}
	w.formTeams(point{}, members, nil)
	if len(w.parties) != 2 {
		t.Fatal(len(w.parties))
	}
	for _, p := range w.parties {
		for i, s := range p.members {
			if fieldRole(s) != i {
				t.Fatal("unbalanced")
			}
		}
	}
	old := w.parties
	w.parties = nil
	w.formTeams(point{}, members[:5], old)
	if len(w.parties) != 2 || w.parties[0] != old[0] || len(w.parties[1].members) != 2 {
		t.Fatal("lost party")
	}
}

func testCareerHunt(t *testing.T, g *Game) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := g.db.ExecContext(ctx, `UPDATE interlude_characters SET xp=2000,sp=100 WHERE object_id IN (SELECT actor FROM world_one_trio_ready);
 INSERT INTO interlude_bags(character_id) SELECT actor FROM world_one_trio_ready;
 UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`)
	must(err)
	home := point{-71354, 258267, -3104}
	g.experience = &experienceData{Max: 21, ToLevel: make([]int64, 22)}
	c := g.classes[0]
	c.curve = g.experience
	c.gains = map[int]levelGain{}
	for i := 1; i <= 21; i++ {
		g.experience.ToLevel[i] = int64(i * 100)
		c.gains[i] = levelGain{Level: i, HP: 100, MP: 200}
	}
	g.classes[0] = c
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 10: json.RawMessage("[]")}
	mixedTemplates(g, c)
	c.class = 10
	c.points = []point{home}
	g.classes[10] = c
	g.teachers[30001] = []int32{11, 15}
	for _, class := range []int32{11, 15} {
		for i := range g.classes[class].training {
			v := &g.classes[class].training[i]
			if v.ID == 1177 || v.ID == 1011 {
				v.NPC = true
				v.Cost = 70
			}
		}
	}
	g.defs = itemDefs{8869: {slot: -1, stackable: true}}
	for id := int32(1191); id <= 1292; id++ {
		g.defs[id] = itemDef{category: 3, stackable: true, noSale: true, slot: -1}
	}
	link := func(cmd string) string { return "<a action=\"bypass " + cmd + "\">go</a>" }
	g.report.WizardQuest = true
	g.report.ClericQuest = true
	g.wizardPages = map[string]string{"30391-04.htm": link(wizardScript + "30391-08.htm"), "30410-01.htm": link(wizardScript + "30410-02.htm"), "30410-02.htm": link(wizardScript + "30410-03.htm")}
	g.clericPages = map[string]string{"30022-01": link(clericAccept)}
	g.levian = map[int]string{0: link(levianScript), 1: link(levianScript+" 30037-02.htm") + link(levianScript+" 30037-05.htm"), 2: link(levianScript + " 11"), 5: link(levianScript + " 15"), 20: "wizard", 24: "cleric"}
	g.report.KnightQuest = true
	c.class = 4
	g.classes[4] = c
	g.kits[4] = json.RawMessage("[]")
	for id := int32(1161); id <= 1179; id++ {
		g.defs[id] = itemDef{category: 3, stackable: true, noSale: true, slot: -1}
	}
	g.knightPages = map[string]string{}
	for _, id := range []int{30417, 30332, 30289, 30379} {
		for i := 1; i <= 14; i++ {
			next := i + 1
			if id == 30417 && i == 1 {
				next = 5
			}
			if id == 30417 && i == 10 {
				next = 14
			}
			g.knightPages[fmt.Sprintf("%d-%02d.htm", id, i)] = link(knightScript + fmt.Sprintf("%d-%02d.htm", id, next))
		}
	}
	const change = "Script ElfHumanFighterChange1"
	g.fighters = map[int32]fighterMenu{30066: {fighterStep: fighterSteps[0], root: link(change), pages: map[string]string{"30066-01.htm": link(change + " 30066-05.htm"), "30066-05.htm": link(change + " 4"), "30066-27.htm": "knight"}}}
	g.npcs = cells{}
	ids := []int32{30417, 30332, 30289, 30379, 30066, 30001, 30037, 30391, 30409, 30410, 30411, 30412, 30413, 30022, 30253, 30030, 30333, 30408, 30017, 20359, 27030, 27030, 20021, 20026}
	for mob, count := range map[int32]int{20775: 10, 27024: 12, 20038: 20} {
		for range count {
			ids = append(ids, mob)
		}
	}
	for i, id := range ids {
		d := &npcData{ID: id, Type: "Trainer", pages: map[int]string{0: link("Script")}}
		switch {
		case id == 30066:
			d.Type = "VillageMasterFighter"
		case id == 30001:
			d.pages[0] = link("npc_%objectId%_SkillList")
		case id == 30037:
			d.Type = "VillageMasterPriest"
		case id < 30000:
			d.Type = "Monster"
			d.Level = 20
			d.Stats.Defence.Physical = 50
		}
		n := &npc{id: int32(800000 + i), point: home, data: d, hp: 100, maxHP: 100, respawn: time.Hour}
		// The last kill before disconnect is still in the 2.5s credit delay.
		// A respawn supplies the missing trophy through another real kill event.
		if id == 20775 {
			n.respawn = 95 * time.Second
		}
		g.npcs[cellID(home)] = append(g.npcs[cellID(home)], n)
	}
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { _ = conn.Close() }()
	w := worldTrio{g: g, conn: conn}
	must(w.refresh(ctx))
	defer func() { must(w.close()) }()
	if len(w.members) != 3 {
		t.Fatal("missing members")
	}
	now := time.Now()
	prepare := func() {
		t.Helper()
		for _, s := range w.members {
			must(s.syncNPCs())
			s.knight.draw = func() int { return 0 }
			s.wizardRoll = func() int { return 0 }
		}
	}
	prepare()
	p := w.parties[0]
	var before [2]int32
	for i := 0; i < 150; i++ {
		now = now.Add(11 * time.Second)
		must(p.pulse(now))
		if a := p.trip; a != nil {
			s := a.actor
			if a.back && s.selected.ClassID == 11 && len(s.learned) == 0 {
				sp := s.selected.Sp
				s.selected.Sp = 69
				if s.nextLesson().ID != 0 {
					t.Fatal("too little SP")
				}
				s.selected.Sp = sp
				v := &g.classes[11].training[0]
				saved := *v
				must(xml.Unmarshal([]byte(`<skill><item id="999" count="1"/></skill>`), v))
				if s.nextLesson().ID != 0 {
					t.Fatal("missing book")
				}
				*v = saved
			}

			if a.back {
				t.Log(i, s.user, s.selected.ClassID, s.selected.Sp)
			}
			if a.target.monster() && a.target.health(now, 0) > 0 {
				must(s.land(a.target, now, a.target.maxHP))
				if s.knight != nil && len(s.knight.pending) > 0 {
					busy, err := p.coursePulse(now.Add(time.Millisecond))
					must(err)
					if !busy || p.trip != a {
						t.Fatal("did not wait for trophy")
					}
				}
			}
		}
		if i == 6 {
			credited := w.members[0].count(1169)
			if credited != 5 || len(w.members[0].knight.pending) != 1 {
				t.Fatal("unexpected progress before restart", credited)
			}
			must(w.close())
			must(w.refresh(ctx))
			prepare()
			p = w.parties[0]
			if w.members[0].count(1169) != credited {
				t.Fatal("lost trophies")
			}
		}
		must(w.refresh(ctx))
		for j, s := range w.members[1:] {
			if s.selected.ClassID != 10 && len(s.learned) == 0 {
				before[j] = s.selected.Sp
			}
		}
		if w.members[0].selected.ClassID == 4 && len(w.members[1].learned) > 0 && len(w.members[2].learned) > 0 {
			break
		}
	}
	must(w.close())
	must(w.refresh(ctx))
	if len(w.members) != 3 {
		t.Fatal("readmission")
	}
	if k := w.members[0]; k.selected.ClassID != 4 || k.count(8869) != 15 {
		t.Fatal("knight", k.selected.ClassID, k.count(8869))
	}
	p = w.parties[0]
	if p.chooseCourse(now.Add(time.Minute)) != nil {
		t.Fatal("repeated lesson or quest")
	}
	for j, s := range w.members[1:] {
		if s.selected.ClassID != []int32{11, 15}[j] || s.count(8869) != 15 || len(s.learned) != 1 || s.selected.Sp != before[j]-70 || s.nextLesson().ID != 0 {
			t.Fatal("progress", s.user, s.selected.ClassID, s.count(8869), len(s.learned), s.selected.Sp, before)
		}
	}
	if os.Getenv("TEST_TRIO_RACIAL") == "1" {
		must(w.close())
		testRacialHunt(t, g)
	} else {
		t.Run("bartz", func(t *testing.T) { testBartzField(t, &w) })
	}
}

func TestCourseStalled(t *testing.T) {
	now := time.Now()
	s := &play{inside: true, selected: &storage.InterludeCharacter{}}
	p := huntingParty{campus: &courseMap{}, trip: &courseTrip{actor: s, until: now.Add(time.Minute), stalled: now}}
	busy, err := p.coursePulse(now)
	if busy || err != nil || p.trip != nil || !p.nextCourse.After(now) {
		t.Fatal("blocked trip not released")
	}
}
