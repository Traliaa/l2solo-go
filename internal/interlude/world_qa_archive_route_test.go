package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func TestOrdinaryTrialOfDutyCT0(t *testing.T) {
	dir := os.Getenv("LW_TRIAL_FIXTURES")
	if dir == "" {
		t.Skip("requires compiled CT0 Q212 and its pages")
	}
	checkTransferCT0WithFollowup(t, 402, func(s *play, root string) {
		if s.qaPilot || s.selected.ClassID != 4 || s.base().level != 20 {
			t.Fatal("expected ordinary Knight after Q402")
		}
		runDutyArchive(t, s, root, dir)
	})
}

// A delayed kill and the next NPC visit can both commit in one pulse.
// Observe the journal emitted by notifyCareer after each commit.
type dutyJournalSink struct {
	packetSink
	observe func()
}

func (d *dutyJournalSink) Write(frame []byte) (int, error) {
	if len(frame) > 2 && frame[2] == 0x80 {
		d.observe()
	}
	return len(frame), nil
}

func runDutyArchive(t *testing.T, s *play, root, dir string) {
	t.Helper()
	g := s.game
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	load := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		must(err)
		return b
	}
	data := filepath.Join(root, "data")
	rows := map[int32]*npcData{}
	for _, lo := range []int{20000, 20100, 20200, 20500, 27100, 30100, 30300, 30600} {
		batch, err := readXMLNPCBatch(filepath.Join(data, "stats/npcs", fmt.Sprintf("%d-%d.xml", lo, lo+99)))
		must(err)
		for _, n := range batch {
			rows[n.ID] = n
		}
	}
	// Preserve CT0 XP/SP, level and identity. As in fightForTransfer, these
	// nearby opponents have simplified combat stats and no unrelated drops.
	s.visible = map[int32]*npc{}
	mob := func(id int32) *npc {
		t.Helper()
		d := rows[id]
		if d == nil || d.Type != "Monster" {
			t.Fatal("missing opponent", id)
		}
		n := lessonMob(s, 810000+id, 0, 24)
		n.data.ID, n.data.Level, n.data.Reward = d.ID, d.Level, d.Reward
		n.hp, n.maxHP, n.respawn = 3, 3, 10*time.Second
		return n
	}
	now := time.Now()
	for _, tc := range []struct{ id, level int32 }{{20500, 29}, {20087, 35}} {
		n := mob(tc.id)
		g.npcs = cells{cellID(n.point): {n}}
		g.mobiles = []*npc{n}
		for i := 0; s.base().level < tc.level && i < 7000; i++ {
			now = now.Add(15 * time.Second)
			n.health(now, 0)
			must(s.engageMob(n, now))
			must(s.tick(now.Add(time.Second)))
		}
		must(s.action(packet{0x37}.short(0), now.Add(2*time.Second)))
		must(s.tick(now.Add(4 * time.Second)))
		if s.base().level != tc.level {
			t.Fatal("training", tc.id, s.base().level, s.selected.Xp, s.health)
		}
		t.Log("earned", tc.level, s.selected.Xp, s.selected.Sp)
	}
	var doc templateXML
	must(readDataXML(filepath.Join(data, "stats/players/templates/2ndClass/Paladin.xml"), &doc))
	paladin, err := doc.build(template{class: 5, race: s.base().race}, g.experience.Max)
	must(err)
	paladin.curve, paladin.mods = g.experience, g.mods
	g.classes[5] = paladin
	q, err := pr.ReadRules(load(filepath.Join(dir, "212.json")))
	must(err)
	if q.Script != "Q00212_TrialOfDuty" {
		t.Fatal(q.Script)
	}
	pages := map[string]string{}
	paths, err := filepath.Glob(filepath.Join(dir, "212/*.htm"))
	must(err)
	for _, path := range paths {
		pages[filepath.Base(path)] = string(load(path))
	}
	for _, id := range append([]int{2633, 7562}, q.RegisterQuestItems...) {
		d, err := g.readItem(root, int32(id))
		must(err)
		g.defs[int32(id)] = d
	}
	g.careers = &careerPack{
		dir:     dir,
		rules:   map[int]*pr.Rules{212: &q},
		scripts: map[int]string{212: q.Script},
		pages:   map[string]map[string]string{q.Script: pages},
		summons: map[int]*npcData{27119: rows[27119], 30656: rows[30656]},
	}
	if rows[27119] == nil || rows[30656] == nil {
		t.Fatal("missing spirits")
	}
	rows[27119].Stats.HP.Value = 3
	rows[30656].pages = map[int]string{0: string(load(filepath.Join(data, "html/default/30656.htm")))}
	g.npcs = cells{}
	g.mobiles = nil
	at := position(s.selected)
	for id, page := range map[int32]string{
		30109: "html/villagemaster/30109.htm",
		30653: "html/default/30653.htm",
		30654: "html/default/30654.htm",
		30655: "html/default/30655.htm",
		30116: "scripts/ai/others/HealerTrainer/30116.html",
		30311: "html/default/30311.htm",
	} {
		d := rows[id]
		if d == nil {
			t.Fatal("missing NPC", id)
		}
		d.pages = map[int]string{0: string(load(filepath.Join(data, page)))}
		n := &npc{id: 70000 + id, data: d, point: at}
		g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
	}
	s.visible = map[int32]*npc{}
	for _, id := range []int32{20190, 20200, 20144, 20577, 20270} {
		n := mob(id)
		g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
		g.mobiles = append(g.mobiles, n)
	}
	m := &courseMap{racial: true, populationSecond: true}
	m.index(g)
	login := func() {
		t.Helper()
		s.leave()
		s = &play{game: g, ctx: t.Context(), user: s.user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(s.ctx))
		must(s.process(s.ctx, packet{13}.ints(0)))
		must(s.process(s.ctx, packet{3}))
		s.publishPeer()
	}
	login()
	defer func() { s.leave() }()
	if s.base().level != 35 || s.career == nil || s.journal[212] != 0 || s.count(7562) != 0 {
		t.Fatal("initial trial state", s.base().level, s.career != nil, s.journal[212], s.count(7562))
	}
	p := huntingParty{members: []*play{s}, campus: m, home: position(s.selected)}
	now = time.Now()
	step := s.careerStep(m)
	if step.npc != 30109 || step.trial != 212 {
		t.Fatal("entry", step.npc, step.trial)
	}
	herod := false
	var last int32
	observer := &dutyJournalSink{}
	s.stream.Conn = observer
	var xp int64
	var sp int32
	observer.observe = func() {
		stage := s.journal[212]
		if last == stage {
			return
		}
		if stage != last+1 && !(last == 18 && stage == -1) || s.count(7562) != 45 {
			t.Fatal("unexpected stage or duplicate diamonds", last, stage, s.count(7562))
		}
		last = stage
		t.Log("stage", stage, "target", s.target, "hand", s.dutyHand())
		switch stage {
		case 3:
			if !herod || s.dutyHand() != 3027 || s.count(2635) != 1 {
				t.Fatal("Herod without Old Knight Sword or tear")
			}
		case 4:
			if s.count(2635) != 0 || s.count(3027) != 0 || s.dutyHand() == 3027 {
				t.Fatal("Aron did not collect both items")
			}
		case 6:
			if s.count(2638) != 0 || s.count(2639) != 1 {
				t.Fatal("incomplete report")
			}
		case 9:
			if s.pageSource == nil || s.pageSource.data.ID != 30656 || s.count(2637) != 1 {
				t.Fatal("missing Talianus exchange")
			}
		case 12:
			if s.count(2641) != 20 {
				t.Fatal("missing Militas articles")
			}
		case 15:
			if s.count(2643) != 1 || s.count(2644) != 1 || s.count(2645) != 1 {
				t.Fatal("missing remains")
			}
		case 18:
			xp, sp = s.selected.Xp, s.selected.Sp
		case -1:
			if s.selected.Xp != xp+79832 || s.selected.Sp != sp+3750 {
				t.Fatal("wrong trial rewards", s.selected.Xp-xp, s.selected.Sp-sp)
			}
		}
	}
	rejoined := false
	for i := 0; i < 6000 && s.journal[212] >= 0; i++ {
		now = now.Add(time.Second)
		old := s.journal[212]
		if e := p.pulse(now); e != nil {
			t.Fatal("trial", i, old, s.target, e)
		}
		for _, credit := range s.trialKills {
			if credit.quest == 212 && credit.mob == 27119 && s.dutyHand() == 3027 {
				herod = true
			}
		}
		if old == 7 && s.journal[212] == 8 {
			// A temporary spirit belongs to the old session. The normal
			// planner must reacquire it from another Hangman Tree.
			login()
			rejoined = true
			s.stream.Conn = observer
			p = huntingParty{members: []*play{s}, campus: m, home: position(s.selected)}
			step := s.careerStep(m)
			if s.journal[212] != 8 || s.count(2639) != 1 || s.count(2636) != 1 || len(step.mobs) != 1 || step.mobs[0] != 20144 {
				t.Fatal("lost trial after reconnect", s.journal[212], step.npc, step.mobs)
			}
		}
	}
	if !rejoined || last != -1 || s.journal[212] != -1 || s.count(2633) != 1 || s.count(7562) != 45 {
		step := s.careerStep(m)
		t.Fatal("incomplete", s.journal[212], s.count(2633), s.count(7562), step.npc, step.commands, step.mobs, s.page)
	}
	xp, sp = s.selected.Xp, s.selected.Sp
	login()
	if s.journal[212] != -1 || s.count(2633) != 1 || s.count(7562) != 45 || s.selected.ClassID != 4 || s.selected.Xp != xp || s.selected.Sp != sp || s.careerStep(m).trial == 212 {
		t.Fatal("trial not persisted")
	}
}
