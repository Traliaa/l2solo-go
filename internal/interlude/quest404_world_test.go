package interlude

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

// TEST_QUEST404_PAGES is the operator's Q00404_PathOfTheHumanWizard directory.
// Travel is replaced by placement beside each
// loaded spawn, and successful kill rolls are deterministic.
func TestQuest404World(t *testing.T) { runQuest404(t, false) }

func TestWizardTransfer(t *testing.T) {
	dsn := os.Getenv("TEST_WIZARD_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL through 018")
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	runQuest404(t, true)
}

func runQuest404(t *testing.T, transfer bool) {
	root, pages := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_QUEST404_PAGES")
	if root == "" {
		t.Skip("requires operator pack and local quest pages")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CT0_QUEST404_DIR", pages)
	p, err := loadGamePack(root, "")
	must(err)
	if !p.report.WizardQuest || p.levian == nil || p.classes[11].class != 11 {
		t.Fatal("missing Wizard session handlers")
	}
	ctx, open, db, c := quest404Database(t)
	for id := int32(q404.FirstItem); id <= q404.Proof; id++ {
		d, ok := p.defs[id]
		if !ok || d.category != 3 || !d.stackable || !d.noSale || d.slot != -1 {
			t.Fatal("invalid quest item", id)
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
	must(err)

	if transfer {
		_, err = db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1068,1)", c.id)
		must(err)
	}
	var s *play

	load := func() savedQuest {
		t.Helper()
		tx, e := db.BeginTx(ctx, nil)
		must(e)
		defer func() { _ = tx.Rollback() }()
		saved, e := c.read(ctx, tx)
		must(e)
		return saved
	}
	reconnect := func() {
		t.Helper()
		if s != nil {
			s.move.dirty = true
			must(s.savePosition(ctx))
			s.leave()
		}
		db = open()
		g := &Game{gamePack: p, db: db, q: storage.New(db)}
		s = &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		if len(s.chars) != 1 || s.chars[0].ObjectID != c.id {
			t.Fatal("missing character")
		}
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside || s.base().class != s.selected.ClassID {
			t.Fatal("world entry")
		}
		saved := load()
		for i, n := range saved.Items {
			if s.count(int32(q404.FirstItem+i)) != n {
				t.Fatal("quest bag mismatch", i, n)
			}
		}
		if s.selected.Xp != saved.xp || s.selected.Sp != saved.sp || s.selected.ClassID != saved.class || s.count(57) != 123 {
			t.Fatal("character changed")
		}
		if s.journal[404] != saved.Stage {
			t.Fatal("wrong journal", saved.Stage)
		}
		s.wizardRoll = func() int { return 0 }
		t.Cleanup(s.leave)
	}
	reconnect()
	visit := func(id int32) *npc {
		t.Helper()
		var n *npc
		for _, group := range p.npcs {
			for _, v := range group {
				if v.data.ID == id && v.hp > 0 && (n == nil || v.id < n.id) {
					n = v
				}
			}
		}
		if n == nil {
			t.Fatal("missing living spawn", id)
		}
		for _, offset := range []xy{{32, 0}, {-32, 0}, {0, 32}, {0, -32}} {
			a := point{n.x + offset.X, n.y + offset.Y, n.z}
			h, ok := p.geo.nearest(a)
			if !ok || h.mask == 0 {
				continue
			}
			a.z = h.z
			if !p.geo.canMoveToTarget(a, n.point, geoPolicy{}) || !p.geo.canSeeTarget(a, n.point) {
				continue
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
			s.actor.here.Store(&presence{a, s.base().level})
			s.visible = map[int32]*npc{n.id: n}
			s.target = n.id
			return n
		}
		t.Fatal("no nearby visible position", id)
		return nil
	}
	checkLevian := func(proof bool) {
		t.Helper()
		before := load()
		n := visit(30037)
		s.target = 0
		click := packet{4}.ints(n.id, s.selected.PosX, s.selected.PosY, s.selected.PosZ).bytes(0)
		must(s.process(ctx, click))
		must(s.process(ctx, click))
		if s.target != n.id || !strings.Contains(s.page, `"bypass `+levianScript+`"`) {
			t.Fatal("Levian not opened")
		}
		choose := func(cmd string, page int) {
			t.Helper()
			must(s.process(ctx, packet{0x21}.text(levianScript+cmd)))
			if s.page != p.levian[page] || s.page == "" {
				t.Fatal("wrong Levian page", page)
			}
		}
		choose("", 1)
		choose(" 30037-02.htm", 2)
		choose(" 30037-03.htm", 3)
		choose(" 30037-04.htm", 4)
		choose(" 30037-03.htm", 3)
		choose(" 30037-02.htm", 2)
		if !proof {
			choose(" 11", 21)
			if s.selected.ClassID != 10 || load() != before || s.count(8869) != 0 {
				t.Fatal("promotion without proof")
			}
			return
		}
		reject := func() {
			t.Helper()
			sink := s.Conn.(*packetSink)
			sink.buf.Reset()
			must(s.process(ctx, packet{0x21}.text(levianScript+" 11")))
			if !bytes.Equal(sink.buf.Bytes(), []byte{3, 0, 37}) {
				t.Fatal("expected rejection")
			}
		}
		// The session still has level 20 while the authoritative row does not.
		_, e := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=0 WHERE object_id=$1", c.id)
		must(e)
		reject()
		_, e = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, before.xp)
		must(e)
		if load() != before {
			t.Fatal("stale level accepted")
		}
		// A stale bag cannot substitute for the proof in PostgreSQL.
		_, e = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=1292", c.id)
		must(e)
		reject()
		if load().class != 10 {
			t.Fatal("stale proof accepted")
		}
		_, e = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1292,1)", c.id)
		must(e)
		// Force the reward operation to fail after debiting the proof.
		_, e = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8869,2147483647)", c.id)
		must(e)
		must(s.loadBags(ctx))
		reject()
		if load() != before || s.selected.ClassID != 10 || s.count(8869) != 2147483647 {
			t.Fatal("partial promotion")
		}
		_, e = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=8869", c.id)
		must(e)
		must(s.loadBags(ctx))
		choose(" 11", 20)
		want := before
		want.class = 11
		want.Items[q404.Proof-q404.FirstItem] = 0
		check := func() {
			t.Helper()
			if len(s.learned) != 1 || s.learned[0].ID != 1068 {
				t.Fatal("lost Might")
			}
			if load() != want || s.selected.ClassID != 11 || s.actor.profession != 11 || s.base().class != 11 || s.count(q404.Proof) != 0 || s.count(8869) != 15 || len(s.bag()) != 2 {
				t.Fatal("wrong transfer result", load(), s.count(8869))
			}
		}
		check()
		reject()
		check()
		reconnect()
		check()
		reject()
		check()
		t.Log("Wizard reconnected with 15 coupons and no proof")
	}
	var previousSeer int32
	for i, step := range []struct{ id, stage int32 }{
		{30391, 1}, {30411, 2}, {20359, 3}, {30411, 4}, {30412, 5}, {30410, 6}, {30412, 7}, {30413, 8},
		{27030, 8}, {27030, 9}, {30413, 10}, {30409, 11}, {20021, 12}, {30409, 13}, {30391, 0},
	} {
		before := load()
		n := visit(step.id)
		var dispatch func() error
		if n.monster() {
			if n.data.ID == 27030 {
				if n.id == previousSeer {
					t.Fatal("reused Water Seer")
				}
				previousSeer = n.id
			}
			dispatch = func() error { return s.land(n, time.Now(), n.maxHP) }
		} else {
			click := packet{4}.ints(n.id, s.selected.PosX, s.selected.PosY, s.selected.PosZ).bytes(0)
			s.target = 0
			must(s.process(ctx, click))
			must(s.process(ctx, click))
			if s.pageSource != n || !strings.Contains(s.page, `"bypass Script"`) {
				t.Fatal("quest menu", step.id, s.page)
			}
			cmd := "Script"
			dispatch = func() error { return s.process(ctx, packet{0x21}.text(cmd)) }
			if transfer && step.id == 30391 && before.Stage == 13 {
				// This session was rebuilt after the last elemental hand-in.
				cmd = fmt.Sprintf("npc_%d_Script %s", n.id, wizardQuest)
				must(s.showPage(n, `<a action="bypass `+cmd+`">`))
			}
			if i == 0 {
				must(s.process(ctx, packet{0x21}.text(accept404)))
				if load() != before {
					t.Fatal("forged acceptance")
				}
				must(dispatch())
				cmd = accept404
			} else if step.id == 30410 {
				must(dispatch())
				cmd = wizardScript + "30410-02.htm"
				must(dispatch())
				cmd = feather404
			}
		}
		must(dispatch())
		after := load()
		if after.State == before.State || after.Stage != step.stage || s.journal[404] != step.stage {
			t.Fatal(i, step.id, after, s.page)
		}
		if e := dispatch(); e != nil || load() != after {
			t.Fatal("replayed event", i, e)
		}
		if i == 1 {
			must(s.process(ctx, packet{0x64}.ints(404)))
			if load().State != (q404.State{}) || s.count(1280) != 0 || s.journal[404] != 0 {
				t.Fatal("abandon")
			}
			reconnect()
			for _, id := range []int32{30391, 30411} {
				must(s.talk(visit(id), 0))
				must(s.process(ctx, packet{0x21}.text("Script")))
				if id == 30391 {
					must(s.process(ctx, packet{0x21}.text(accept404)))
				}
			}
			if load() != after {
				t.Fatal("restart")
			}
		}
		if (step.id == 27030 && after.Stage == 8) || step.stage == 13 || step.stage == 0 {
			pos := position(s.selected)
			reconnect()
			if position(s.selected) != pos || load() != after {
				t.Fatal("reconnect", i)
			}
			t.Log("reconnected", after.Stage, "pebbles", s.count(1287), "proof", s.count(q404.Proof))
			if transfer && step.stage == 13 {
				checkLevian(false)
			}
			if transfer && step.stage == 0 {
				// The old choice must be inert on a new connection. A fresh
				// conversation must report the existing proof without paying again.
				parina := visit(30391)
				cmd := fmt.Sprintf("npc_%d_Script %s", parina.id, wizardQuest)
				must(s.process(ctx, packet{0x21}.text(cmd)))
				if load() != after || s.pageSource == parina {
					t.Fatal("stale choice after login")
				}
				must(s.talk(parina, 0))
				must(s.process(ctx, packet{0x21}.text("Script")))
				if s.page != p.wizardPages["30391-03.htm"] || load() != after {
					t.Fatal("duplicate hand-in after login")
				}
			}
			if step.stage == 8 && s.count(1287) != 1 {
				t.Fatal("first pebble")
			}
		}
		if step.stage == 0 && (after.xp != before.xp+3200 || after.sp != before.sp+2020 || s.count(q404.Proof) != 1) {
			t.Fatal("turn-in", after)
		}
	}
	if transfer {
		checkLevian(true)
	}
}
