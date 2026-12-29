package interlude

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestPKRules(t *testing.T) {
	for _, c := range []pkContext{{cursedWeapon: true}, {olympiad: true}, {bothDueling: true}, {bothSieging: true}, {eitherPvPZone: true}, {victimFlagged: true}, {victimKarma: 1}, {mutualWar: true}, {factionsEnabled: true}} {
		if c.counts() {
			t.Fatalf("incorrect PK %+v", c)
		}
	}
	for _, c := range []pkContext{{}, {mutualWar: true, eitherAcademy: true}, {factionsEnabled: true, bothGood: true}, {factionsEnabled: true, bothEvil: true}} {
		if !c.counts() {
			t.Fatalf("missing PK %+v", c)
		}
	}
}

func TestPKSessions(t *testing.T) {
	root := os.Getenv("TEST_CT0_422")
	if root == "" {
		t.Skip("requires private 422 pack")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	if !p.report.RepentYourSins {
		t.Fatal("missing 422")
	}
	ctx, _, db, k := quest404Database(t)
	_, _, _, v := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	login := func(c characterKey) *play {
		t.Helper()
		s := &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("enter")
		}
		s.publishPeer()
		t.Cleanup(s.leave)
		return s
	}
	a, b := login(k), login(v)
	check := func(want int32) {
		t.Helper()
		must(a.updateLife(time.Now()))
		var pk int32
		must(db.QueryRowContext(ctx, "SELECT pk_kills FROM interlude_characters WHERE object_id=$1", k.id).Scan(&pk))
		if pk != want || a.selected.PkKills != want {
			t.Fatalf("db %d session %d want %d", pk, a.selected.PkKills, want)
		}
	}
	hit := func(d float64, c pkContext) {
		t.Helper()
		must(b.settlePlayerHit(a.actor, b.actor, b.actor.view.Load().generation, d, c))
	}
	must(a.settlePlayerHit(a.actor, a.actor, 0, a.health, pkContext{}))
	if a.health <= 0 {
		t.Fatal("self hit")
	}
	hit(1, pkContext{})
	check(0)
	hit(b.health, pkContext{victimFlagged: true})
	check(0)
	if b.health != 0 {
		t.Fatal("missing death")
	}
	old := b.actor
	b.leave()
	b = login(v)
	must(b.settlePlayerHit(a.actor, old, 0, b.health, pkContext{}))
	if b.health <= 0 {
		t.Fatal("stale session")
	}
	hit(b.health, pkContext{victimKarma: 2})
	check(0)
	b.leave()
	b = login(v)
	damage := b.health
	stale := a.actor
	a.leave()
	a = login(k)
	must(b.settlePlayerHit(stale, b.actor, 0, damage, pkContext{}))
	if b.health != damage {
		t.Fatal("stale attacker")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	b.ctx = cancelled
	err = b.settlePlayerHit(a.actor, b.actor, 0, damage, pkContext{})
	b.ctx = ctx
	if !errors.Is(err, context.Canceled) || b.health != damage {
		t.Fatalf("cancelled hit: %v hp %v", err, b.health)
	}
	check(0)
	hit(damage, pkContext{})
	hit(damage, pkContext{})
	check(1)
	if b.health != 0 {
		t.Fatal("missing death")
	}
	a.leave()
	a = login(k)
	check(1)
	visitQuestNPC(t, a, blackJudge)
	must(a.process(ctx, packet{0x21}.text("Script")))
	if a.page != p.repent.pages[wolfFile(blackJudge, 2)] || a.page == "" {
		t.Fatal("Black Judge did not accept PK")
	}
	must(a.process(ctx, packet{0x21}.text(repentScript+"Start")))
	if a.journal[422] == 0 {
		t.Fatal("422 did not start")
	}
}
