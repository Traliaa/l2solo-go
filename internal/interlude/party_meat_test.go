package interlude

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/storage"
)

func checkPartyMeat(t *testing.T, p gamePack) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var g *Game
	join := func() *play {
		ctx, _, db, c := quest404Database(t)
		if g == nil {
			g = &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
		}
		pos := p.classes[0].points[0]
		_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=0,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, p.experience.ToLevel[65], pos.x, pos.y, pos.z)
		must(err)
		s := &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		t.Cleanup(s.leave)
		return s
	}
	login := func(s *play) {
		t.Helper()
		s.leave()
		*s = play{game: g, user: s.user, ctx: s.ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(s.ctx))
		must(s.process(s.ctx, packet{13}.ints(0)))
		must(s.process(s.ctx, packet{3}))
		s.pathDraw = func(int) int { return 0 }
	}
	a, b := join(), join()
	login(a)
	login(b)
	party := func() {
		t.Helper()
		must(a.process(a.ctx, packet{0x29}.text(b.actor.name).ints(1)))
		must(b.process(b.ctx, packet{0x2a}.ints(1)))
		if !a.actor.roster().contains(b.actor.id) {
			t.Fatal("party")
		}
		b.publishPeer()
	}
	supplyTalk(t, b, 631, 31537, "31537-03.htm")
	party()
	beast := &npc{data: &npcData{ID: 21460, Type: "FeedableBeast"}, point: position(b.selected), respawn: time.Minute}
	kill := func() { t.Helper(); must(a.dwarfKill(beast, false)) }
	tick := func() { t.Helper(); must(b.partyTick(time.Now())) }
	kill()
	must(b.process(b.ctx, packet{0x64}.ints(631)))
	supplyTalk(t, b, 631, 31537, "31537-03.htm")
	tick()
	if b.journal[631] != 1 || b.count(7546) != 0 {
		t.Fatal("old attempt credited")
	}
	b.pathDraw = func(int) int { return meatChance(21460) }
	kill()
	tick()
	if b.count(7546) != 0 {
		t.Fatal("chance threshold")
	}
	b.pathDraw = func(int) int { return 0 }
	kill()
	if b.count(7546) != 0 {
		t.Fatal("cross-session bag update")
	}
	tick()
	tick()
	if a.count(7546) != 0 || b.count(7546) != 1 {
		t.Fatal("killer without quest", a.count(7546), b.count(7546))
	}
	kill()
	login(b)
	tick()
	if b.journal[631] != 1 || b.count(7546) != 1 {
		t.Fatal("stale delivery after login")
	}
	party()
	beast.point = position(b.selected)
	kill()
	must(b.process(b.ctx, packet{0x2b}))
	tick()
	if b.actor.roster() != nil || b.count(7546) != 1 {
		t.Fatal("delivery after party exit")
	}
	party()
	checkMeatBatch(t, a, b, beast.point)
	must(b.exchange(func(ctx context.Context, q *storage.Queries) error { return b.give(ctx, q, 7546, 114) }))
	exec := func(query string) { t.Helper(); _, err := g.db.ExecContext(b.ctx, query); must(err) }
	exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT meat_failure CHECK(character_id<>%d OR item_id<>7546) NOT VALID", b.actor.id))
	kill()
	// One SQL rejection must not tear down the connection. Force a second
	// consecutive rejection, then ensure the remaining kill is throttled.
	now := time.Now()
	must(b.partyTick(now))
	kill()
	kill()
	must(b.partyTick(now.Add(time.Millisecond)))
	exec("ALTER TABLE interlude_items DROP CONSTRAINT meat_failure")
	must(b.partyTick(now.Add(2 * time.Millisecond)))
	if b.count(7546) != 119 || b.journal[631] != 1 {
		t.Fatal("missing backoff or failed grant replayed")
	}
	if q := b.actor.meat.Load(); len(q.pending) != 1 || !q.resume.After(now) {
		t.Fatal("tail not held for backoff")
	}
	old := b.actor
	login(b)
	if old.meat.Load() != nil {
		t.Fatal("old session retained its inbox")
	}
	tick()
	if b.count(7546) != 119 || b.journal[631] != 1 {
		t.Fatal("quest transition survived rollback")
	}
	party()
	beast.point = position(b.selected)
	kill()
	kill()
	tick()
	tick()
	if b.count(7546) != 120 || b.journal[631] != 2 {
		t.Fatal("threshold", b.count(7546), b.journal[631])
	}
	login(b)
	if b.count(7546) != 120 || b.journal[631] != 2 {
		t.Fatal("persistence")
	}
	supplyTalk(t, b, 631, 31537, "31537-05.htm", "0")
	login(b)
	if b.count(7546) != 0 || b.count(4039) != 15 || b.journal[631] != 0 {
		t.Fatal("reward", b.count(7546), b.count(4039), b.journal[631])
	}
}

func TestMeatSelection(t *testing.T) {
	a, b := peerPair(t)
	cls := a.game.classes[0]
	cls.radius[0] = 7.9
	a.game.classes[0] = cls
	n := &npc{point: position(a.selected), data: &npcData{ID: 21460}}
	n.data.Radius.Value = 12.8
	check := func(want *participant) {
		t.Helper()
		got, _ := a.meatRecipient(n)
		if got != want {
			t.Fatalf("recipient %p want %p", got, want)
		}
	}
	a.pathDraw = func(int) int { t.Fatal("unexpected draw"); return 0 }
	check(nil)
	a.journal[631] = 1
	n.z = 1519
	check(a.actor)
	n.z++
	check(nil)
	n.z = 0
	b.journal[631] = 1
	b.publishMeatQuest()
	b.publishPeer()
	r := &partyRoster{members: []*participant{b.actor, a.actor}, cursor: &lootCursor{}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	draw := func(size, index int) {
		a.pathDraw = func(limit int) int {
			if limit != size {
				t.Fatalf("pool %d want %d", limit, size)
			}
			return index
		}
	}
	for i := range 4 {
		draw(4, i)
		if i == 3 {
			check(b.actor)
		} else {
			check(a.actor)
		}
	}
	b.selected.PosX = a.selected.PosX
	b.selected.PosZ = 1519
	b.publishPeer()
	check(b.actor)
	b.selected.PosZ++
	b.publishPeer()
	check(nil)
	a.journal[631] = 2
	draw(1, 0)
	check(nil)
	b.selected.PosZ = 0
	b.publishPeer()
	check(b.actor)
	b.journal[631] = 2
	b.publishMeatQuest()
	check(nil)
}

func TestMeatConcurrentSessions(t *testing.T) {
	a, b := peerPair(t)
	b.journal[631] = 1
	b.publishMeatQuest()
	b.publishPeer()
	r := &partyRoster{members: []*participant{a.actor, b.actor}, cursor: &lootCursor{}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	n := &npc{point: position(b.selected), data: &npcData{ID: 21460}}
	a.pathDraw = func(int) int { return 0 }
	done := make(chan error, 1)
	go func() {
		for range 500 {
			if err := a.farmKill(n); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	total := 0
	drain := func() {
		total += len(b.actor.meat.Load().take())
	}
	for range 500 {
		b.publishPeer()
		drain()
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	drain()
	if total != 500 {
		t.Fatal("missing or duplicate kills", total)
	}
}

// Start with one meat. The first grant succeeds, the second fails and
// another kill arrives while the second transaction holds the actor lock.
func checkMeatBatch(t *testing.T, a, b *play, at point) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	kill := func(id int32) error { return a.farmKill(&npc{point: at, data: &npcData{ID: id}}) }
	for _, id := range []int32{21460, 21461, 21462} {
		must(kill(id))
	}
	exec := func(query string) { t.Helper(); _, err := b.game.db.ExecContext(b.ctx, query); must(err) }
	exec(fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT meat_batch_failure CHECK(character_id<>%d OR item_id<>7546 OR quantity<>3) NOT VALID", b.actor.id))
	rolls := 0
	b.pathDraw = func(int) int {
		rolls++
		if rolls == 2 {
			done := make(chan error, 1)
			go func() { done <- kill(21463) }()
			select {
			case err := <-done:
				must(err)
			case <-time.After(time.Second):
				t.Fatal("enqueue blocked by transaction")
			}
		}
		return 0
	}
	// Feed the header and payload separately through a live connection.
	// Each read runs a real world tick before touching the socket.
	original := b.Conn
	local, remote := net.Pipe()
	defer func() { b.Conn = original; _ = local.Close(); _ = remote.Close() }()
	b.Conn = local
	must(remote.SetDeadline(time.Now().Add(5 * time.Second)))
	done := make(chan error, 1)
	go func() { _, e := io.Copy(io.Discard, remote); done <- e }()
	written := make(chan error, 1)
	go func() { _, e := remote.Write([]byte{3, 0, 0x0f}); written <- e }()
	reader := routeReader{b, time.Now().Add(3 * time.Second)}
	var header [2]byte
	_, err := io.ReadFull(reader, header[:])
	exec("ALTER TABLE interlude_items DROP CONSTRAINT meat_batch_failure")
	if err != nil || header != [2]byte{3, 0} || rolls != 2 || b.count(7546) != 2 {
		t.Fatal("middle failure disconnected", err, header, rolls, b.count(7546))
	}
	// 21462 fails at 500000, 21463 wins. Reversing them would grant both.
	b.pathDraw = func(int) int {
		rolls++
		if rolls == 3 {
			return 500000
		}
		return 0
	}
	var body [1]byte
	_, err = io.ReadFull(reader, body[:])
	must(err)
	must(<-written)
	if body[0] != 0x0f || rolls != 4 || b.count(7546) != 3 {
		t.Fatal("next tick failed", body, rolls, b.count(7546))
	}
	b.Conn = original
	must(local.Close())
	must(<-done)
	must(b.partyTick(time.Now()))
	must(b.partyTick(time.Now()))
	if rolls != 4 || b.count(7546) != 3 {
		t.Fatal("batch order or replay", rolls, b.count(7546))
	}
	// A failed response can follow a committed grant. Never retry that event.
	must(kill(21460))
	must(kill(21460))
	conn := b.Conn
	server, client := net.Pipe()
	t.Cleanup(func() { must(server.Close()) })
	must(client.Close())
	b.Conn = server
	err = b.partyTick(time.Now())
	b.Conn = conn
	if !errors.Is(err, io.ErrClosedPipe) || b.count(7546) != 4 {
		t.Fatal("post-commit failure", err, b.count(7546))
	}
	must(b.partyTick(time.Now()))
	must(b.partyTick(time.Now()))
	if rolls != 6 || b.count(7546) != 5 {
		t.Fatal("post-commit replay", rolls, b.count(7546))
	}
	// A deferred constraint reports exactly the same SQLSTATE from Commit.
	// The phase, not the code alone, must decide whether to disconnect.
	exec("CREATE FUNCTION fail_meat_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'deferred meat' USING ERRCODE='23514'; END $$")
	exec(fmt.Sprintf("CREATE CONSTRAINT TRIGGER reject_meat_commit AFTER INSERT OR UPDATE ON interlude_items DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.character_id=%d AND NEW.item_id=7546) EXECUTE FUNCTION fail_meat_commit()", b.actor.id))
	must(kill(21460))
	err = b.partyTick(time.Now())
	exec("DROP TRIGGER reject_meat_commit ON interlude_items")
	exec("DROP FUNCTION fail_meat_commit()")
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Fatal("commit error suppressed", err)
	}
	must(b.partyTick(time.Now()))
	if rolls != 7 || b.count(7546) != 5 {
		t.Fatal("commit replay", rolls, b.count(7546))
	}
	b.pathDraw = func(int) int { return 0 }
}
