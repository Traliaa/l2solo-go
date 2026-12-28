package interlude

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestArrowSelection(t *testing.T) {
	b := bag{{def: itemDef{arrow: true, grade: "D"}}, {def: itemDef{arrow: true}}, {}}
	for i := range b {
		b[i].Quantity = 1
		b[i].EquippedSlot = -1
	}
	if b.arrowFor("") != &b[1] || b.arrowFor("D") != &b[0] || b.arrowFor("C") != nil {
		t.Fatal("wrong grade")
	}
	b[2].EquippedSlot = 8
	if b.arrowFor("") != nil {
		t.Fatal("occupied left hand")
	}
	b[2].def.arrow = true
	if b.arrowFor("") != &b[2] || b.arrowFor("D") != nil {
		t.Fatal("left hand precedence")
	}
	b[2].Quantity = 0
	if b.arrowFor("") != nil {
		t.Fatal("empty stack")
	}
}

// The bow is pre-equipped only in the disposable fixture. Production changeGear
// must continue to reject equipping it until the rest of archery is ready.
func TestBowArrowPostgres(t *testing.T) {
	dsn, root := os.Getenv("TEST_CT0_REWARD_DB"), os.Getenv("TEST_CT0_0127")
	if dsn == "" || root == "" {
		t.Skip("requires disposable PostgreSQL and operator pack")
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	geo, err := parseRegion(flatMap(0))
	must(err)
	p := gamePack{geo: geo, defs: itemDefs{}, kits: map[int32]json.RawMessage{10: json.RawMessage("[]")}}
	for _, id := range []int32{14, 17, 57, 1341, 1342, 4818} {
		d, e := p.readItem(root, id)
		must(e)
		p.defs[id] = d
	}
	if !p.defs[14].bow || !p.defs[17].arrow || p.defs[1341].grade != "D" || !p.defs[1341].arrow {
		t.Fatal("arrow metadata")
	}
	now := time.Unix(100, 0)
	n := &npc{id: 2, hp: 100, maxHP: 100, point: point{regionX + 24, regionY + 8, 0}, heading: 0x8000, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Defence.Physical = 76
	login := func() *play {
		conn := open()
		q := storage.New(conn)
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s := &play{ctx: ctx, user: c.owner, game: &Game{db: conn, q: q, gamePack: p, reference: now}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], target: n.id, visible: map[int32]*npc{n.id: n}, mp: 50}
		s.selected.PosX, s.selected.PosY = regionX+8, regionY+8
		must(s.loadBags(ctx))
		return s
	}
	exec := func(query string) { t.Helper(); _, e := db.ExecContext(ctx, query, c.id); must(e) }
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,14,1)")
	s := login()
	must(s.changeGear(ctx, packet{0x14}.ints(s.findItem(14).ObjectID, 0)))
	if s.findItem(14) == nil {
		t.Fatal("bow equipment restriction removed")
	}
	exec("UPDATE interlude_items SET equipped_slot=7 WHERE character_id=$1 AND item_id=14")
	shoot := func(s *play, reach int32, miss bool) {
		t.Helper()
		stats := template{accuracy: 11, attack: 37, pSpeed: 500, reach: reach}
		must(s.beginWithRoll(now, n, stats, 40, nil, func(bound int32) int32 {
			if miss {
				return bound - 1
			}
			return 0
		}))
	}
	reject := func(s *play, reach int32) {
		t.Helper()
		mp := s.mp
		shoot(s, reach, false)
		if s.mp != mp || !s.bowReady.IsZero() {
			t.Fatal("failed shot spent MP or triggered reuse")
		}
		if len(s.pending) != 0 || s.auto != nil || !s.ready.IsZero() {
			t.Fatal("unexpected attack")
		}
	}
	reject(login(), 100)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1341,5)")
	reject(login(), 100)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,17,3)")
	reject(login(), 1)
	empty := login()
	empty.mp = 0
	reject(empty, 100)
	if !bytes.Contains(empty.Conn.(*packetSink).buf.Bytes(), packet{0x64}.ints(24, 0)) {
		t.Fatal("missing MP rejection")
	}
	cancelled := login()
	cancelled.closingOn = n
	must(cancelled.action(packet{0x37, 0, 0}, now))
	if cancelled.closingOn != nil || cancelled.target != 0 || len(cancelled.pending) != 0 {
		t.Fatal("approach not cancelled")
	}
	check := func(want int32) {
		t.Helper()
		next := login()
		a := next.bag().arrowFor("")
		if next.count(1341) != 5 || next.count(57) != 123 {
			t.Fatal("unrelated stack changed")
		}
		if want == 0 {
			if a != nil {
				t.Fatal("empty stack retained")
			}
			return
		}
		if a == nil || a.Quantity != want || a.EquippedSlot != 8 {
			t.Fatalf("after login expected %d arrows in left hand, got %+v", want, a)
		}
	}
	stale := login()
	s = login()
	if s.count(17) != 3 {
		t.Fatal("refusal spent an arrow")
	}
	for i, miss := range []bool{false, true, false} {
		if i > 0 {
			s = login()
		}
		shoot(s, 100, miss)
		if len(s.pending) != 1 || (s.pending[0].flags&0x80 != 0) != miss {
			t.Fatalf("shot %d", i)
		}
		shoot(s, 100, miss)
		if len(s.pending) != 1 || s.mp != 49 {
			t.Fatal("duplicate scheduled or wrong MP", s.mp)
		}
		if s.pending[0].at.Sub(now) != time.Second || s.autoNext.Sub(now) != 1999*time.Millisecond || s.bowReady.Sub(now) != 1900*time.Millisecond {
			t.Fatal("bow timers")
		}
		if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), packet{0x6d}.ints(1, 1999, 1999)) {
			t.Fatal("missing bow gauge")
		}
		if i == 0 {
			reject(stale, 100)
		}
		check(int32(2 - i))
	}
	reject(login(), 100)

	// Race two sessions holding identical inventory snapshots on separate connections.
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,17,3)")
	left, right := login(), login()
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, session := range []*play{left, right} {
		go func() {
			<-start
			done <- session.beginWithRoll(now, n, template{accuracy: 11, attack: 37, pSpeed: 500, reach: 100}, 40, nil, func(int32) int32 { return 0 })
		}()
	}
	close(start)
	a, b := <-done, <-done
	must(a)
	must(b)
	if len(left.pending)+len(right.pending) != 1 {
		t.Fatal("expected one accepted shot")
	}
	if left.mp+right.mp != 99 {
		t.Fatal("stale shot charged MP")
	}
	check(2)

	// Same session, manual retry at either side of the game-tick boundary.
	s = login()
	s.mp = 2
	shoot(s, 100, false)
	must(s.tick(now.Add(time.Second)))
	if s.mp != 1 || len(s.pending) != 0 {
		t.Fatal("early automatic shot")
	}
	now = now.Add(1899 * time.Millisecond)
	shoot(s, 100, false)
	if s.mp != 1 || len(s.pending) != 0 {
		t.Fatal("early manual shot")
	}
	check(1)
	now = now.Add(time.Millisecond)
	shoot(s, 100, true)
	if s.mp != 0 || len(s.pending) != 1 || s.pending[0].flags&0x80 == 0 {
		t.Fatal("exact MP retry")
	}
	check(0)

	// C-grade bow 4818 consumes 7 MP, or 1 MP on rolls below 47.
	exec("UPDATE interlude_items SET item_id=4818 WHERE character_id=$1 AND item_id=14")
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1342,2)")
	s = login()
	s.mp = 1
	shoot(s, 100, true)
	if s.mp != 1 || s.count(1342) != 2 || len(s.pending) != 0 {
		t.Fatal("normal cost should reject")
	}
	shoot(s, 100, false)
	if s.mp != 0 || len(s.pending) != 1 {
		t.Fatal("reduced cost should permit shot")
	}
	if stack := login().bag().arrowFor("C"); stack == nil || stack.Quantity != 1 || stack.EquippedSlot != 8 {
		t.Fatal("wrong C-grade balance")
	}
}
