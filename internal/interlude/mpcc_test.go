package interlude

import (
	"database/sql"
	"os"
	"testing"

	"l2solo/internal/storage"
)

func TestCommandChannelRights(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rights storage.MPCCRightsRow
		want   bool
	}{
		{"leader4", storage.MPCCRightsRow{ClanLeader: true, ClanLevel: 4}, false},
		{"leader5", storage.MPCCRightsRow{ClanLeader: true, ClanLevel: 5}, true},
		{"guide", storage.MPCCRightsRow{Guide: true}, true},
		{"member5", storage.MPCCRightsRow{ClanLevel: 5, Imperium: true}, false},
		{"rank4", storage.MPCCRightsRow{ClanLevel: 7, Imperium: true}, false},
		{"rank5", storage.MPCCRightsRow{ClanLevel: 8, Imperium: true}, true},
		{"missingSkill", storage.MPCCRightsRow{ClanLevel: 8}, false},
		{"noble", storage.MPCCRightsRow{Noble: true, Imperium: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if canInviteMPCC(tc.rights) != tc.want {
				t.Fatal(tc.rights)
			}
		})
	}
}

func TestCommandChannelPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_MPCC_DB")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(stmt string) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO player_accounts(username,password_hash) VALUES ('mpcc','unused');
 INSERT INTO interlude_characters(object_id,owner_name,slot,name,class_id,sex,hair,color,face) OVERRIDING SYSTEM VALUE
 SELECT i,'mpcc',i-1,'Member'||i,0,0,0,0,0 FROM generate_series(1,6) i;
 INSERT INTO interlude_clans VALUES(1,'First',4),(2,'Second',5);
 INSERT INTO interlude_members VALUES(1,1),(2,2);
 INSERT INTO interlude_bags VALUES(1),(2),(3)`)
	a, b := peerPair(t)
	g := a.game
	g.q = storage.New(tx)
	for _, s := range []*play{a, b} {
		s.user, s.selected.OwnerName, s.actor.owner = "mpcc", "mpcc", "mpcc"
	}
	join := func(id int32, name string) *play {
		s := &play{inside: true, game: g, selected: &character{Name: name, ObjectID: id, OwnerName: "mpcc"}, stream: &stream{Conn: &packetSink{}}}
		s.user = "mpcc"
		s.enter()
		t.Cleanup(s.leave)
		return s
	}
	c, d, e, f := join(3, "Three"), join(4, "Four"), join(5, "Five"), join(6, "Six")
	send := func(s *play, p packet) {
		t.Helper()
		if err := s.process(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]*play{{a, b}, {c, d}, {e, f}} {
		send(pair[0], packet{0x29}.text(pair[1].actor.name).ints(1))
		send(pair[1], packet{0x2a}.ints(1))
	}
	invite := func(from, target, leader *play, want bool) {
		t.Helper()
		send(from, packet{0xd0}.short(13).text(target.actor.name))
		i := leader.actor.invite
		if (i != nil) != want || i != nil && (i.leader != from.actor || i.guest != leader.actor) {
			t.Fatalf("%s -> %s want invite %v, got %v", from.actor.name, target.actor.name, want, i)
		}
	}
	answer := func(s *play, v int32) { send(s, packet{0xd0}.short(14).ints(v)) }
	invite(a, d, c, false)
	invite(b, d, c, false)
	exec("UPDATE interlude_clans SET rank=5 WHERE leader=1")
	invite(a, d, c, true)
	old := c.actor.invite
	invite(a, d, c, true)
	if c.actor.invite != old {
		t.Fatal("duplicate replaced pending request")
	}
	answer(c, 0)
	if a.actor.invite != nil || c.actor.cc != nil {
		t.Fatal("decline")
	}
	invite(a, d, c, true)
	exec("UPDATE interlude_clans SET rank=4 WHERE leader=1")
	answer(c, 1)
	if a.actor.cc != nil || c.actor.invite != nil {
		t.Fatal("revoked leader")
	}
	exec("UPDATE interlude_clans SET rank=5 WHERE leader=1")
	invite(a, d, c, true)
	answer(c, 1)
	if a.actor.cc == nil || d.actor.cc != a.actor.cc {
		t.Fatal("clan leader join")
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(3,8871,1)")
	invite(c, f, e, false)
	invite(a, f, e, true)
	send(a, packet{0xd0}.short(4).text("Two"))
	answer(e, 1)
	if e.actor.cc != nil {
		t.Fatal("transfer kept invitation")
	}
	invite(a, f, e, false)
	exec("INSERT INTO interlude_training VALUES(2,391,1)")
	invite(b, f, e, true)
	answer(e, 0)
	exec("UPDATE interlude_members SET clan=1 WHERE member=2; DELETE FROM interlude_clans WHERE leader=2; UPDATE interlude_clans SET rank=7,imperium=true WHERE leader=1")
	invite(b, f, e, false)
	exec("UPDATE interlude_clans SET rank=8 WHERE leader=1")
	invite(b, f, e, true)
	exec("UPDATE interlude_clans SET reputation=-1 WHERE leader=1")
	answer(e, 1)
	if e.actor.cc != nil {
		t.Fatal("revoked skill")
	}
	invite(b, f, e, false)
	exec("DELETE FROM interlude_training WHERE character_id=2; UPDATE interlude_clans SET reputation=0 WHERE leader=1")
	invite(b, f, e, true)
	answer(e, 1)
	if e.actor.cc == nil || e.actor.cc != a.actor.cc {
		t.Fatal("imperium expansion")
	}
	send(e, packet{0xaa}.ints(96))
	if e.actor.cc != nil || a.actor.cc == nil {
		t.Fatal("exit")
	}
	exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES(2,247,-1); UPDATE interlude_clans SET rank=5 WHERE leader=1")
	invite(b, f, e, true)
	exec("INSERT INTO interlude_training VALUES(2,391,1); DELETE FROM interlude_members WHERE member=2")
	answer(e, 1)
	if e.actor.cc != nil {
		t.Fatal("left clan while pending")
	}
	invite(b, f, e, false)
	exec("INSERT INTO interlude_clans(leader,name,rank) VALUES(3,'Third',8); INSERT INTO interlude_members VALUES(3,3),(2,3)")
	invite(b, f, e, false)
	exec("UPDATE interlude_members SET clan=1 WHERE member=2")
	invite(b, f, e, true)
	answer(e, 0)
	exec("DELETE FROM interlude_members WHERE member=2; DELETE FROM interlude_quests WHERE character_id=2; INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(2,8871,1)")
	invite(b, f, e, true)
	exec("DELETE FROM interlude_items WHERE character_id=2")
	answer(e, 1)
	if e.actor.cc != nil {
		t.Fatal("lost guide")
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(2,8871,1)")
	invite(b, f, e, true)
	answer(e, 1)
	var qty int
	if err := tx.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE character_id=2 AND item_id=8871").Scan(&qty); err != nil || qty != 1 || e.actor.cc == nil {
		t.Fatal("guide", qty, err)
	}
	e.leave()
	if f.actor.cc != nil || a.actor.cc == nil {
		t.Fatal("disconnect")
	}
	c.leave()
	if a.actor.cc != nil {
		t.Fatal("last group retained channel")
	}
}
