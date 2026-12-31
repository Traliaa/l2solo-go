package interlude

import (
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/pressly/goose/v3"
	"l2solo/internal/storage"
)

func TestBartzAidMemorySnapshot(t *testing.T) {
	now := time.Now()
	h := &participant{id: 101}
	b := &participant{id: 202}
	l := officerLink{trust: 5, aids: 1, help: now, last: now}
	m := &aidSnapshot{actor: h, asOf: now, links: map[int32]officerLink{b.id: l}}
	h.standing = &bartzStanding{saved: m}
	if score, n := b.standingHelpLocked(h, now); score != 5 || n != 1 {
		t.Fatal(score, n)
	}
	if score, _ := b.standingHelpLocked(h, now.Add(15*24*time.Hour)); score != 4 {
		t.Fatal(score)
	}
	if m.link(h, b.id, now.Add(-1)).aids != 0 || m.link(h, b.id, now.Add(aidMemoryTTL)).aids != 0 ||
		m.link(h, b.id, now.Add(aidMemoryTTL-1)).aids != 1 || m.link(&participant{id: h.id}, b.id, now).aids != 0 || m.link(h, b.id+1, now).aids != 0 {
		t.Fatal("identity or time boundary")
	}
}

func TestBartzAidMemoryFailure(t *testing.T) {
	t.Setenv(aidMemoryFlag, "1")
	t.Setenv(rumorsFlag, "1")
	a, b := witnessPair(t, aidRank(1011))
	now := time.Now()
	a.user, a.actor.owner, a.selected.OwnerName = "guest", "guest", "guest"
	b.user, b.actor.owner, b.selected.OwnerName = "hunter", "hunter", "hunter"
	b.actor.markOffense(now)
	castShield(t, a, now)
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if b.health <= 20 || len(b.witness.links) != 0 || a.actor.standing != nil || !b.witness.thanks.IsZero() {
		t.Fatal("write error changed evidence or prevented heal")
	}
	r := a.actor.roster()
	m := &aidSnapshot{actor: a.actor, asOf: now}
	if !b.installAidLocked(m, b.actor, r) {
		t.Fatal("current session")
	}
	if b.installAidLocked(&aidSnapshot{actor: a.actor, asOf: now.Add(-1)}, b.actor, r) || a.actor.standing.saved != m {
		t.Fatal("stale snapshot")
	}
	b.game.server.ID = 2
	if b.game.aidMemoryEnabled() {
		t.Fatal("wrong world")
	}
	b.game.server.ID = 1
	old := a.actor
	a.leave()
	if b.installAidLocked(m, b.actor, r) || b.witness.links[weak.Make(old)].aids != 0 {
		t.Fatal("logout")
	}
	t.Setenv(aidMemoryFlag, "")
	if b.game.aidMemoryEnabled() {
		t.Fatal("disabled")
	}
}

func testBartzAidStorage(t *testing.T, g *Game) {
	t.Helper()
	standingSettings(t)
	t.Setenv(aidMemoryFlag, "1")
	t.Setenv(rumorsFlag, "1")
	runWitnessStorage(t, g, func(a, b *play) {
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		h, bot := a.actor, b.actor
		rows, err := g.q.LoadBotAid(ctx, storage.LoadBotAidParams{Helper: h.id, PlayerOwner: h.owner, AsOf: time.Now()})
		must(err)
		if len(rows) != 1 || rows[0].Witness != bot.id || rows[0].Aids != 1 || rows[0].Trust != 5 || len(h.standing.tales) != 1 {
			t.Fatal("missing direct aid", rows)
		}
		if err := goose.DownToContext(ctx, g.db, "migrations", 72); err == nil || !strings.Contains(err.Error(), "Archive bot aid history before downgrade") {
			t.Fatal("unprotected downgrade", err)
		}
		// Goose commits each newer downgrade before the guard at 073.
		// Restore the full schema in this disposable cluster before a new login.
		must(goose.UpContext(ctx, g.db, "migrations"))
		var saved int
		must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM public.bot_aid_memory WHERE helper=$1 AND witness=$2 AND cast_ns=$3", h.id, bot.id, rows[0].CastNs).Scan(&saved))
		if saved != 1 {
			t.Fatal("aid receipt lost across guarded downgrade", saved)
		}
		event := time.Unix(0, rows[0].CastNs)
		if b.saveAid(h, bot, event, 5) != nil {
			t.Fatal("duplicate")
		}
		exec := func(sql string, args ...any) { t.Helper(); _, err := g.db.ExecContext(ctx, sql, args...); must(err) }
		exec("UPDATE public.bot_aid_memory SET helped_at=helped_at-interval '2 minutes' WHERE helper=$1", h.id)
		if b.saveAid(h, bot, event, 5) != nil {
			t.Fatal("replayed after cooldown")
		}
		a.leave()
		b.leave()
		g2 := &Game{gamePack: g.gamePack, server: g.server, db: g.db, q: storage.New(g.db), active: map[string]bool{}, pending: map[string]pass{}, reference: g.reference}
		login := func(owner string, slot int32, worldBot bool) *play {
			t.Helper()
			s := &play{ctx: ctx, game: g2, user: owner, worldBot: worldBot, stream: &stream{Conn: &packetSink{}}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(slot)))
			must(s.process(ctx, packet{3}))
			s.publishPeer()
			return s
		}
		user := login(h.owner, 0, false)
		defer user.leave()
		hunter := login(bot.owner, 0, true)
		defer hunter.leave()
		if user.actor == h || hunter.actor == bot || user.actor.standing == nil || len(user.actor.standing.tales) != 0 {
			t.Fatal("session or rumor carried over")
		}
		must(user.process(ctx, packet{0x38}.text("Помнишь меня?").ints(2).text(hunter.actor.name)))
		must(hunter.socialTick())
		standingPacket(t, user, hunter, "Норм сыгрались (5). Случаев помощи: 1.")
		user.leave()
		at := position(hunter.selected)
		exec(`WITH other AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
  VALUES ($1,1,'Another',15,0,0,0,0,$2,$3,$4) RETURNING object_id)
  INSERT INTO interlude_bags(character_id) SELECT object_id FROM other`, h.owner, at.x+30, at.y, at.z)
		alt := login(h.owner, 1, false)
		defer alt.leave()
		if _, n := hunter.actor.standingHelpLocked(alt.actor, time.Now()); n != 0 || alt.actor.id == h.id {
			t.Fatal("cross-slot")
		}
		for _, at := range []time.Time{time.Now().Add(time.Hour), time.Now().Add(-aidMemoryTTL)} {
			exec("UPDATE public.bot_aid_memory SET helped_at=$1 WHERE helper=$2", at, h.id)
			if m := readAid(ctx, g2.q, h, time.Now()); m == nil || len(m.links) != 0 {
				t.Fatal("invalid date", at)
			}
		}
		exec("DELETE FROM interlude_characters WHERE object_id=$1 AND owner_name='witness'", h.id)
		var count int
		must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM public.bot_aid_memory WHERE helper=$1", h.id).Scan(&count))
		if count != 0 {
			t.Fatal("missing cascade")
		}
		t.Log("CT0 direct aid restored in a fresh Game; no rumors, replay, cross-slot memory, future or expired rows")
	})
}
