package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"l2solo/internal/storage"
)

func TestTravelQuestConditions(t *testing.T) {
	for _, q := range travelQuests {
		for _, tc := range []struct{ level, race int32 }{{2, q.race}, {3, 1 - q.race}} {
			expected, accept := "01", "03"
			if q.id == 10 {
				expected, accept = "01a", "02"
			}
			if q.id == 9 {
				expected, accept = "00a", "01"
			}
			if q.id == 7 && tc.level < 3 {
				expected = "01a"
			}
			if step := q.talk(q.start, 0, tc.level, tc.race, q.action(q.start, accept), 0); step.next != 0 || step.page != q.key(q.start, expected) {
				t.Fatal(q.name, tc, step)
			}
		}
		if step := q.talk(q.start, 1, 3, q.race, q.action(q.start, "06"), 0); step.next != 0 {
			t.Fatal("early reward", step)
		}
	}
	q := travelQuests[0]
	if step := q.talk(30311, 2, 3, 0, q.action(30311, "02"), 0); step.next != 0 || step.page != q.key(30311, "03") {
		t.Fatal(step)
	}
}

func TestTravelQuestPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_TRAVEL")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range travelQuests {
		t.Run(q.name, func(t *testing.T) { runTravelQuest(t, p, q) })
	}
}

func runTravelQuest(t *testing.T, p gamePack, q travelQuest) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func(level int32) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[level], map[int32]int32{0: 0, 1: 18, 2: 31, 3: 44, 4: 53}[q.race])
			must(err)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login")
		}
	}
	login(2)
	defer func() { s.leave() }()
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	page := func(key string) {
		t.Helper()
		if s.page == "" || s.page != p.stories[key] {
			t.Fatal("wrong dialog", key, s.page)
		}
	}
	visit := func(id int32, key string) {
		t.Helper()
		visitServiceNPC(t, s, id)
		click("Script")
		page(q.key(id, key))
	}
	total := func(id int32) int32 {
		var sum int32
		for _, it := range s.bag() {
			if it.ItemID == id {
				sum += it.Quantity
			}
		}
		return sum
	}
	scroll, final, offer, claim := int32(giranScroll), q.start, "05", "06"
	low, accept := "01", "03"
	if q.id == 10 {
		low, accept, offer, claim = "01a", "02", "04", "05"
	}
	if q.id == 9 {
		scroll, final, offer, claim, low, accept = 7126, q.recipient, "00", "01", "00a", "01"
	}
	if q.id == 7 {
		low = "01a"
	}
	visit(q.start, low)
	click(q.action(q.start, accept))
	if s.journal[q.id] != 0 {
		t.Fatal("underlevel")
	}
	login(3)
	marks, scrolls := total(travelerMark), total(scroll)
	check := func(stage, letter, reward int32) {
		t.Helper()
		if s.journal[q.id] != stage || total(q.letter) != letter || total(travelerMark) != marks+reward || total(scroll) != scrolls+reward {
			t.Fatalf("stage %d, letters %d, marks %d, scrolls %d", s.journal[q.id], total(q.letter), total(travelerMark), total(scroll))
		}
	}
	if q.id == 9 {
		for attempt := 0; attempt < 2; attempt++ {
			visit(q.start, "00")
			click(q.action(q.start, "01"))
			page(q.key(q.start, "01"))
			login(0)
			check(1, 0, 0)
			visit(q.start, "01a")
			visit(q.sender, "00")
			click(q.action(q.sender, "01"))
			page(q.key(q.sender, "01"))
			login(0)
			check(2, 0, 0)
			visit(q.sender, "01a")
			if attempt == 0 {
				must(s.process(ctx, packet{0x64}.ints(q.id)))
				login(0)
				check(0, 0, 0)
			}
		}
	} else {
		start := func() {
			t.Helper()
			intro, reminder := "02", "04"
			if q.id == 10 {
				intro, reminder = "01", "03"
			}
			visit(q.start, intro)
			click(q.action(q.start, accept))
			page(q.key(q.start, accept))
			login(0)
			check(1, 0, 0)
			visit(q.start, reminder)
			click(q.action(q.start, claim))
			check(1, 0, 0)
			visit(q.sender, "01")
			click(q.action(q.sender, "02"))
			page(q.key(q.sender, "02"))
			click(q.action(q.sender, "02"))
			login(0)
			check(2, 1, 0)
		}
		start()
		must(s.process(ctx, packet{0x64}.ints(q.id)))
		login(0)
		check(0, 0, 0)
		for _, reload := range []bool{false, true} {
			start()
			_, err := db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, q.letter)
			must(err)
			if reload {
				login(0)
			}
			visit(q.recipient, "01")
			cmd := q.action(q.recipient, "02")
			click(cmd)
			if q.id == 6 && reload {
				page(q.key(q.recipient, "03"))
			}
			click(cmd)
			login(0)
			if q.id == 6 {
				check(2, 0, 0)
			} else {
				check(3, 0, 0)
			}
			must(s.process(ctx, packet{0x64}.ints(q.id)))
			login(0)
			check(0, 0, 0)
		}
		start()
		if q.id == 10 {
			visit(q.sender, "02a")
		} else {
			visit(q.sender, "03")
		}
		if q.id == 8 {
			// Simulate an overlapping journal entry only for the dispatch checks.
			s.journal[348] = 5
		}
		visit(q.recipient, "01")
		s.journal[348] = 0
		if q.id == 7 || q.id == 8 || q.id == 10 {
			broken := q.talk(q.recipient, 2, 3, q.race, q.action(q.recipient, "02"), 1)
			broken.take++
			if err := s.advanceStory(q.id, broken); !errors.Is(err, errRefused) {
				t.Fatal("wrong letter", err)
			}
			login(0)
			check(2, 1, 0)
			visit(q.recipient, "01")
		}
		click(q.action(q.recipient, "02"))
		page(q.key(q.recipient, "02"))
		login(0)
		check(3, 0, 0)
		switch q.id {
		case 10:
			visit(q.recipient, "04")
			visit(q.sender, "03")
			click(q.action(q.sender, "04"))
			page(q.key(q.sender, "04"))
			click(q.action(q.sender, "04"))
			login(0)
			check(4, 0, 0)
			visit(q.sender, "04a")
		case 6:
			visit(q.recipient, "03a")
			visit(q.sender, "04")
		case 8:
			visitServiceNPC(t, s, q.recipient)
			s.journal[348] = 5
			if handled, err := s.travelDialog("Script"); handled || err != nil {
				t.Fatal("quest 8 blocked 348", err)
			}
			s.journal[348] = 0
			click("Script")
			page("noquest")
		default:
			visit(q.recipient, "03")
		}
	}
	finish := q.action(final, claim)
	stage := q.lastStage()
	reward := q.talk(final, stage, 3, q.race, finish, 0)
	visit(final, offer)
	owner := s.user
	s.user = "wrong_owner"
	click(finish)
	s.user = owner
	check(stage, 0, 0)
	// Inject a real PostgreSQL refusal on the second reward in the private cluster.
	if os.Getenv("TEST_CT0_TRAVEL_FAILURE") == "1" {
		_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT travel_refuse CHECK (character_id<>%d OR item_id<>%d) NOT VALID", c.id, reward.give))
		must(err)
		failure := s.process(ctx, packet{0x21}.text(finish))
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items DROP CONSTRAINT travel_refuse")
		must(err)
		if failure == nil || !strings.Contains(failure.Error(), "travel_refuse") {
			t.Fatal("expected DB refusal", failure)
		}
	} else {
		broken := reward
		broken.amount = 0
		if err := s.advanceStory(q.id, broken); !errors.Is(err, errRefused) {
			t.Fatal("failed scroll grant", err)
		}
	}
	login(0)
	check(stage, 0, 0)
	stale := &play{game: g, ctx: ctx, user: s.user, selected: s.selected, bags: s.bags}
	stale.journal[q.id] = stage
	visit(final, offer)
	click(finish)
	page(q.key(final, claim))
	click(finish)
	if err := stale.advanceStory(q.id, reward); !errors.Is(err, errRefused) {
		t.Fatal("stale claim", err)
	}
	login(0)
	visitServiceNPC(t, s, q.start)
	click("Script")
	page("alreadycompleted")
	click(finish)
	check(-1, 0, 1)
	// Complete the return journey using the mark earned above.
	id := 45 + q.race
	if p.dwarves == nil || p.dwarves.pages[id] == nil {
		return
	}
	var name string
	for _, d := range dwarfQuests {
		if d.id == id {
			name = d.name
		}
	}
	prefix := "Script " + name + " "
	rewardID := 7554 + q.race
	homePage := func(npc, num int32) {
		t.Helper()
		key := wolfFile(npc, num)
		if s.page == "" || s.page != p.dwarves.pages[id][key] {
			t.Fatalf("return %d expected %s got %.125s", id, key, s.page)
		}
	}
	talk := func(npc, num int32) {
		t.Helper()
		visitServiceNPC(t, s, npc)
		click("Script")
		if hasBypass(s.page, prefix+"talk") {
			click(prefix + "talk")
		}
		homePage(npc, num)
	}
	want := func(stage, held int32) {
		t.Helper()
		if s.journal[id] != stage || total(travelerMark) != 1 || total(rewardID) != 0 {
			t.Fatal(id, s.journal[id], total(travelerMark), total(rewardID))
		}
		for i := int32(7563); i <= 7568; i++ {
			if i == held && total(i) != 1 || i != held && total(i) != 0 {
				t.Fatal(id, i, total(i))
			}
		}
	}
	route := [][4]int32{{30097, 2, 3, 7563}, {30094, 1, 2, 7568}, {30097, 5, 6, 7564}, {30090, 1, 2, 7567}, {30097, 8, 9, 7565}, {30116, 1, 2, 7566}}
	for i, v := range route {
		talk(v[0], v[1])
		cmd := prefix + wolfFile(v[0], v[2])
		if i == 0 {
			click(prefix + "30097-12.htm")
			want(0, 0)
		}
		click(cmd)
		homePage(v[0], v[2])
		click(cmd)
		login(0)
		want(int32(i+1), v[3])
		if i%2 == 0 {
			talk(30097, 4+3*int32(i/2))
		} else {
			talk(v[0], 3)
		}
		if i == 0 {
			must(s.process(ctx, packet{0x64}.ints(id)))
			login(0)
			want(0, 0)
			talk(30097, 2)
			click(cmd)
			want(1, 7563)
		}
	}
	talk(30097, 11)
	claimHome := prefix + "30097-12.htm"
	if os.Getenv("TEST_CT0_TRAVEL_FAILURE") == "1" {
		_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT return_fail CHECK(character_id<>%d OR item_id<>%d) NOT VALID", c.id, rewardID))
		must(err)
		refusal := s.process(ctx, packet{0x21}.text(claimHome))
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items DROP CONSTRAINT return_fail")
		must(err)
		if refusal == nil {
			t.Fatal("missing DB refusal")
		}
		login(0)
		want(6, 7566)
	}
	talk(30097, 11)
	click(claimHome)
	homePage(30097, 12)
	click(claimHome)
	s.journal[id] = 6
	if err := s.runDwarf(&dwarfStep{q: id, n: 30097, action: "30097-12.htm"}); !errors.Is(err, errRefused) {
		t.Fatal(id, err)
	}
	login(0)
	if s.journal[id] != -1 || total(travelerMark) != 0 || total(7566) != 0 || total(rewardID) != 1 {
		t.Fatal("wrong return reward", id)
	}
	visitServiceNPC(t, s, 30097)
	click("Script")
	page("alreadycompleted")
}

func TestTravelQuestMissingSpawn(t *testing.T) {
	for _, q := range travelQuests {
		dir := t.TempDir()
		p := gamePack{stories: stories{}}
		if err := p.loadTravelQuests("", dir); err != nil || len(p.stories) > 0 {
			t.Fatal("legacy pack", err)
		}
		folder := filepath.Join(dir, q.name)
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		p.npcs = cells{}
		for _, id := range []int32{q.start, q.sender} {
			d := &npcData{ID: id, pages: map[int]string{0: `<a action="bypass Script">`}}
			p.npcs[point{}] = append(p.npcs[point{}], &npc{data: d})
		}
		if err := p.loadTravelQuests("", dir); err == nil || !strings.Contains(err.Error(), fmt.Sprint(q.recipient)) || p.stories[q.entry()] != "" {
			t.Fatal(q.name, err)
		}
	}
}

func TestHomeQuestGates(t *testing.T) {
	for id := int32(45); id <= 49; id++ {
		for _, tc := range []struct {
			race, level, mark int32
			page              string
		}{
			{(id - 44) % 5, 3, 1, "30097-01a.htm"},
			{id - 45, 2, 1, "30097-01a.htm"},
			{id - 45, 3, 0, "30097-01.htm"},
		} {
			x := dwarfStep{q: id, n: 30097, race: tc.race, level: tc.level, items: map[int32]int32{travelerMark: tc.mark}, delta: map[int32]int32{}, action: "30097-03.htm"}
			x.resolve()
			if x.stage != 0 || x.page != tc.page || len(x.delta) != 0 {
				t.Fatal(id, tc, x)
			}
		}
		x := dwarfStep{q: id, n: 30094, stage: 1, action: "30094-02.htm", delta: map[int32]int32{}}
		x.resolve()
		if x.stage != 2 || x.delta[7568] != 1 || x.delta[7563] != 0 {
			t.Fatal("missing order", id)
		}
	}
}
