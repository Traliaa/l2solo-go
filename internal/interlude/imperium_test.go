package interlude

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	"l2solo/internal/storage"
)

func TestCommandChannelPledgeTraining(t *testing.T) {
	dsn := os.Getenv("TEST_MPCC_DB")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	// Session-local copies allow the actual exchange to commit and reload bags.
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(stmt string) { t.Helper(); _, err := db.ExecContext(ctx, stmt); must(err) }
	for _, name := range []string{"characters", "items", "members", "clans", "quests", "training", "alliances", "ally_crests"} {
		exec("CREATE TEMP TABLE interlude_" + name + " (LIKE public.interlude_" + name + " INCLUDING ALL)")
	}
	exec(`INSERT INTO interlude_characters(object_id,owner_name,slot,name,class_id,sex,hair,color,face) OVERRIDING SYSTEM VALUE VALUES (1,'one',0,'One',0,0,0,0,0),(2,'two',0,'Two',0,0,0,0,0);
 INSERT INTO interlude_clans(leader,name,rank) VALUES(1,'First',5);
 INSERT INTO interlude_members VALUES(1,1),(2,1);
 INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES(2,247,-1)`)
	a, b := peerPair(t)
	g := a.game
	g.db, g.q = db, storage.New(db)
	g.kits = map[int32]json.RawMessage{}
	g.defs = itemDefs{8176: {stackable: true}}
	g.nobleSkills = []skillDefinition{{ID: 1325}}
	for s, user := range map[*play]string{a: "one", b: "two"} {
		s.ctx, s.user, s.selected.OwnerName, s.actor.owner = ctx, user, user, user
		must(s.resumeClan())
	}
	rights := func(want bool) {
		t.Helper()
		r, err := g.q.MPCCRights(ctx, storage.MPCCRightsParams{OwnerName: "two", ObjectID: 2})
		must(err)
		if canInviteMPCC(r) != want {
			t.Fatal("member rights", r)
		}
	}
	n := &npc{id: 99999, data: &npcData{Type: "VillageMasterFighter"}, point: position(a.selected)}
	a.visible = map[int32]*npc{n.id: n}
	a.target = n.id
	must(a.showPage(n, a.clanMenu("<html><body></body></html>")))
	open := packet{0x21}.text("npc_99999_learn_clan_skills")
	learn := packet{0x6c}.ints(391, 1, 2)
	must(a.process(ctx, learn))
	must(a.process(ctx, open))
	must(a.process(ctx, packet{0x6b}.ints(391, 1, 2)))
	frames := peerPackets(t, a, 15, 37, 37, 0x8a, 0x8b)
	if !bytes.Equal(frames[3], packet{0x8a}.ints(2, 1, 391, 1, 1, 0, 1)) || !bytes.Equal(frames[4], packet{0x8b}.ints(391, 1, 0, 2, 1, 99, 8176, 1, 0, 50)) {
		t.Fatal("pledge lesson")
	}
	must(a.process(ctx, learn))
	rights(false)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES(1,8176,2)")
	must(a.loadBags(ctx))
	for _, stmt := range []string{"UPDATE interlude_clans SET rank=4", "UPDATE interlude_clans SET rank=5,reputation=-1"} {
		exec(stmt)
		must(a.process(ctx, learn))
		rights(false)
	}
	exec(`INSERT INTO interlude_alliances(leader,name) VALUES(1,'Team');
 INSERT INTO interlude_ally_crests(leader,crest_id,image) VALUES(1,73,decode('aa','hex'));
 UPDATE interlude_clans SET reputation=321,alliance=1`)
	must(a.process(ctx, learn))
	must(a.process(ctx, learn))
	must(a.process(ctx, open))
	must(a.process(ctx, learn))
	rights(true)
	// Learning must preserve reputation and the alliance crest.
	live, err := g.q.LiveClan(ctx, 2)
	must(err)
	if !live.Imperium || live.Reputation != 321 || live.Alliance != 1 || live.AllyCrestID != 73 {
		t.Fatal("merged LiveClan projection", live)
	}
	roster, err := b.rosterPackets()
	must(err)
	if len(roster) == 0 || !bytes.Contains(roster[0], packet{}.text("First").text("One").ints(0, 5, 0, 0, 0, 321, 0, 0, 1).text("Team").ints(73, 0, 2)) {
		t.Fatal("clan reputation or alliance crest missing from roster")
	}
	must(a.loadBags(ctx))
	if a.count(8176) != 1 {
		t.Fatal("expected exactly one crystal spent")
	}
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_training").Scan(&count))
	if count != 0 {
		t.Fatal("personal skill persisted")
	}
	select {
	case msg := <-b.inbox:
		if !bytes.Equal(msg, imperiumList()) {
			t.Fatal(msg)
		}
	default:
		t.Fatal("missing clan update")
	}
	b.leave()
	b.enter()
	must(b.resumeClan())
	frames = peerPackets(t, b, 0xfe)
	if !bytes.Equal(frames[0], imperiumList()) {
		t.Fatal("relogin")
	}
	rights(true)
	must(b.process(ctx, packet{0x26}))
	rights(false)
}
