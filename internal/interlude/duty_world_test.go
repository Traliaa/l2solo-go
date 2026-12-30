package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	q "l2solo/internal/interlude/quest212"
	"l2solo/internal/storage"
)

func TestDutyWorldPostgres(t *testing.T) { dutyWorld(t, nil) }

func dutyWorld(t *testing.T, afterTrust func(*play, func() *play)) {
	root, dir, dsn := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_QUEST212_PAGES"), os.Getenv("TEST_CT0_REWARD_DB")
	if root == "" || dsn == "" || dir == "" {
		t.Skip("requires private CT0 pack, original pages and disposable PostgreSQL")
	}
	// Exercise the original Duty interpreter here. TestCareerWorld covers
	// the same route through the separate profession interpreter.
	t.Setenv("CT0_PROFESSIONS_DIR", "")
	t.Setenv("CT0_QUEST212_DIR", dir)
	t.Setenv("CT0_QUEST212_PAUSED", "")
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	t.Setenv("TEST_QUEST404_DB", dsn)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	if !p.report.DutyQuest {
		t.Fatal("quest missing")
	}
	actors := map[int32]*npc{}
	for _, group := range p.npcs {
		for _, n := range group {
			if n.monster() {
				if _, ok := huntApproach(p.geo, n); !ok {
					continue
				}
			}
			actors[n.data.ID] = n
		}
	}
	ctx, open, db, c := quest404Database(t)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=4 WHERE object_id=$1", c.id, p.experience.ToLevel[35])
	must(err)
	seedTravelOverlap(t, ctx, db, c.id, p)
	roll := 0
	session := func() *play {
		conn := open()
		queries := storage.New(conn)
		rows, e := queries.InterludeCharacters(ctx, c.owner)
		must(e)
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: queries, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0]}
		must(s.loadBags(ctx))
		must(s.process(ctx, packet{3}))
		if s.duty == nil {
			t.Fatal("legacy Duty session unavailable")
		}
		s.duty.draw = func(n int) int {
			if n == 51 || n == 2 && roll > 1 {
				return 0
			}
			return roll
		}
		return s
	}
	s := session()
	defer func() { s.leave() }()
	login := func() { s.leave(); s = session() }
	place := func(s *play, n *npc) {
		t.Helper()
		if n == nil {
			t.Fatal("missing actor")
		}
		pos := n.location()
		if n.monster() {
			var ok bool
			pos, ok = huntApproach(p.geo, n)
			if !ok {
				t.Fatal("unreachable", n.data.ID)
			}
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
		s.actor.here.Store(&presence{pos, s.base().level})
		must(s.syncNPCs())
		if s.visible[n.id] != n {
			t.Fatal("not visible", n.data.ID)
		}
		s.target = 0
		must(s.process(ctx, packet{4}.ints(n.id, pos.x, pos.y, pos.z).bytes(0)))
		if s.target != n.id {
			t.Fatal("target", n.id)
		}
	}
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	visit := func(id int32, pages ...string) {
		t.Helper()
		n := actors[id]
		place(s, n)
		must(s.process(ctx, packet{4}.ints(n.id, n.x, n.y, n.z).bytes(0)))
		click("Script")
		if id == 30116 && hasBypass(s.page, dutyScript+"talk") {
			click(dutyScript + "talk")
		}
		for i, name := range pages {
			full := fmt.Sprintf("%d-%s.htm", id, name)
			if i > 0 {
				click(dutyScript + strings.Replace(full, "30109-04a.htm", "30109-04.htm", 1))
			}
			if s.page == "" || s.page != p.duty.pages[full] {
				t.Fatalf("expected %s at stage %d, got %s", full, s.journal[212], s.duty.page)
			}
		}
	}
	stage := func(v int32) {
		t.Helper()
		if s.journal[212] != v {
			t.Fatalf("want %d got %+v", v, s.duty.state)
		}
	}
	kill := func(id int32) {
		t.Helper()
		n := actors[id]
		place(s, n)
		now := time.Now()
		if n.health(now, 0) == 0 && n.respawn > 0 {
			n.health(now.Add(n.respawn+time.Second), 0)
		}
		if n.health(now, 0) <= 0 {
			t.Fatal("not alive", id)
		}
		must(s.land(n, now, n.maxHP))
		before := s.duty.state
		must(s.dutyTick(now.Add(2499 * time.Millisecond)))
		if s.duty.state != before {
			t.Fatal("early kill")
		}
		must(s.dutyTick(now.Add(2500 * time.Millisecond)))
		must(s.syncNPCs())
		for _, other := range s.visible {
			if other.data.ID == 27119 && other.health(now, 0) > 0 || other.data.ID == 30656 {
				actors[other.data.ID] = other
			}
		}
	}
	// The new areas include a two-slot ring. Exercise both fingers
	// independently on a second disposable character.
	checkDutyRings(t, p)
	visit(30109, "03")
	s.selected.PosX += 251
	click(dutyScript + "30109-04.htm")
	stage(0)
	visit(30109, "03", "04a")
	stage(1)
	if s.count(7562) != 45 {
		t.Fatal("diamonds")
	}
	visit(30653, "01")
	stage(2)
	equip := func() {
		t.Helper()
		v := s.findItem(3027)
		if v == nil {
			t.Fatal("sword")
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
		if s.dutyHand() != 3027 {
			t.Fatal("cannot equip sword")
		}
	}
	equip()
	must(s.process(ctx, packet{0x64}.ints(212)))
	login()
	stage(0)
	if s.dutyHand() == 3027 || s.count(3027) != 0 {
		t.Fatal("abort retained sword")
	}
	visit(30109, "03", "04")
	stage(1)
	if s.count(7562) != 45 {
		t.Fatal("repeated diamonds")
	}
	visit(30653, "01")
	roll = 1
	kill(20190)
	if actors[27119] != nil {
		t.Fatal("wrong roll")
	}
	roll = 0
	kill(20191)
	kill(27119)
	stage(2)
	equip()
	login()
	if s.dutyHand() != 3027 {
		t.Fatal("lost equipped sword")
	}
	kill(20190)
	kill(27119)
	stage(3)
	visit(30653, "03")
	stage(4)
	if s.dutyHand() == 3027 || s.count(2635) != 0 {
		t.Fatal("sword or tear retained")
	}
	visit(30654, "01")
	stage(5)
	for i := 0; i < 9; i++ {
		kill(int32(20200 + i%2))
	}
	login()
	stage(5)
	if s.count(2638) != 9 {
		t.Fatal("report fragments")
	}
	kill(20201)
	stage(6)
	visit(30654, "03")
	stage(7)
	roll = 33
	kill(20144)
	stage(7)
	roll = 32
	kill(20144)
	stage(8)
	if len(s.game.spirits.snapshot(time.Now())) != 1 {
		t.Fatal("missing Talianus")
	}
	visit(30656, "01")
	must(s.syncNPCs())
	if s.visible[actors[30656].id] != nil || s.target != 0 {
		t.Fatal("removed spirit still targeted")
	}
	stage(9)
	if len(s.game.spirits.snapshot(time.Now())) != 0 {
		t.Fatal("spirit not removed")
	}
	visit(30654, "05")
	stage(10)
	visit(30655, "02")
	stage(11)
	for i := 0; i < 19; i++ {
		kill(int32(20577 + i%6))
	}
	login()
	visit(30655, "03")
	stage(11)
	kill(20582)
	visit(30655, "04")
	stage(13)
	if p.dwarves != nil && p.dwarves.pages[45] != nil {
		_, err = db.ExecContext(ctx, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,45,5)", c.id)
		must(err)
		_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,7565,1)", c.id)
		must(err)
		login()
		visitServiceNPC(t, s, 30116)
		click("Script")
		click("Script Q00045_ToTalkingIsland talk")
		click("Script Q00045_ToTalkingIsland 30116-02.htm")
		stage(13)
		if s.journal[45] != 6 || s.count(7565) != 0 || s.count(7566) != 1 {
			t.Fatal("shared Dustin delivery")
		}
	}
	visit(30116, "01")
	click(dutyScript + "30116-05.htm")
	stage(13)
	visit(30116, "01", "02", "03", "04", "05")
	stage(14)
	roll = 0
	kill(20270)
	if s.count(2643) != 0 {
		t.Fatal("failed roll")
	}
	roll = 1
	kill(20270)
	login()
	kill(20270)
	kill(20270)
	stage(15)
	visit(30116, "07")
	stage(16)
	checkTravelOverlap(t, s, 30311)
	visit(30311, "01")
	stage(17)
	visit(30116, "08")
	login()
	stage(18)
	if s.count(2634) != 1 || s.count(2633) != 0 {
		t.Fatal("proof before exchange")
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	// Force an overflow on the last write and check that all earlier writes roll back.
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=2147483647 WHERE object_id=$1", c.id)
	must(err)
	place(s, actors[30109])
	must(s.talk(actors[30109], 0))
	if err = s.process(ctx, packet{0x21}.text("Script")); err == nil {
		t.Fatal("expected reward overflow")
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", c.id, sp)
	must(err)
	login()
	stage(18)
	if s.count(2634) != 1 || s.count(2633) != 0 || s.selected.Xp != xp {
		t.Fatal("partial payout")
	}
	other := session()
	defer other.leave()
	for _, v := range []*play{s, other} {
		place(v, actors[30109])
		must(v.talk(actors[30109], 0))
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, v := range []*play{s, other} {
		go func() { <-start; done <- v.process(ctx, packet{0x21}.text("Script")) }()
	}
	close(start)
	must(<-done)
	must(<-done)
	if (s.page == p.duty.pages["30109-05.htm"]) == (other.page == p.duty.pages["30109-05.htm"]) {
		t.Fatal("expected one winner")
	}
	login()
	stage(-1)
	visit(30109)
	if s.page != p.stories["alreadycompleted"] || s.count(q.MarkOfDuty) != 1 || s.count(2634) != 0 || s.selected.Xp != xp+79832 || s.selected.Sp != sp+3750 {
		t.Fatal("final reward")
	}
	t.Logf("quest 212 complete, mark=%d XP=%d SP=%d", s.count(2633), s.selected.Xp-xp, s.selected.Sp-sp)
	if p.report.PaladinTrials {
		level := func(l int) {
			t.Helper()
			_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[l])
			must(err)
			login()
		}
		talk := func(id int32, pages ...string) {
			t.Helper()
			n := actors[id]
			place(s, n)
			must(s.process(ctx, packet{4}.ints(n.id, n.x, n.y, n.z).bytes(0)))
			click("Script")
			if id == 30327 && hasBypass(s.page, healerChoice) {
				click(healerChoice)
			}
			script := trustScript
			if healerNPC[id] != 0 {
				script = healerScript
			}
			for i, suffix := range pages {
				name := fmt.Sprintf("%d-%s.htm", id, suffix)
				if i > 0 {
					choice := strings.Replace(name, "04a.htm", "04.htm", 1)
					if name == "30657-02.htm" {
						choice = "30657-03.htm"
					}
					if name == "30658-05.htm" {
						choice = "30658-02.htm"
					}
					click(script + choice)
				}
				if s.page == "" || s.page != p.trials[name] {
					t.Fatalf("expected %s got %s, stages %d/%d", name, s.duty.page, s.journal[217], s.journal[226])
				}
			}
		}
		summon := func(id int32) {
			t.Helper()
			for _, n := range s.game.spirits.snapshot(time.Now()) {
				if n.data.ID == id && n.health(time.Now(), 0) > 0 {
					actors[id] = n
					kill(id)
					return
				}
			}
			t.Fatalf("no summon %d", id)
		}
		promote := func() {
			t.Helper()
			n := actors[30109]
			place(s, n)
			must(s.talk(n, 0))
			click("Script ElfHumanFighterChange2")
			click("Script ElfHumanFighterChange2 30109-10.htm")
			click("Script ElfHumanFighterChange2 5")
		}
		level(36)
		talk(30191, "01")
		level(37)
		talk(30191, "03", "04a")
		must(s.abortStory(packet{0}.ints(217)))
		login()
		talk(30191, "03", "04")
		if s.count(7562) != 141 {
			t.Fatal("trust diamonds")
		}
		checkTravelOverlap(t, s, 30154)
		talk(30154, "01", "02", "03")
		roll = 33
		kill(20013)
		if len(s.game.spirits.snapshot(time.Now())) > 0 {
			t.Fatal("bad threshold")
		}
		roll = 32
		kill(20013)
		summon(27121)
		login()
		kill(20036)
		summon(27120)
		talk(30154, "05")
		talk(30358, "01", "02")
		talk(30464, "01")
		for _, id := range []int32{20157, 20082, 20550} {
			for range 9 {
				kill(id)
			}
			if s.journal[217] != 6 {
				t.Fatal("early collection")
			}
			kill(id)
		}
		login()
		talk(30464, "03")
		talk(30358, "03")
		talk(30191, "05")
		talk(30657, "01", "02")
		level(38)
		talk(30657, "01", "03")
		talk(30565, "01", "02")
		talk(30515, "01", "02")
		roll = 50
		kill(20553)
		if s.count(2756) != 0 {
			t.Fatal("parasite")
		}
		roll = 49
		for range 10 {
			kill(20553)
		}
		talk(30515, "04")
		talk(30565, "04")
		talk(30531, "01", "02")
		talk(30621, "01", "02")
		for range 10 {
			kill(20213)
		}
		talk(30621, "04")
		talk(30531, "04")
		talk(30191, "06")
		login()
		xp, sp = s.selected.Xp, s.selected.Sp
		// Race two independent connections holding the same pre-exchange journal.
		rival := session()
		defer rival.leave()
		for _, v := range []*play{s, rival} {
			place(v, actors[30031])
			must(v.talk(actors[30031], 0))
		}
		gate := make(chan struct{})
		for _, v := range []*play{s, rival} {
			go func() { <-gate; done <- v.process(ctx, packet{0x21}.text("Script")) }()
		}
		close(gate)
		must(<-done)
		must(<-done)
		if (s.page == p.trials["30031-01.htm"]) == (rival.page == p.trials["30031-01.htm"]) {
			t.Fatal("expected one Trust reward")
		}
		login()
		if s.count(2734) != 1 || s.selected.Xp != xp+39571 || s.selected.Sp != sp+2500 {
			t.Fatal("trust reward", s.count(2734), s.selected.Xp-xp, s.selected.Sp-sp, s.journal[217])
		}
		if afterTrust != nil {
			afterTrust(s, session)
			return
		}
		level(38)
		talk(30473, "02")
		level(40)
		promote()
		if s.selected.ClassID != 4 || s.count(2633) != 1 || s.count(2734) != 1 {
			t.Fatal("missing healer")
		}
		level(39)
		talk(30473, "03", "04a")
		if s.count(7562) != 245 {
			t.Fatal("healer diamonds")
		}
		talk(30428, "01", "02")
		summon(27134)
		talk(30428, "03")
		talk(30424, "01")
		paid := os.Getenv("TEST_TRIAL_PAID") == "1"
		_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=57", c.id)
		must(err)
		login()
		talk(30658, "01", "05")
		if paid {
			_, err = s.game.q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: c.owner, ObjectID: c.id, TemplateID: 57, Amount: 100000})
			must(err)
			login()
			talk(30658, "01", "02")
			login()
			if s.count(57) != 0 {
				t.Fatal("donation")
			}
			talk(30660, "01", "02", "03")
			talk(30658, "06")
			login()
			talk(30658, "06", "07")
			if s.count(2813) != 1 {
				t.Fatal("statue")
			}
		} else {
			talk(30658, "01", "03")
			login()
			talk(30658, "07")
		}
		talk(30327, "01")
		talk(30674, "01", "02")
		talk(30674, "02a")
		summon(27123)
		talk(30674, "03")
		talk(30661, "01")
		talk(30661, "01")
		count := 0
		for _, n := range s.game.spirits.snapshot(time.Now()) {
			if n.data.ID == 27124 {
				count++
			}
		}
		if count != 3 {
			t.Fatal("duplicate ambush", count)
		}
		summon(27124)
		talk(30661, "02")
		summon(27125)
		login()
		talk(30661, "03")
		summon(27126)
		if s.count(2819) != 0 {
			t.Fatal("wizard gave letter")
		}
		summon(27127)
		talk(30661, "04")
		talk(30662, "03")
		talk(30665, "01", "02")
		talk(30327, "03")
		login()
		xp, sp = s.selected.Xp, s.selected.Sp
		if paid {
			talk(30473, "07", "08", "09")
			xp += 134839
			sp += 50000
		} else {
			talk(30473, "06")
			xp += 118304
			sp += 26250
		}
		click(healerScript + "30473-09.htm")
		login()
		if s.count(2820) != 1 || s.count(2813) != 0 || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatal("healer reward", s.count(2820), s.selected.Xp-xp, s.selected.Sp-sp)
		}
		level(39)
		promote()
		if s.selected.ClassID != 4 {
			t.Fatal("early promotion")
		}
		level(40)
		promote()
		login()
		if s.selected.ClassID != 5 || s.count(2633)+s.count(2734)+s.count(2820) != 0 || s.count(8870) != 15 || s.journal[217] != -1 || s.journal[226] != -1 {
			t.Fatalf("promotion: class %d", s.selected.ClassID)
		}
		t.Logf("Knight -> Paladin verified paid=%t", paid)
	}
}

func checkDutyRings(t *testing.T, p gamePack) {
	t.Helper()
	ctx, _, db, c := quest404Database(t)
	if p.defs[880].mask != 48 || p.defs[880].slot != 4 {
		t.Fatal("ring definition")
	}
	_, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,880,1),($1,880,1)", c.id)
	if err != nil {
		t.Fatal(err)
	}
	queries := storage.New(db)
	rows, err := queries.InterludeCharacters(ctx, c.owner)
	if err != nil {
		t.Fatal(err)
	}
	s := &play{ctx: ctx, user: c.owner, game: &Game{db: db, q: queries, gamePack: p}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0]}
	if err = s.loadBags(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		v := s.findItem(880)
		if v == nil {
			t.Fatal("missing ring")
		}
		if err = s.changeGear(ctx, packet{0x14}.ints(v.ObjectID, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.loadBags(ctx); err != nil {
		t.Fatal(err)
	}
	var slots int
	for _, v := range s.bag() {
		if v.ItemID == 880 && v.EquippedSlot >= 0 {
			slots |= 1 << v.EquippedSlot
		}
	}
	if slots != 48 {
		t.Fatal("ring slots", slots)
	}
}

// A restored elf quest on a human is a synthetic collision. Ordinary
// quest acceptance still enforces the race restriction.
func seedTravelOverlap(t *testing.T, ctx context.Context, db *sql.DB, id int32, p gamePack) {
	t.Helper()
	for _, q := range travelQuests[:2] {
		if p.stories[q.entry()] == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,$2,2)", id, q.id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES($1,$2,1)", id, q.letter); err != nil {
			t.Fatal(err)
		}
	}
}
func checkTravelOverlap(t *testing.T, s *play, npc int32) {
	t.Helper()
	for _, q := range travelQuests[:2] {
		if q.recipient != npc || s.game.stories[q.entry()] == "" {
			continue
		}
		trial := map[int32]int32{30311: 212, 30154: 217}[npc]
		stage := s.journal[trial]
		if stage <= 0 || s.journal[q.id] != 2 {
			t.Fatal("missing shared progress", trial, stage, q.id, s.journal[q.id])
		}
		visitServiceNPC(t, s, npc)
		for _, cmd := range []string{"Script", q.action(npc, "02")} {
			if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
				t.Fatal(err)
			}
		}
		if s.journal[q.id] != 3 || s.count(q.letter) != 0 || s.journal[trial] != stage {
			t.Fatal("shared NPC", npc)
		}
		t.Logf("shared NPC %d, quests %d/%d", npc, q.id, trial)
	}
}
