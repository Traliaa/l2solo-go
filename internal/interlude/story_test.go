package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkStories(t *testing.T, s *play, talk func(int32), login func(), cash bool) {
	t.Helper()
	send := func(b packet) {
		t.Helper()
		if err := s.process(s.ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	click := func(cmd string) { send(packet{0x21}.text("Script" + cmd)) }
	visit := func(id int32) { talk(id); click("") }
	event := func(name, page string) { click(" " + name + " " + page + ".htm") }
	check := func(id, stage, item int32) {
		t.Helper()
		if s.journal[id] != stage || item != 0 && s.itemObject(item) == 0 {
			t.Fatal("quest", id, s.journal, item, s.page)
		}
	}
	visit(30048)
	event(letters, "30048-06")
	check(1, 0, 0)
	start := func() {
		visit(30048)
		event(letters, "30048-03")
		event(letters, "30048-04")
		event(letters, "30048-06")
		check(1, 1, 687)
	}
	start()
	send(packet{0x64}.ints(1))
	if s.itemObject(687) != 0 {
		t.Fatal("quest item after abort")
	}
	start()
	visit(30006)
	login()
	check(1, 2, 688)
	visit(30048)
	check(1, 3, 1079)
	visit(30033)
	check(1, 4, 1080)
	visit(30048)
	check(1, -1, 906)
	visit(30048)
	send(packet{0x64}.ints(1))
	login()
	check(1, -1, 906)
	if len(s.journal.list()) != 3 {
		t.Fatal("completed quest still active")
	}
	before, _, _ := s.attributes()
	send(packet{0x14}.ints(s.itemObject(906), 0))
	after, _, _ := s.attributes()
	if before.mDef >= after.mDef {
		t.Fatal("necklace", before.mDef, after.mDef)
	}
	visit(30223)
	event(women, "30223-03")
	event(women, "30223-04")
	check(2, 1, 1092)
	visit(30146)
	check(2, 2, 1093)
	visit(30150)
	check(2, 3, 1094)
	visit(30223)
	money := s.count(57)
	if cash {
		event(women, "30223-09")
		event(women, "30223-09")
		login()
		if s.count(57) != money+450 {
			t.Fatal("cash reward", s.count(57))
		}
		check(2, -1, 0)
	} else {
		event(women, "30223-08")
		check(2, 4, 689)
		visit(30157)
		check(2, 5, 693)
		visit(30223)
		login()
		check(2, -1, 113)
		if s.count(57) != money {
			t.Fatal("both rewards")
		}
		send(packet{0x14}.ints(s.itemObject(113), 0))
		login()
		equipped, _, _ := s.attributes()
		if equipped.mDef <= after.mDef {
			t.Fatal("earring", equipped.mDef)
		}
	}
}

func checkPhysical(t *testing.T, s *play, talk func(int32), login func()) {
	t.Helper()
	class := s.selected.ClassID
	id, teacher, power := int32(3), int32(30010), int32(25)
	if class == 44 {
		id, teacher, power = 29, 30570, 29
	}
	talk(teacher)
	if err := s.bypass(packet{}.text(fmt.Sprintf("npc_%d_SkillList", s.target))); err != nil {
		t.Fatal(err)
	}
	if err := s.learn(packet{0x6c}.ints(id, 1, 0)); err != nil {
		t.Fatal(err)
	}
	login()
	if len(s.learned) != 1 || s.learned[0].ID != id {
		t.Fatal("learn physical", id, s.page)
	}
	w := s.learned[0].Attack
	if w.power != power || !w.follow || !w.overHit {
		t.Fatal(w)
	}
	var data *npcData
	for _, v := range s.game.mobiles {
		if v.data.ID == 18342 {
			data = v.data
			break
		}
	}
	if data == nil {
		t.Fatal("gremlin")
	}
	n := &npc{id: 99999, point: position(s.selected), data: data, maxHP: 1, hp: 1, respawn: time.Minute}
	s.visible[n.id] = n
	s.target = n.id
	now := time.Now()
	use := packet{0x2f}.ints(id, 0).bytes(0)
	for i, item := range s.bag() {
		if item.EquippedSlot == 7 {
			s.bag()[i].def.weaponType = "DAGGER"
			if e := s.action(use, now); e != nil || len(s.pending) != 0 {
				t.Fatal("wrong weapon", e)
			}
			s.bag()[i] = item
		}
	}
	s.shots.loaded[1] = 1835
	mp := s.mp
	if e := s.action(use, now); e != nil || len(s.pending) != 1 {
		t.Fatal("cast", e, id, mp, w.cost)
	}
	if e := s.tick(s.ready.Add(-400 * time.Millisecond)); e != nil || n.hp != 1 || s.mp != mp {
		t.Fatal("launch", e)
	}
	if e := s.tick(s.ready); e != nil || n.hp != 0 || s.mp != mp-w.cost || s.shots.loaded[1] != 0 {
		t.Fatal("hit", e, n.hp, mp, s.mp)
	}
	if s.canUsePhysical(s.ready, w) {
		t.Fatal("reuse")
	}
	if s.actor.progress.Load() == nil || s.actor.progress.Load().Xp <= s.selected.Xp {
		t.Fatal("no experience")
	}
}

func TestPhysicalFormula(t *testing.T) {
	if physicalSkillDamage(20, 25, 1, 76, 1, true) != 65 || physicalSkillDamage(20, 25, 1, 76, 1, false) != 45 {
		t.Fatal("soulshot doubles P.Atk only")
	}
	if storyTalk(2, 30223, 0, 9, 2, "").page != "30223-00" || storyTalk(1, 30048, 0, 1, 0, "").page != "30048-01" {
		t.Fatal("quest conditions")
	}
}

func TestOverhitShare(t *testing.T) {
	data := &npcData{Level: 1}
	data.Reward.XP = 200
	data.Reward.SP = 20
	n := &npc{data: data, maxHP: 100}
	a, b := &participant{id: 1}, &participant{id: 2}
	a.here.Store(&presence{level: 1})
	b.here.Store(&presence{level: 1})
	n.damage = map[*participant]int64{a: 40, b: 40}
	for _, tc := range []struct {
		extra int32
		xp    int64
	}{{0, 100}, {10, 110}, {25, 125}, {100, 125}} {
		r, _ := n.splitKill(a, tc.extra)
		if len(r) != 2 || r[0].xp != tc.xp || r[1].xp != 100 || r[0].sp != 10 || r[1].sp != 10 {
			t.Fatal(tc, r)
		}
	}
}

func TestStarterMasteries(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires Living Worlds")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{146, 150, 251, 252, 253, 294} {
		var d skillDefinition
		var base template
		for _, cls := range p.classes {
			for _, v := range cls.training {
				if v.ID == id && v.Level == 1 {
					base = cls.atXP(p.experience.ToLevel[15])
					d = v.Def
				}
			}
		}
		if d.ID == 0 {
			t.Fatal("missing", id)
		}
		base.skills = nil
		old := base
		old.calculate(0, base.pSpeed)
		trained := (&play{life: life{learned: []skillDefinition{d}}}).withTraining(base)
		unarmored := trained
		unarmored.calculate(0, base.pSpeed)
		trained.magicArmor = id == 251
		trained.lightArmor = id == 252
		trained.heavyArmor = id == 253
		trained.night = true
		trained.calculate(0, base.pSpeed)
		switch id {
		case 146:
			if trained.mDef != old.mDef+10 {
				t.Fatal(id, trained.mDef, old.mDef)
			}
		case 150:
			if trained.maxLoad != old.maxLoad*2 {
				t.Fatal(id)
			}
		case 294:
			if trained.accuracy != old.accuracy+3 || unarmored.accuracy != old.accuracy {
				t.Fatal(id)
			}
		default:
			if trained.defence <= old.defence || unarmored.defence != old.defence {
				t.Fatal("armor", id)
			}
			if id == 252 && (trained.mSpeed <= old.mSpeed || trained.pSpeed <= old.pSpeed || trained.mpFactor != 1.2) {
				t.Fatal(id)
			}
		}
	}
}

func TestPhysicalOutOfRange(t *testing.T) {
	c := &character{ObjectID: 1}
	s := play{selected: c, game: &Game{gamePack: gamePack{classes: fixtureRoster()}}, stream: &stream{Conn: &packetSink{}}, mp: 50, life: life{health: 40}}
	n := &npc{point: point{x: 800}}
	s.shots.loaded[1] = 1835
	w := &attackSkill{id: 3, escape: 400, cost: 10}
	if err := s.physicalImpact(time.Now(), impact{launch: true, spell: w}, n); err != nil || len(s.pending) != 0 || s.mp != 50 || s.shots.loaded[1] != 1835 {
		t.Fatal("target escaped", err)
	}
}

func TestLivingWorldsStory(t *testing.T) {
	root := os.Getenv("CT0_REFERENCE")
	if root == "" {
		t.Skip("run scripts/compare-ct0.py with the supplied Java source")
	}
	data, err := os.ReadFile(filepath.Join(root, "story"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 54 {
		t.Fatal("missing reference scenarios", len(lines))
	}
	for _, line := range lines {
		var id, npc, stage, level, race int32
		var event string
		var want storyStep
		if _, e := fmt.Sscan(line, &id, &npc, &stage, &level, &race, &event, &want.page, &want.next, &want.take, &want.give, &want.amount); e != nil {
			t.Fatal(e)
		}
		if event == "-" {
			event = ""
		}
		if got := storyTalk(id, npc, stage, level, race, event); got != want {
			t.Errorf("%s got %+v", line, got)
		}
	}
}
