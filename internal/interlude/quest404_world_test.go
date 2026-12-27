package interlude

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

// TEST_QUEST404_PAGES is the operator's Q00404_PathOfTheHumanWizard directory.
// No production registration. Travel is replaced by placement beside each
// loaded spawn, and successful kill rolls are deterministic.
func TestQuest404World(t *testing.T) {
	root, pages := os.Getenv("TEST_CT0_0127"), os.Getenv("TEST_QUEST404_PAGES")
	if root == "" || pages == "" {
		t.Skip("requires operator pack and local quest pages")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	ctx, open, db, c := quest404Database(t)
	original := p
	p.defs = maps.Clone(original.defs)
	missing := 0
	for id := int32(q404.FirstItem); id <= q404.Proof; id++ {
		if _, ok := p.defs[id]; !ok {
			missing++
			p.defs[id], err = readItem(root, id)
			must(err)
		}
	}
	t.Log("quest item definitions supplied only in test", missing)
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[20])
	must(err)

	var s *play
	var r *route404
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
		chars, e := g.q.InterludeCharacters(ctx, c.owner)
		must(e)
		if len(chars) != 1 || chars[0].ObjectID != c.id {
			t.Fatal("missing character")
		}
		s = &play{game: g, ctx: ctx, inside: true, user: c.owner, chars: chars, selected: &chars[0], stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		if _, known := original.defs[q404.Proof]; !known && load().Items[q404.Proof-q404.FirstItem] > 0 {
			// Confirm the current loader cannot decode the proof on a fresh login.
			g.gamePack = original
			err := s.loadBags(ctx)
			if err == nil || err.Error() != "unknown or invalid stored equipment" {
				t.Fatal("unexpected baseline bag result", err)
			}
			t.Log("baseline reconnect with proof:", err)
			g.gamePack = p
		}
		must(s.loadBags(ctx))
		s.enter()
		must(s.resumeStories(ctx))
		saved := load()
		for i, n := range saved.Items {
			if s.count(int32(q404.FirstItem+i)) != n {
				t.Fatal("quest bag mismatch", i, n)
			}
		}
		if s.selected.Xp != saved.xp || s.selected.Sp != saved.sp || s.selected.ClassID != 10 || s.count(57) != 123 {
			t.Fatal("character changed")
		}
		r = &route404{session: s, owner: c, draw: func() int { return 0 }}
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
	var previousSeer int32
	for i, step := range []struct{ id, stage int32 }{
		{30391, 1}, {30411, 2}, {20359, 3}, {30411, 4}, {30412, 5}, {30410, 6}, {30412, 7}, {30413, 8},
		{27030, 8}, {27030, 9}, {30413, 10}, {30409, 11}, {20021, 12}, {30409, 13}, {30391, 0},
	} {
		before := load()
		n := visit(step.id)
		r.handle = func(e q404.Event) (bool, error) { return c.apply(ctx, db, before.State, e) }
		var dispatch func() (bool, error)
		if n.monster() {
			if n.data.ID == 27030 {
				if n.id == previousSeer {
					t.Fatal("reused Water Seer")
				}
				previousSeer = n.id
			}
			dispatch = func() (bool, error) { return r.hit(s, n, n.maxHP) }
		} else {
			must(r.show(n))
			cmd := "Script"
			var path []string
			if i == 0 {
				path = []string{"30391-04"}
			}
			if step.id == 30410 {
				path = []string{"30410-01", "30410-02"}
			}
			for _, page := range path {
				if !strings.Contains(s.page, `"bypass `+cmd+`"`) {
					t.Fatal("missing choice", page)
				}
				data, e := os.ReadFile(filepath.Join(pages, page+".htm"))
				must(e)
				must(s.showPage(n, string(data)))
				switch page {
				case "30391-04":
					cmd = accept404
				case "30410-01":
					cmd = "Script Q00404_PathOfTheHumanWizard 30410-02.htm"
				case "30410-02":
					cmd = feather404
				}
			}
			dispatch = func() (bool, error) { return r.packet(s, packet{0x21}.text(cmd)) }
		}
		ok, e := dispatch()
		must(e)
		if !ok {
			t.Fatalf("step %d NPC %d rejected", i, step.id)
		}
		after := load()
		if after.Stage != step.stage {
			t.Fatal(i, after)
		}
		if ok, e := dispatch(); e != nil || ok || load() != after {
			t.Fatal("replayed event", i, e)
		}
		if (step.id == 27030 && after.Stage == 8) || step.stage == 13 || step.stage == 0 {
			pos := position(s.selected)
			reconnect()
			if position(s.selected) != pos || load() != after {
				t.Fatal("reconnect", i)
			}
			t.Log("reconnected", after.Stage, "pebbles", s.count(1287), "proof", s.count(q404.Proof))
			if step.stage == 8 && s.count(1287) != 1 {
				t.Fatal("first pebble")
			}
		}
		if step.stage == 0 && (after.xp != before.xp+3200 || after.sp != before.sp+2020 || s.count(q404.Proof) != 1) {
			t.Fatal("turn-in", after)
		}
	}
	// Observe the first unsupported boundary without attempting a class change.
	master := visit(30037)
	must(s.talk(master, 0))
	const menu = "Script ElfHumanWizardChange1"
	if s.base().level < 20 || master.data.Type != "VillageMasterPriest" || s.count(q404.Proof) != 1 {
		t.Fatal("profession prerequisites")
	}
	if s.page == "" {
		t.Log("Levian has no page through the default VillageMasterPriest loader")
		data, e := os.ReadFile(filepath.Join(root, "data", "html", "villagemaster", "30037.htm"))
		must(e)
		must(s.showPage(master, string(data)))
	}
	if !strings.Contains(s.page, `"bypass `+menu+`"`) {
		t.Fatal("missing menu command in operator page")
	}
	before := load()
	old := s.page
	sink := s.Conn.(*packetSink)
	sink.buf.Reset()
	must(s.process(ctx, packet{0x21}.text(menu)))
	if s.page == old {
		if !bytes.Equal(sink.buf.Bytes(), []byte{3, 0, 37}) {
			t.Fatal("unexpected menu response")
		}
		t.Log("ElfHumanWizardChange1 rejected with ActionFailed")
	}
	if load() != before {
		t.Fatal("opening menu mutated character")
	}
}
