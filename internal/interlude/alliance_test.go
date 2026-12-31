package interlude

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestAllianceWorld(t *testing.T) {
	root := os.Getenv("TEST_DESTINY")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	if _, err := os.Stat(filepath.Join(root, "data/scripts/village_master/AllianceMaster/9001-01.htm")); os.IsNotExist(err) {
		t.Skip("requires AllianceMaster")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pack, err := loadGamePack(root, "")
	must(err)
	pack.geo, err = parseRegion(flatMap(0))
	must(err)
	ctx, _, db, ca := quest404Database(t)
	db.SetMaxOpenConns(5)
	g := &Game{gamePack: pack, db: db, q: storage.New(db), olympiadLimit: -1}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
	keys := []characterKey{ca}
	for range 4 {
		_, _, _, key := quest404Database(t)
		keys = append(keys, key)
	}
	t.Cleanup(func() {
		for _, table := range []string{"interlude_alliances", "interlude_members", "interlude_clans"} {
			col := "leader"
			if table == "interlude_members" {
				col = "member"
			}
			for _, k := range keys {
				_, e := db.ExecContext(context.Background(), "DELETE FROM "+table+" WHERE "+col+"=$1", k.id)
				must(e)
			}
		}
	})
	for i, k := range keys {
		exec("UPDATE interlude_characters SET xp=$2,pos_x=$3,pos_y=$4,pos_z=0,sp=2500000 WHERE object_id=$1", k.id, pack.experience.ToLevel[76], regionX+8, regionY+8)
		clan := k.id
		if i == 4 {
			clan = ca.id
		} else {
			exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,$2,$3)", k.id, []string{"Dawn", "Dusk", "Noon", "Night"}[i], []int{4, 0, 1, 2}[i])
		}
		exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", k.id, clan)
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3870,1)", ca.id)
	login := func(k characterKey) *play {
		s := &play{game: g, ctx: ctx, user: k.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		t.Cleanup(func() {
			if s.actor != nil {
				s.leave()
			}
		})
		s.publishPeer()
		s.Conn.(*packetSink).buf.Reset()
		return s
	}
	a, b, c, d, member := login(ca), login(keys[1]), login(keys[2]), login(keys[3]), login(keys[4])
	send := func(s *play, p packet) { t.Helper(); s.Conn.(*packetSink).buf.Reset(); must(s.process(ctx, p)) }
	var master *npc
	for _, cell := range pack.npcs {
		for _, n := range cell {
			if subclassTeacher(n) != 0 && hasBypass(n.data.pages[0], "Script AllianceMaster") && (master == nil || n.id < master.id) {
				master = &npc{id: n.id, data: n.data, point: position(a.selected)}
			}
		}
	}
	if master == nil {
		t.Fatal("no loaded AllianceMaster")
	}
	createCmd := fmt.Sprintf("npc_%d_create_ally DawnTeam", master.id)
	open := func(s *play) { s.visible[master.id] = master; s.target = master.id; must(s.talk(master, 0)) }
	click := func(s *play, cmd string) { send(s, packet{0x21}.text(cmd)) }
	create := func(s *play) {
		open(s)
		click(s, "Script AllianceMaster")
		click(s, "Script AllianceMaster 9001-02.htm")
		if !strings.Contains(s.page, "_create_ally $name") {
			t.Fatal("missing original creation page")
		}
		click(s, createCmd)
	}
	create(a)
	peerPackets(t, a, 37)
	open(a)
	click(a, "ClanRaise 4")
	if a.actor.clan.rank != 5 || a.selected.Sp != 0 || a.count(3870) != 0 {
		t.Fatal("level 5", a.actor.clan, a.selected.Sp)
	}
	create(member)
	peerPackets(t, member, 37)
	click(a, createCmd)
	peerPackets(t, a, 37)
	// Do not adopt a numeric alliance already used by the siege system.
	exec("UPDATE interlude_clans SET alliance=$1 WHERE leader=$2", ca.id, d.actor.id)
	create(a)
	peerPackets(t, a, 37)
	legacy, e := g.q.LiveClan(ctx, d.actor.id)
	must(e)
	if legacy.Alliance != ca.id {
		t.Fatal("changed legacy alliance")
	}
	exec("UPDATE interlude_clans SET alliance=0 WHERE leader=$1", d.actor.id)
	// Fail the second statement after inserting the name, on this fixture only.
	constraint := fmt.Sprintf("ally_fixture_%d", ca.id)
	exec(fmt.Sprintf("ALTER TABLE interlude_clans ADD CONSTRAINT %s CHECK (leader<>%d OR alliance=0)", constraint, ca.id))
	err = a.commitAlliance(a.actor, "DawnTeam")
	exec("ALTER TABLE interlude_clans DROP CONSTRAINT " + constraint)
	if err == nil || a.actor.allyID.Load() != 0 {
		t.Fatal("partial alliance after database error")
	}
	create(a)
	if a.actor.allyID.Load() != ca.id || member.actor.allyID.Load() != ca.id {
		t.Fatal("found alliance")
	}
	member.Conn.(*packetSink).buf.Reset()
	must(member.socialTick())
	if member.Conn.(*packetSink).buf.Len() == 0 {
		t.Fatal("missing online member refresh")
	}
	crestID := func(s *play) int32 {
		_, id := s.actor.allyID.snapshot()
		return id
	}
	fetch := func(s *play, id int32, want []byte) {
		t.Helper()
		send(s, packet{0x88}.ints(id))
		if got := peerPackets(t, s, 0xae)[0]; !bytes.Equal(got, allyCrestPacket(id, want)) {
			t.Fatalf("crest %d: %x", id, got)
		}
	}
	image := bytes.Repeat([]byte{0xb3}, 192)
	upload := append(packet{0x87}.ints(192), image...)
	send(a, upload)
	first := crestID(a)
	if first <= 0 || crestID(member) != first {
		t.Fatal("crest publication")
	}
	frames := peerPackets(t, a, 4, 0x53)
	identity := packet{}.ints(ca.id, 0, ca.id, first)
	if !bytes.Contains(frames[0], identity) || !bytes.Contains(frames[1], packet{}.ints(ca.id).text("DawnTeam").ints(first, 0, 2)) {
		t.Fatal("missing crest in user info or roster")
	}
	must(member.socialTick())
	if !bytes.Contains(member.actor.view.Load().info(member.actor.id), identity) {
		t.Fatal("observer missing crest")
	}
	fetch(b, first, image)
	send(a, packet{0x87}.ints(0).bytes(1))
	peerPackets(t, a, 37)
	fetch(b, first, image)
	invite := func(target *play) { send(a, packet{0x82}.ints(target.actor.id)) }
	answer := func(yes int32) { send(b, packet{0x83}.ints(yes)) }
	send(member, packet{0x82}.ints(b.actor.id))
	peerPackets(t, member, 37)
	send(a, packet{0x82}.ints(b.actor.id, 0))
	peerPackets(t, a, 37)
	invite(b)
	invite(b)
	peerPackets(t, a, 37)
	must(b.socialTick())
	ask := peerPackets(t, b, 0xa8)[0]
	if string(ask) != string(packet{0xa8}.ints(a.actor.id).text("DawnTeam")) {
		t.Fatal("wrong offer")
	}
	answer(2)
	peerPackets(t, b, 37)
	answer(0)
	peerPackets(t, b, 0x64)
	answer(1)
	peerPackets(t, b, 37)
	invite(b)
	b.actor.allyInvite.until = time.Now().Add(-time.Second)
	answer(1)
	peerPackets(t, b, 37)
	invite(b)
	answer(1)
	if b.actor.allyID.Load() != ca.id || crestID(b) != first {
		t.Fatal("acceptance")
	}
	answer(1)
	peerPackets(t, b, 37)
	b.leave()
	b = login(keys[1])
	if crestID(b) != first {
		t.Fatal("crest lost on relogin")
	}
	send(b, packet{0x8e})
	info := peerPackets(t, b, 0xb4)[0]
	name, tail := readText(info[1:], 16)
	if name != "DawnTeam" || le.Uint32(tail) != 3 || le.Uint32(tail[4:]) != 3 || b.actor.allyID.Load() != ca.id {
		t.Fatal("relogin", info)
	}
	send(member, packet{0x38}.text("hello").ints(9))
	must(b.socialTick())
	chat := peerPackets(t, b, 0x4a)[0]
	if string(chat) != string(packet{0x4a}.ints(member.actor.id, 9).text(member.actor.name).text("hello")) || len(c.inbox) != 0 || len(d.inbox) != 0 {
		t.Fatal("alliance chat")
	}
	send(d, packet{0x38}.text("outsider").ints(9))
	peerPackets(t, d, 37)
	results := make(chan error, 2)
	for _, s := range []*play{c, d} {
		go func() { results <- s.commitAlliance(a.actor, "") }()
	}
	must(<-results)
	must(<-results)
	if (c.actor.allyID.Load() == ca.id) == (d.actor.allyID.Load() == ca.id) {
		t.Fatal("last slot race")
	}
	rows, err := g.q.AllianceMembers(ctx, ca.id)
	must(err)
	if len(rows) != 4 {
		t.Fatal("unexpected member count", len(rows))
	}

	// Continue with the same three-clan alliance. The winner of the last
	// slot is intentionally nondeterministic.
	joined, outside := c, d
	if joined.actor.allyID.Load() == 0 {
		joined, outside = outside, joined
	}
	refused := func(s *play, cmd packet, want int32) {
		t.Helper()
		send(s, cmd)
		msg := peerPackets(t, s, 0x64)[0]
		if len(msg) < 9 || int32(le.Uint32(msg[1:])) != want {
			t.Fatal("unexpected refusal", msg, want)
		}
	}
	penalty := func(id, kind int32) {
		t.Helper()
		var got int32
		var end time.Time
		must(db.QueryRowContext(ctx, "SELECT kind,expires_at FROM interlude_ally_penalties WHERE clan=$1", id).Scan(&got, &end))
		delta := end.Sub(allyPenaltyEnd(time.Now(), kind))
		if got != kind || delta > time.Second || delta < -10*time.Second {
			t.Fatal("wrong penalty", id, got, end)
		}
	}
	expire := func(id int32) {
		exec("UPDATE interlude_ally_penalties SET expires_at=statement_timestamp() WHERE clan=$1", id)
	}
	refused(member, upload, 464)
	refused(b, packet{0x87}.ints(0), 464)
	refused(a, packet{0x87}.ints(193), 476)
	fetch(outside, first, image)
	send(a, upload)
	second := crestID(a)
	if second <= first || crestID(b) != second || crestID(joined) != second || crestID(outside) != 0 {
		t.Fatal("replacement scope")
	}
	fetch(outside, first, nil)
	fetch(outside, second, image)
	send(a, packet{0x87}.ints(0))
	if crestID(a) != 0 || crestID(b) != 0 {
		t.Fatal("failed to remove crest")
	}
	fetch(outside, second, nil)
	send(a, upload)
	last := crestID(a)
	if last <= second {
		t.Fatal("client cache id reused")
	}
	refused(a, packet{0x84}, 471)
	refused(b, packet{0x86}, 464)
	refused(member, packet{0x84}, 470)
	refused(a, packet{0x85}.text(outside.actor.clan.name), 473)
	refused(a, packet{0x85}.text("Dawn"), 471)
	for _, cmd := range []packet{{0x84, 0}, {0x86, 0}, {0x85}, packet{0x85}.text("Dusk").bytes(1)} {
		send(a, cmd)
		peerPackets(t, a, 37)
	}
	// Opposing sides may still leave and expel. The castle owner inside
	// the active zone cannot dissolve, even before a combat tick.
	field, err := g.BeginNobleField(CastleField{
		Inside:    func(int32, int32, int32) bool { return true },
		Attackers: map[int32]bool{b.actor.id: true, joined.actor.id: true},
		Defenders: map[int32]bool{ca.id: true},
	}, map[int32]NobleRole{
		ca.id:           {Clan: ca.id, Leader: true},
		b.actor.id:      {Clan: b.actor.id, Leader: true},
		joined.actor.id: {Clan: joined.actor.id, Leader: true},
	})
	must(err)
	field.lord = ca.id
	refused(a, packet{0x86}, 722)
	refused(b, packet{0x86}, 464)
	send(b, packet{0x84})
	if crestID(b) != 0 || crestID(a) != last {
		t.Fatal("departure crest scope")
	}
	if b.actor.allyID.Load() != 0 {
		t.Fatal("still allied after withdrawal")
	}
	penalty(b.actor.id, allyLeft)
	refused(b, packet{0x84}, 465)
	b.leave()
	b = login(keys[1])
	if b.actor.allyID.Load() != 0 {
		t.Fatal("withdrawal lost on login")
	}
	var notice allyLeftNotice
	if !errors.As(a.offerAlliance(b.actor.id), &notice) || notice.clan != "Dusk" {
		t.Fatal("withdrawn clan reinvited")
	}
	expire(b.actor.id)
	must(a.offerAlliance(b.actor.id))
	send(a, packet{0x85}.text(strings.ToLower(joined.actor.clan.name)))
	if crestID(joined) != 0 || crestID(a) != last || joined.actor.allyID.Load() != 0 || b.actor.allyInvite != nil {
		t.Fatal("expulsion or invite cancellation")
	}
	refused(a, packet{0x85}.text(joined.actor.clan.name), 473)
	field.End()
	penalty(joined.actor.id, allyExpelled)
	penalty(ca.id, allyExpeller)
	if a.offerAlliance(b.actor.id) != allyRefusal(467) {
		t.Fatal("founder accepted too early")
	}
	expire(ca.id)
	if a.offerAlliance(joined.actor.id) != allyRefusal(468) {
		t.Fatal("expelled clan reinvited")
	}
	must(a.offerAlliance(b.actor.id))
	answer(1)
	if b.actor.allyID.Load() != ca.id {
		t.Fatal("expired penalty blocked rejoin")
	}
	a.leave()
	a = login(ca)
	oldMap, oldCurrent, oldNext := g.gludio, g.siege.current, g.siege.next
	g.gludio = allySiegeFixture(position(a.selected))
	g.siege.next = time.Now().Add(time.Hour)
	active := &NobleField{active: true, castle: CastleField{
		Inside: insideAreas(g.gludio.Zone), Attackers: map[int32]bool{b.actor.id: true}, Defenders: map[int32]bool{ca.id: true},
	}}
	active.lord = ca.id
	g.siege.current = active
	if a.battlefield != nil {
		t.Fatal("expected a fresh session")
	}
	for range 2 {
		refused(a, packet{0x86}, 722)
	}
	if a.actor.allyID.Load() != ca.id || crestID(a) != last || crestID(b) != last {
		t.Fatal("rejected dissolution changed alliance")
	}
	if _, e := g.q.ActiveAllyPenalty(ctx, ca.id); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("rejected dissolution penalized founder", e)
	}
	dissolve := func() {
		if pack.alliancePages[3] != "" {
			open(a)
			click(a, "Script AllianceMaster")
			click(a, "Script AllianceMaster 9001-03.htm")
			click(a, fmt.Sprintf("npc_%d_dissolve_ally", master.id))
		} else {
			send(a, packet{0x86})
		}
	}
	if pack.alliancePages[3] != "" {
		dissolve()
		if got := peerPackets(t, a, 0x64)[0]; len(got) < 9 || le.Uint32(got[1:]) != 722 {
			t.Fatal("NPC bypassed siege zone", got)
		}
	}
	// The leader leaves the zone while the other clan remains inside.
	a.selected.PosZ += 2
	dissolve()
	a.selected.PosZ -= 2
	g.gludio, g.siege.current, g.siege.next = oldMap, oldCurrent, oldNext
	for _, s := range []*play{a, member, b} {
		if s.actor.allyID.Load() != 0 || crestID(s) != 0 {
			t.Fatal("dissolution not published")
		}
	}
	fetch(outside, last, nil)
	penalty(ca.id, allyDissolved)
	if _, err := g.q.ActiveAllyPenalty(ctx, b.actor.id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("member penalized on dissolution", err)
	}
	penalty(joined.actor.id, allyExpelled)
	refused(a, packet{0x86}, 465)
	refused(member, packet{0x86}, 464)
	refused(member, packet{0x86, 0}, 37)
	create(a)
	if a.actor.allyID.Load() != 0 {
		t.Fatal("recreated too early")
	}
	expire(ca.id)
	create(a)
	if a.actor.allyID.Load() != ca.id {
		t.Fatal("name not released")
	}
	before := len(b.inbox)
	send(member, packet{0x38}.text("new team").ints(9))
	if len(b.inbox) != before {
		t.Fatal("former member received chat")
	}
}
