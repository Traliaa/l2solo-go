package interlude

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFluidRules(t *testing.T) {
	if len(fluidDrops) != 243 || fluidDrops[21263] != (fluidRule{0, 650}) || fluidDrops[21071] != (fluidRule{12, 400}) {
		t.Fatal("CT0 drop table")
	}
	for id, r := range fluidDrops {
		if r.amount(r.chance) != r.base+1 || r.amount(r.chance+1) != r.base {
			t.Fatal(id)
		}
	}
}

func TestFluidWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_426")
	if root == "" {
		t.Skip("requires private pack and fishing pages")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(root, "")
	if err != nil || !p.report.QuestForFishingShot {
		t.Fatal("quest 426", err)
	}
	if p.fishing.shots.offers(31616) || !p.fishing.shots.offers(31562) {
		t.Fatal("quest giver list")
	}
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var s *play
	login := func() {
		if s != nil {
			s.leave()
		}
		s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		t.Cleanup(s.leave)
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	click := func(cmd string) { must(s.process(ctx, packet{0x21}.text(cmd))) }
	talk := func(name string) *npc {
		t.Helper()
		n := visitQuestNPC(t, s, 31562)
		click("Script")
		if s.page != strings.ReplaceAll(p.fishing.shots.pages[name], "%objectId%", fmt.Sprint(n.id)) {
			t.Fatal(name, s.page)
		}
		return n
	}
	choose := func(entry, amount int32) { must(s.process(ctx, packet{0xa7}.ints(426, entry, amount))) }
	login()
	talk("01.htm")
	click(shotScript + "03.htm")
	click(shotScript + "03.htm")
	talk("04.htm")
	click(shotScript + "06.htm")
	click(shotScript + "09.htm")
	if s.page != p.fishing.shots.pages["09.htm"] {
		t.Fatal("region")
	}
	var target int32
	seen := map[int32]bool{}
	for _, mob := range p.mobiles {
		id := mob.data.ID
		if r, ok := fluidDrops[id]; ok {
			seen[id] = true
			if r.base == 0 && (target == 0 || id < target) {
				target = id
			}
		}
	}
	t.Log("loaded targets", len(seen), "testing", target)
	kill := func(roll int) {
		mob := visitQuestNPC(t, s, target)
		s.pathDraw = func(int) int { return roll }
		must(s.land(mob, time.Now(), mob.maxHP))
		mob.health(time.Now().Add(time.Hour), 0)
	}
	kill(999)
	if s.count(sweetFluid) != 0 {
		t.Fatal("miss")
	}
	for range 7 {
		kill(0)
	}
	login()
	if s.journal[426] != 1 || s.count(sweetFluid) != 7 {
		t.Fatal("relogin", s.journal[426], s.count(sweetFluid))
	}
	n := talk("05.htm")
	choose(1, 1)
	if s.count(sweetFluid) != 7 {
		t.Fatal("no list")
	}
	click(fmt.Sprintf("npc_%d_multisell 426", n.id))
	choose(1, 8)
	for i, count := range []int32{66, 40, 28, 8, 5, 4} {
		choose(int32(i+1), 1)
		if s.count(6535+int32(i)) != count {
			t.Fatal("exchange", i, s.count(sweetFluid), s.shotVendor)
		}
	}
	choose(1, 1)
	choose(1, 1)
	login()
	if s.count(6535) != 132 || s.count(sweetFluid) != 0 || s.journal[426] != 1 {
		t.Fatal("replay")
	}
	kill(0)
	talk("05.htm")
	click(shotScript + "08.htm")
	login()
	if s.journal[426] != 0 || s.count(sweetFluid) != 0 || s.count(6535) != 132 {
		t.Fatal("quit")
	}
	talk("01.htm")
	click(shotScript + "03.htm")
	kill(0)
	must(s.process(ctx, packet{0x64}.ints(426)))
	if s.journal[426] != 0 || s.count(sweetFluid) != 0 {
		t.Fatal("cancel")
	}
}
