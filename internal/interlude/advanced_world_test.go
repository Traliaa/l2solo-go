package interlude

import (
	"fmt"
	"l2solo/internal/storage"
	"os"
	"strings"
	"testing"
	"time"
)

func advancedTalk(t *testing.T, s *play, id int32, path string) {
	t.Helper()
	advancedVisit(t, s, id)
	q := advancedQuest(id)
	pages := s.game.advanced.pages
	script := witchName
	if trustNPC[id] != 0 {
		q = 217
		script = "Q00217_TestimonyOfTrust"
		pages = s.game.trials
	}
	if q == 214 {
		script = scholarName
	}
	for i, suffix := range strings.Fields(path) {
		name := fmt.Sprintf("%d-%s.htm", id, suffix)
		cmd := "Script"
		if i > 0 {
			choice := strings.Replace(name, "a.htm", ".htm", 1)
			if name == "30657-02.htm" {
				choice = "30657-03.htm"
			}
			if name == "30461-10.htm" {
				choice = "30461-09.htm"
			}
			cmd += " " + script + " " + choice
		}
		if !hasBypass(s.page, cmd) {
			t.Fatalf("missing link %s at %d stage %d", cmd, id, s.journal[q])
		}
		if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
			t.Fatal(name, err)
		}
		if s.page == "" || s.page != pages[name] {
			t.Fatalf("expected %s at stage %d", name, s.journal[q])
		}
	}
}

func advancedStrike(t *testing.T, s *play, id int32, lethal bool) {
	t.Helper()
	now := time.Now()
	var mob *npc
	var approach point
	try := func(n *npc) {
		if mob != nil || n.data.ID != id {
			return
		}
		if n.health(now, 0) == 0 && n.respawn > 0 {
			n.health(now.Add(n.respawn+time.Second), 0)
		}
		if n.health(now, 0) <= 0 {
			return
		}
		if a, ok := huntApproach(s.game.geo, n); ok {
			mob, approach = n, a
		}
	}
	if id == 27101 && s.journal[229] == 9 {
		// The Orim instance can still be visible for one second. The sword
		// must strike Evert's actual summon, independent of map traversal order.
		w := &s.game.spirits
		w.mu.Lock()
		target := w.evert
		w.mu.Unlock()
		if target == nil {
			t.Fatal("missing Evert summon")
		}
		try(target)
	} else if id == 27101 || trialSummon(id) {
		for _, n := range s.game.spirits.snapshot(now) {
			try(n)
		}
	} else {
		for _, cell := range s.game.npcs {
			for _, n := range cell {
				try(n)
			}
		}
	}
	if mob == nil {
		t.Fatal("no reachable monster", id)
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = approach.x, approach.y, approach.z
	s.actor.here.Store(&presence{approach, s.base().level})
	if err := s.syncNPCs(); err != nil {
		t.Fatal(err)
	}
	if s.visible[mob.id] != mob {
		t.Fatal("out of view", id)
	}
	damage := int32(1)
	if lethal {
		damage = mob.maxHP
	}
	if err := s.land(mob, now, damage); err != nil {
		t.Fatal("land", id, err)
	}
	pending := len(s.duty.advanced)
	if err := s.dutyTick(now.Add(2499 * time.Millisecond)); err != nil || len(s.duty.advanced) != pending {
		t.Fatal("early kill credit", id, err)
	}
	if err := s.dutyTick(now.Add(2500 * time.Millisecond)); err != nil {
		t.Fatal("drop", id, err)
	}
}

func TestScholarWorld(t *testing.T)     { scholarWorld(t, false) }
func TestNecromancerWorld(t *testing.T) { scholarWorld(t, true) }
func scholarWorld(t *testing.T, necro bool) {
	if os.Getenv("TEST_DARK_AVENGER") != "1" {
		t.Skip("requires private CT0 pack and temporary database")
	}
	t.Setenv("CT0_ADVANCED_DIR", os.Getenv("TEST_ADVANCED_DIR"))
	t.Setenv("CT0_QUEST212_DIR", os.Getenv("TEST_QUEST212_PAGES"))
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	must(err)
	ctx, open, db, c := quest404Database(t)
	var s *play
	defer func() {
		if s != nil {
			s.leave()
		}
	}()
	pos := p.classes[10].points[0]
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=11,pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, pos.x, pos.y, pos.z)
	must(err)
	session := func() *play {
		conn := open()
		q := storage.New(conn)

		v := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}}
		must(v.list(ctx))
		if len(v.chars) != 1 || v.chars[0].ObjectID != c.id {
			t.Fatal("wrong character")
		}
		must(v.process(ctx, packet{13}.ints(0)))
		must(v.process(ctx, packet{3}))
		v.duty.draw = func(int) int { return 0 }
		return v
	}
	login := func(level int) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
			must(err)
		}
		s = session()
	}
	talk := func(id int32, path string) { t.Helper(); advancedTalk(t, s, id, path) }
	kill := func(id int32, n int) {
		t.Helper()
		for range n {
			advancedStrike(t, s, id, true)
		}
	}
	login(34)
	talk(30461, "02")
	login(35)
	talk(30461, "03 04a")
	must(s.process(ctx, packet{0x64}.ints(214)))
	login(0)
	if s.count(2675) != 0 || s.journal[214] != 0 {
		t.Fatal("scholar abort")
	}
	talk(30461, "03 04")
	talk(30070, "01 02")
	talk(30608, "01 02")
	talk(30071, "01")
	talk(30608, "04")
	talk(30609, "01 02 03 05")
	talk(30608, "06 07 08")
	talk(30609, "07 08 09")
	talk(30608, "10")
	talk(30071, "03 04")
	talk(30608, "12")
	kill(20580, 4)
	talk(30608, "12")
	login(0)
	kill(20580, 1)
	talk(30608, "13 14")
	talk(30070, "04")
	talk(30461, "06")
	talk(30115, "01 02 03")
	kill(20235, 2)
	kill(20269, 5)
	kill(20068, 5)
	talk(30115, "05")
	login(35)
	talk(30461, "08 10")
	talk(30461, "11")
	login(36)
	talk(30461, "12")
	talk(30610, "01 02 06 08 09 10")
	talk(30111, "01 02 03 04 05")
	talk(30609, "12 13 14")
	talk(30111, "07 08 09")
	talk(30230, "01 02")
	talk(30316, "01 02")
	talk(30611, "01 02 03 04")
	talk(30458, "01")
	talk(30612, "01")
	talk(30103, "01 02 03 04")
	talk(30608, "18")
	talk(30103, "06")
	kill(20554, 1)
	talk(30612, "02 03 04")
	kill(20201, 10)
	kill(20158, 12)
	kill(20552, 5)
	kill(20567, 5)
	talk(30612, "06 07")
	talk(30610, "12 13 14")
	login(0)
	xp, sp := s.selected.Xp, s.selected.Sp
	talk(30461, "14")
	login(0)
	visitQuestNPC(t, s, 30461)
	must(s.process(ctx, packet{0x21}.text("Script")))
	login(0)
	if s.count(2674) != 1 || s.journal[214] != -1 || s.selected.Xp != xp+80265 || s.selected.Sp != sp+30000 || s.count(7562) != 168 {
		t.Fatal("scholar reward")
	}
	if !necro {
		return
	}
	if p.advanced.wizardPages == nil {
		t.Fatal("missing ElfHumanWizardChange2")
	}
	prepare := func(player *play) {
		t.Helper()
		advancedVisit(t, player, 30115)
		for _, cmd := range []string{"Script ElfHumanWizardChange2", "Script ElfHumanWizardChange2 30115-06.htm"} {
			if !hasBypass(player.page, cmd) {
				t.Fatal("missing wizard action", cmd)
			}
			must(player.process(ctx, packet{0x21}.text(cmd)))
		}
		if !hasBypass(player.page, "Script ElfHumanWizardChange2 13") {
			t.Fatal("no transfer action")
		}
	}
	confirm := func(player *play) error {
		return player.process(ctx, packet{0x21}.text("Script ElfHumanWizardChange2 13"))
	}
	change := func(want int) {
		t.Helper()
		prepare(s)
		must(confirm(s))
		if s.page == "" || s.page != p.advanced.wizardPages[fmt.Sprintf("30115-%02d.htm", want)] {
			t.Fatal("promotion page", want, s.selected.ClassID)
		}
	}
	change(27)
	talk(30191, "01")
	login(37)
	talk(30191, "03 04a")
	talk(30154, "01 02 03")
	kill(20013, 1)
	kill(27121, 1)
	login(0)
	kill(20036, 1)
	kill(27120, 1)
	talk(30154, "05")
	talk(30358, "01 02")
	talk(30464, "01")
	for _, id := range []int32{20157, 20082, 20550} {
		kill(id, 10)
	}
	login(0)
	talk(30464, "03")
	talk(30358, "03")
	talk(30191, "05")
	talk(30657, "01 02")
	login(38)
	talk(30657, "01 03")
	talk(30565, "01 02")
	talk(30515, "01 02")
	kill(20553, 10)
	talk(30515, "04")
	talk(30565, "04")
	talk(30531, "01 02")
	talk(30621, "01 02")
	kill(20213, 10)
	talk(30621, "04")
	talk(30531, "04")
	talk(30191, "06")
	login(0)
	xp, sp = s.selected.Xp, s.selected.Sp
	talk(30031, "01")
	login(0)
	if s.count(2734) != 1 || s.journal[217] != -1 || s.selected.Xp != xp+39571 || s.selected.Sp != sp+2500 || s.count(7562) != 168+96 {
		t.Fatal("trust reward")
	}
	login(40)
	change(29)
	if s.selected.ClassID != 11 || s.count(2674) != 1 || s.count(2734) != 1 || s.count(8870) != 0 {
		t.Fatal("promotion without witchcraft")
	}
	login(39)
	s = completeWitchcraft(t, s, session)
	if s.count(7562) != 168+96+122 {
		t.Fatal("diamond total")
	}
	change(26)
	login(40)
	if s.selected.ClassID != 11 || s.count(2674) != 1 || s.count(2734) != 1 || s.count(3307) != 1 {
		t.Fatal("early change")
	}
	advancedVisit(t, s, 30115)
	must(s.process(ctx, packet{0x21}.text("Script ElfHumanWizardChange2 13")))
	if s.selected.ClassID != 11 {
		t.Fatal("skipped menu")
	}
	rival := session()
	defer rival.leave()
	prepare(s)
	prepare(rival)
	results := make(chan error, 2)
	gate := make(chan struct{})
	for _, player := range []*play{s, rival} {
		go func() { <-gate; results <- confirm(player) }()
	}
	close(gate)
	first, second := <-results, <-results
	must(first)
	must(second)
	wins := 0
	for _, player := range []*play{s, rival} {
		if player.page == p.advanced.wizardPages["30115-28.htm"] {
			wins++
			if player.base().class != 13 || player.count(8870) != 15 || player.actor.profession != 13 {
				t.Fatal("wrong live promotion")
			}
		}
	}
	if wins != 1 {
		t.Fatal("promotion winners", wins)
	}
	login(0)
	change(21)
	login(0)
	if s.selected.ClassID != 13 || s.base().class != 13 || s.count(2674)+s.count(2734)+s.count(3307) != 0 || s.count(8870) != 15 || s.journal[214] != -1 || s.journal[217] != -1 || s.journal[229] != -1 {
		t.Fatal("Necromancer after relog", s.selected.ClassID, s.count(8870))
	}

}

func advancedVisit(t *testing.T, s *play, id int32) {
	t.Helper()
	for _, cell := range s.game.npcs {
		for _, n := range cell {
			if n.data.ID != id {
				continue
			}
			// The server checks distance for NPC conversations. Reserve line-of-sight and movement checks for attacks.
			for x := int32(-240); x <= 240; x += 16 {
				for y := int32(-240); y <= 240; y += 16 {
					a := point{n.x + x, n.y + y, n.z}
					h, ok := s.game.geo.nearest(a)
					if !ok || h.mask == 0 {
						continue
					}
					a.z = h.z
					if distance3(a, n.point) > 250 {
						continue
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
					s.actor.here.Store(&presence{a, s.base().level})
					if err := s.syncNPCs(); err != nil {
						t.Fatal(err)
					}
					s.target = 0
					for range 2 {
						if err := s.process(s.ctx, packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)); err != nil {
							t.Fatal(id, err)
						}
					}
					if s.pageSource != n {
						t.Fatal("menu", id)
					}
					return
				}
			}
			t.Log("unreachable", id, n.point)
		}
	}
	t.Fatal("no approach", id)
}
