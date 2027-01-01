package interlude

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestOrdinaryKnightLessonCT0(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "0")
	checkTransferCT0WithFollowup(t, 402, func(s *play, root string) {
		testOrdinaryKnightLesson(t, s, root)
	})
}

// Load just Drain Health through both level-24 ranks. No changes to the
// character, its learned ranks or its balances are made by this fixture.
func knightLessonNPCs(t *testing.T, s *play, root string) (*npc, *npc) {
	t.Helper()
	g := s.game
	dir := filepath.Join(root, "data")
	read := func(name string, v any) {
		t.Helper()
		if err := readDataXML(filepath.Join(dir, name), v); err != nil {
			t.Fatal(err)
		}
	}
	var tree struct {
		Trees []struct {
			Class  int32        `xml:"classId,attr"`
			Skills []skillLearn `xml:"skill"`
		} `xml:"skillTree"`
	}
	read("stats/players/skillTrees/1stClass/HumanKnight.xml", &tree)
	if len(tree.Trees) != 1 || tree.Trees[0].Class != 4 {
		t.Fatal("Knight tree")
	}
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	read("stats/skills/00000-00099.xml", &batch)
	knight := g.classes[4]
	for _, v := range tree.Trees[0].Skills {
		if v.ID != 70 || v.Level > 4 {
			continue
		}
		for _, d := range batch.Skills {
			if d.ID != v.ID {
				continue
			}
			d.DisplayID, d.DisplayLevel = v.ID, v.Level
			a, err := d.resolveAttack(v.Level)
			if err != nil {
				t.Fatal(err)
			}
			d.Attack = a
			if err = d.resolve(); err != nil {
				t.Fatal(err)
			}
			v.Def = d
			break
		}
		if !firstCombatSkill(4, v.ID, v.Level) || !qaKnightSpell(4, v) || v.Def.Attack == nil || v.Def.Attack.drain <= 0 || !v.NPC || v.Auto || v.Level <= 2 && (v.Required != 20 || v.Cost != 2300) || v.Level >= 3 && (v.Required != 24 || v.Cost != 5000) {
			t.Fatal("invalid rank", v.Level)
		}
		knight.training = append(knight.training, v)
	}
	if len(knight.training) != 4 {
		t.Fatal("missing Drain ranks")
	}
	g.classes[4] = knight
	var trainers struct {
		Rows []struct {
			ID      int32   `xml:"id,attr"`
			Classes []int32 `xml:"classId"`
		} `xml:"npc"`
	}
	read("SkillLearn.xml", &trainers)
	g.teachers = map[int32][]int32{}
	for _, v := range trainers.Rows {
		if v.ID == 30691 && slices.Contains(v.Classes, 4) {
			g.teachers[v.ID] = v.Classes
		}
	}
	if len(g.teachers) == 0 {
		t.Fatal("Knight trainer")
	}
	var shop storeList
	read("buylists/3167000.xml", &shop)
	g.shops = map[int32]storeList{3167000: shop}
	for _, id := range []int32{57, 1097} {
		d, e := g.readItem(root, id)
		if e != nil {
			t.Fatal(e)
		}
		g.defs[id] = d
	}
	place := func(id int32, folder string) *npc {
		lo := id / 100 * 100
		rows, err := readXMLNPCBatch(filepath.Join(dir, fmt.Sprintf("stats/npcs/%d-%d.xml", lo, lo+99)))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			if d.ID != id {
				continue
			}
			raw, e := os.ReadFile(filepath.Join(dir, "html", folder, fmt.Sprintf("%d.htm", id)))
			if e != nil {
				t.Fatal(e)
			}
			d.pages = map[int]string{0: string(raw)}
			n := &npc{id: 70000 + id, data: d, point: position(s.selected)}
			g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
			s.visible[n.id] = n
			return n
		}
		t.Fatal("missing NPC", id)
		return nil
	}
	master, seller := place(30691, "trainer"), place(31670, "merchant")
	g.tax = map[int32]int32{seller.id: 10}
	return master, seller
}

// As in TestSupplyKnight, keep simplified HP and the entire CT0 loot table.
func earnKnightBook(t *testing.T, s *play, root string, now time.Time) time.Time {
	t.Helper()
	g := s.game
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/20000-20099.xml"))
	if err != nil {
		t.Fatal(err)
	}
	mob := lessonMob(s, 810779, 0, 20)
	for _, v := range rows {
		if v.ID == 20048 && len(v.Groups) > 0 {
			mob.data.ID, mob.data.Level, mob.data.Reward = v.ID, v.Level, v.Reward
			mob.data.Groups = v.Groups
			for _, group := range v.Groups {
				for _, item := range group.Items {
					d, e := g.readItem(root, item.ID)
					if e != nil {
						t.Fatal(e)
					}
					g.defs[item.ID] = d
				}
			}
		}
	}
	if mob.data.ID != 20048 {
		t.Fatal("missing CT0 opponent")
	}
	mob.hp, mob.maxHP, mob.respawn = 3, 3, time.Second
	g.mobiles = []*npc{mob}
	// Use the server's ordinary auto-loot settlement in this local game.
	previous := g.autoLoot
	g.autoLoot = true
	defer func() { g.autoLoot = previous; g.mobiles = nil; delete(s.visible, mob.id) }()
	if e := s.syncNPCs(); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 320 && s.count(57) < 13000; i++ {
		now = now.Add(3 * time.Second)
		mob.health(now, 0)
		if e := s.engageMob(mob, now); e != nil {
			t.Fatal(e)
		}
		now = now.Add(time.Second)
		if e := s.tick(now); e != nil {
			t.Fatal(e)
		}
		if e := s.syncLoot(now); e != nil {
			t.Fatal(e)
		}
	}
	if err = s.action(packet{0x37}.short(0), now); err != nil {
		t.Fatal(err)
	}
	// The last hit publishes its award after updateLife in the same tick.
	now = now.Add(2 * time.Second)
	if err = s.tick(now); err != nil {
		t.Fatal(err)
	}
	if s.count(57) < 13000 || s.base().level != 20 {
		t.Fatal("book earnings", s.count(57), s.base().level, s.selected.Xp, mob.hp, len(s.seen), len(g.ground.pending))
	}
	return now
}

func testOrdinaryKnightLesson(t *testing.T, s *play, root string) {
	t.Helper()
	g, ctx := s.game, s.ctx
	if !s.worldBot || s.qaPilot || s.bartzKit() || s.selected.ClassID != 4 || s.base().level != 20 || s.count(1097) != 0 {
		t.Fatal("expected ordinary level-20 Knight")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	master, seller := knightLessonNPCs(t, s, root)
	campus := &courseMap{racial: true, knight: true, populationSecond: true, errands: true}
	campus.index(g)
	if len(campus.books) == 0 || s.knightBookTrip(campus, time.Now()).restock != nil {
		t.Fatal("missing catalog or unfunded trip")
	}
	now := earnKnightBook(t, s, root, time.Now())
	xp, sp, cash := s.selected.Xp, s.selected.Sp, s.count(57)
	check := func(rank, book int32) {
		t.Helper()
		want := sp - rank*2300
		var saved, learned int32
		must(g.db.QueryRowContext(ctx, `SELECT c.sp,COALESCE(t.skill_level,0) FROM interlude_characters c LEFT JOIN interlude_training t ON t.character_id=c.object_id AND t.skill_id=70 WHERE c.owner_name=$1 AND c.object_id=$2`, s.user, s.selected.ObjectID).Scan(&saved, &learned))
		if saved != want || s.selected.Sp != want || s.selected.Xp != xp || learned != rank || s.count(1097) != book {
			t.Fatalf("rank %d SP %d/%d want %d book %d", learned, s.selected.Sp, saved, want, s.count(1097))
		}
	}
	refuse := func(rank int32) {
		t.Helper()
		must(s.visitCourse(master, dialog(30691, fmt.Sprintf("npc_%d_SkillList", master.id)), now))
		if s.trainer != master.id {
			t.Fatal("unavailable trainer")
		}
		must(s.process(ctx, packet{0x6c}.ints(70, rank, 0)))
	}
	if s.nextLesson().ID != 0 {
		t.Fatal("no spellbook")
	}
	refuse(1)
	check(0, 0)
	// A stale teacher index must not finance a book the Knight cannot use.
	classes := g.teachers[master.data.ID]
	delete(g.teachers, master.data.ID)
	if s.knightBookTrip(campus, now).restock != nil {
		t.Fatal("no current teacher")
	}
	g.teachers[master.data.ID] = classes
	quote := s.knightBookTrip(campus, now)
	if quote.restock == nil || quote.restock.bookTeacher != master || !s.knightBookOrder(seller, quote, now) {
		t.Fatal("no local book quote", s.kitBudget(), s.stockReady(now), s.missingDrainBook(now).ID)
	}
	shelf := g.shops[quote.list]
	delete(g.shops, quote.list)
	if s.knightBookOrder(seller, quote, now) || s.knightBookTrip(campus, now).restock != nil {
		t.Fatal("withdrawn book accepted")
	}
	g.shops[quote.list] = shelf
	quote.restock.back.fare = 1
	if s.knightBookOrder(seller, quote, now) {
		t.Fatal("paid leg accepted")
	}
	party := huntingParty{members: []*play{s}, campus: campus, home: position(s.selected)}
	now = now.Add(time.Minute)
	active, e := party.coursePulse(now)
	must(e)
	if !active || party.trip == nil || party.trip.target != seller || party.trip.step.buy.id != 1097 || !party.trip.back {
		t.Fatal("no autonomous book order", active, s.target, s.kitBudget(), s.partyIdle(), party.safeDeparture())
	}
	check(0, 1)
	if s.count(57) != cash-605 || s.count(57) < 12000 || s.knightBookTrip(campus, now).restock != nil {
		t.Fatal("book cost", cash, s.count(57))
	}
	now = now.Add(time.Second)
	_, e = party.coursePulse(now)
	must(e)
	if s.errand != nil || party.trip != nil {
		t.Fatal("book errand not finished")
	}
	refuse(2)
	check(0, 1)
	// The earned balance exceeds both ranks. Probe the actual SQL guard
	// inside a rollback-only transaction without changing that balance.
	tx, err := g.db.BeginTx(ctx, nil)
	must(err)
	_, err = g.q.WithTx(tx).SpendSP(ctx, storage.SpendSPParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, Cost: sp + 1})
	must(tx.Rollback())
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("SP overdraft", err)
	}
	for rank := int32(1); rank <= 2; rank++ {
		now = now.Add(12 * time.Second)
		lesson := s.nextLesson()
		if lesson.ID != 70 || lesson.Level != rank {
			t.Fatal("next rank", lesson.ID, lesson.Level)
		}
		active, e := party.coursePulse(now)
		must(e)
		if !active || s.target != master.id {
			t.Fatal("lesson did not reach trainer", s.target)
		}
		check(rank, 0)
		refuse(rank)
		check(rank, 0)
		now = now.Add(time.Second)
		_, e = party.coursePulse(now)
		must(e)
		now = now.Add(time.Minute)
	}
	refuse(3)
	check(2, 0)
	if s.nextLesson().ID != 0 {
		t.Fatal("level-24 rank offered at 20")
	}
	user := s.user
	w := worldTrio{g: g, members: []*play{s}}
	must(w.close())
	s = &play{game: g, ctx: ctx, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	defer s.leave()
	check(2, 0)
	if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 70 && d.DisplayLevel == 2 }) {
		t.Fatal("lost learned skill")
	}
	s.visible = map[int32]*npc{}
	mob := lessonMob(s, 810780, 0, 45)
	mob.data.Stats.Defence.Magic = 30
	g.mobiles = []*npc{mob}
	mp := s.mp
	now = time.Now().Add(2 * time.Second)
	// A resisted hit can round down to zero. Retry only after natural
	// cooldown. A direct spell has separate launch and impact events.
	for i := 0; i < 4 && mob.hp == mob.maxHP; i++ {
		must(s.engageMob(mob, now))
		if len(s.pending) == 0 || s.pending[0].spell == nil || s.pending[0].spell.id != 70 || s.pending[0].spell.rank != 2 {
			t.Fatal("missing Drain", len(s.pending), mp, s.base().mp)
		}
		for event := 0; event < 2 && len(s.pending) > 0; event++ {
			now = s.pending[0].at
			must(s.tick(now))
		}
		now = now.Add(30 * time.Second)
	}
	if mob.hp >= mob.maxHP || s.mp >= mp {
		t.Fatal("Drain impact", mob.hp, mp, s.mp)
	}
	t.Logf("Knight 20: adena %d -> %d, SP %d -> %d, Drain II after login target HP %d -> %d MP %d -> %d", cash, s.count(57), sp, s.selected.Sp, mob.maxHP, mob.hp, mp, s.mp)
}
