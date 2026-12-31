package interlude

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestAcademyClanMenuAndInvitation(t *testing.T) {
	g := &Game{}
	g.dwarves = &dwarfPack{academyLink: `<a action="bypass Script ClanMaster 9000-12a.htm">`, pages: map[int32]map[string]string{118: {}}}
	leader := &participant{id: 1, clan: clanRecord{id: 1, leader: true, rank: 4, name: "Dawn"}}
	pupil := &participant{id: 2}
	g.chat = map[*participant]chan packet{pupil: make(chan packet, 1)}
	s := &play{game: g}
	s.actor = leader
	menu := func() string { return s.clanMenu("<body></body>") }
	invite := func() bool { return g.socialLocked(leader, packet{0x24}.ints(pupil.id, -1), time.Unix(1, 0)) }
	pupil.view.Store(&peerView{level: 40, peerLook: peerLook{class: 15}})
	if !hasBypass(menu(), "ClanRaise 4") || hasBypass(menu(), academyOpen) || invite() {
		t.Fatal("rank 4")
	}
	leader.clan.rank = 5
	if hasBypass(menu(), "ClanRaise 5") || !hasBypass(menu(), academyOpen) {
		t.Fatal("rank 5")
	}
	leader.clan.leader = false
	if hasBypass(menu(), academyOpen) || invite() {
		t.Fatal("non-leader")
	}
	leader.clan.leader = true
	for _, v := range []*peerView{nil, {level: 41, peerLook: peerLook{class: 15}}, {level: 40, peerLook: peerLook{class: 16}}} {
		pupil.view.Store(v)
		if invite() {
			t.Fatal("invalid invitation", v)
		}
	}
	pupil.view.Store(&peerView{level: 40, peerLook: peerLook{class: 15}})
	if !invite() || !pupil.clanInvite.academy || invite() {
		t.Fatal("academy invitation")
	}
}

// Requires a disposable quest database with 074 and the private CT0 pack.
func TestAcademyPromotionAndSponsor(t *testing.T) {
	testAcademyPath(t, false)
}

// The two clan trials start at their final hand-ins. From those hand-ins
// through the apprentice reward, use the normal session handlers.
func TestClanProofAcademyChain(t *testing.T) {
	testAcademyPath(t, true)
}

func testAcademyPath(t *testing.T, proofs bool) {
	t.Helper()
	root := os.Getenv("TEST_DESTINY")
	if root == "" || os.Getenv("TEST_QUEST404_DB") == "" {
		t.Skip("requires private pack and disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pack, err := loadGamePack(root, "")
	must(err)
	if pack.dwarves == nil || pack.dwarves.pages[118] == nil {
		t.Fatal("missing academy quest")
	}
	found := false
	for _, cell := range pack.npcs {
		for _, mob := range cell {
			if mob.data.ID != 18001 {
				continue
			}
			for _, drop := range mob.data.roll(60, func() float64 { return 0 }) {
				if drop.ID == 1419 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("missing Blood Queen or Blood Mark")
	}
	pack.geo, err = parseRegion(flatMap(0))
	must(err)
	ctx, _, db, leader := quest404Database(t)
	_, _, _, pupil := quest404Database(t)
	g := &Game{gamePack: pack, db: db, q: storage.New(db), olympiadLimit: -1}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	t.Cleanup(func() {
		for _, stmt := range []string{"DELETE FROM interlude_members WHERE clan=$1", "DELETE FROM interlude_clans WHERE leader=$1"} {
			if _, err := db.ExecContext(context.Background(), stmt, leader.id); err != nil {
				t.Error(err)
			}
		}
	})
	exec("UPDATE interlude_characters SET xp=$1,pos_x=$2,pos_y=$3,pos_z=0,sp=0 WHERE object_id IN ($4,$5)", pack.experience.ToLevel[20], regionX+8, regionY+8, leader.id, pupil.id)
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
		return s
	}
	a := login(leader)
	n := &npc{id: 99999, data: &npcData{Type: "VillageMasterFighter", pages: map[int]string{0: "<html><body></body></html>"}}, point: position(a.selected)}
	a.visible[n.id] = n
	a.target = n.id
	open := func() { a.visible[n.id] = n; a.target = n.id; must(a.talk(n, 0)) }
	visit := func(s *play, id int32) {
		t.Helper()
		for _, cell := range pack.npcs {
			for _, mob := range cell {
				if mob.data.ID != id {
					continue
				}
				local := &npc{id: mob.id, data: mob.data, point: position(s.selected)}
				s.visible[local.id] = local
				s.target = local.id
				must(s.talk(local, 0))
				if !hasBypass(s.page, "Script") {
					t.Fatal("missing Script", id)
				}
				must(s.process(ctx, packet{0x21}.text("Script")))
				return
			}
		}
		t.Fatal("missing NPC", id)
	}
	click := func(cmd string) { must(a.process(ctx, packet{0x21}.text(cmd))) }
	open()
	click(fmt.Sprintf("ClanCreate C%d", leader.id))
	check := func(rank, sp, item, amount int32) {
		t.Helper()
		var r, v, count int32
		must(db.QueryRowContext(ctx, `SELECT c.rank,p.sp,(SELECT coalesce(sum(quantity),0) FROM interlude_items WHERE character_id=c.leader AND item_id=$2)
 FROM interlude_clans c JOIN interlude_characters p ON p.object_id=c.leader WHERE c.leader=$1`, leader.id, item).Scan(&r, &v, &count))
		if r != rank || v != sp || count != amount || a.actor.clan.rank != rank || a.selected.Sp != sp || a.count(item) != amount {
			t.Fatal(r, v, count, a.actor.clan.rank, a.selected.Sp, a.count(item))
		}
	}
	// The private patch's Clan.levelUpClan hardcodes these player costs.
	for i, c := range []struct{ sp, item, amount int32 }{
		{20000, 57, 650000}, {100000, 57, 2500000}, {350000, 1419, 1}, {1000000, 3874, 1}, {2500000, 3870, 1},
	} {
		rank := int32(i)
		command := fmt.Sprintf("ClanRaise %d", rank)
		give := func() {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", leader.id, c.item, c.amount)
			must(a.loadBags(ctx))
		}
		remove := func() {
			exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", leader.id, c.item)
			must(a.loadBags(ctx))
		}
		setSP := func(v int32) {
			exec("UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", leader.id, v)
			a.selected.Sp = v
		}
		remove()
		give()
		setSP(c.sp - 1)
		open()
		if !hasBypass(a.page, command) {
			t.Fatal(command)
		}
		click(command)
		check(rank, c.sp-1, c.item, c.amount)
		setSP(c.sp)
		remove()
		open()
		click(command)
		check(rank, c.sp, c.item, 0)
		if proofs && rank >= 3 {
			q, stage, phase, token, npcID, bonus := 501, 4, 6, 3873, int32(30756), int32(120000)
			if rank == 4 {
				q, stage, phase, token, npcID, bonus = 503, 12, 12, 3869, 30760, 250000
			}
			if pack.dwarves.pages[int32(q)] == nil {
				t.Fatal("missing proof pages", q)
			}
			setSP(c.sp - bonus)
			a.leave()
			exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,$2,$3)", leader.id, q, stage)
			exec("INSERT INTO interlude_profession_vars(character_id,quest_id,data) VALUES($1,$2,jsonb_build_object('Phase',$3::integer,'Run',123))", leader.id, q, phase)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", leader.id, token)
			a = login(leader)
			visit(a, npcID)
			if q == 503 {
				const cmd = "Script Q00503_PursuitOfClanAmbition 30760-20.htm"
				if !hasBypass(a.page, cmd) {
					t.Fatal(a.page)
				}
				click(cmd)
				click(cmd)
			}
			a.leave()
			a = login(leader)
			visit(a, npcID)
			check(rank, c.sp, c.item, 1)
			if a.count(int32(token)) != 0 {
				t.Fatal("unspent token", token)
			}
		} else {
			give()
		}
		open()
		click(command)
		click(command)
		check(rank+1, 0, c.item, 0)
	}
	open()
	click(academyOpen)
	create := fmt.Sprintf("npc_%d_create_academy A%d", n.id, leader.id)
	click(create)
	click(create)
	b := login(pupil)
	must(a.process(ctx, packet{0x24}.ints(pupil.id, -1)))
	must(b.process(ctx, packet{0x25}.ints(1)))
	must(b.process(ctx, packet{0x25}.ints(1)))
	if b.actor.clan.id != leader.id {
		t.Fatal("not admitted")
	}
	set := func(s *play, flag int32) {
		must(s.process(ctx, packet{0xd0}.short(0x19).ints(flag).text(b.selected.Name).text(a.selected.Name)))
	}
	partner := func(want int32) {
		id, err := b.oathPartner(ctx, db, false, false)
		must(err)
		if id != want {
			t.Fatal("sponsor", id, want)
		}
	}
	set(b, 1)
	partner(0)
	set(a, 1)
	set(a, 1)
	partner(leader.id)
	b.leave()
	b = login(pupil)
	partner(leader.id)
	if proofs {
		const script = "Script Q00118_ToLeadAndBeLed "
		event := func(s *play, action string) {
			t.Helper()
			if !hasBypass(s.page, script+action) {
				t.Fatal(action, s.page)
			}
			must(s.process(ctx, packet{0x21}.text(script+action)))
		}
		visit(b, 30298)
		event(b, "30298-03.htm")
		kill := func(id int32) {
			t.Helper()
			must(b.dwarfKill(&npc{data: &npcData{ID: id, Type: "Monster"}, point: position(b.selected)}, false))
		}
		for j := range 10 {
			kill(20919 + int32(j%3))
		}
		visit(b, 30298)
		event(b, "30298-05a.html")
		event(b, "30298-05d.html")
		if b.journal[118] != 3 || b.count(8062) != 0 {
			t.Fatal("armor selection")
		}
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1458,1844)", leader.id)
		must(a.loadBags(ctx))
		visit(a, 30298)
		event(a, "30298-10.html")
		click(script + "30298-10.html")
		must(b.syncPartyLoot())
		if a.count(1458) != 922 || b.journal[118] != 6 {
			t.Fatal("crystal payment", a.count(1458), b.journal[118])
		}
		b.leave()
		b = login(pupil)
		visit(b, 30298)
		if b.journal[118] != 7 {
			t.Fatal("paid stage", b.journal[118])
		}
		for range 8 {
			kill(20927)
		}
		visit(b, 30298)
		b.leave()
		b = login(pupil)
		visit(b, 30298)
		if b.journal[118] != -1 || b.count(8063) != 0 {
			t.Fatal("turn-in", b.journal[118])
		}
		for item := int32(7850); item <= 7853; item++ {
			if b.count(item) != 1 {
				t.Fatal("armor", item, b.count(item))
			}
		}
	}
	set(a, 0)
	partner(0)
}

func TestAcademyInvitationLifetime(t *testing.T) {
	leader := &participant{id: 1, clan: clanRecord{id: 1, rank: 5, leader: true}}
	g := &Game{chat: map[*participant]chan packet{leader: make(chan packet, 1)}}
	now := time.Unix(100, 0)
	i := clanInvitation{from: leader, clan: true, academy: true, until: now.Add(15 * time.Second)}
	if !g.validClanInvite(i, now) || g.validClanInvite(i, i.until) {
		t.Fatal("deadline")
	}
	leader.clan.rank = 4
	if g.validClanInvite(i, now) {
		t.Fatal("rank lost")
	}
	leader.clan.rank = 5
	leader.clan.leader = false
	if g.validClanInvite(i, now) {
		t.Fatal("leader lost")
	}
	leader.clan.leader = true
	delete(g.chat, leader)
	replacement := &participant{id: 1, clan: leader.clan}
	g.chat[replacement] = make(chan packet, 1)
	if g.validClanInvite(i, now) {
		t.Fatal("inviter reconnected")
	}
}

func TestClanProofDeparture(t *testing.T) {
	ctx, _, db, leader := quest404Database(t)
	_, _, _, member := quest404Database(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,$2,3)", leader.id, fmt.Sprintf("C%d", leader.id))
	t.Cleanup(func() {
		for _, stmt := range []string{"DELETE FROM interlude_members WHERE clan=$1", "DELETE FROM interlude_clans WHERE leader=$1"} {
			if _, err := db.ExecContext(ctx, stmt, leader.id); err != nil {
				t.Error(err)
			}
		}
	})
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1),($2,$1)", leader.id, member.id)
	exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,501,2),($2,501,1)", leader.id, member.id)
	exec(`INSERT INTO interlude_profession_vars(character_id,quest_id,data) VALUES
 ($1,501,jsonb_build_object('Phase',2,'Run',77,'One',$2::integer)),
 ($2,501,jsonb_build_object('Leader',$1::integer,'Run',77,'Due',1000))`, leader.id, member.id)
	s := &play{ctx: ctx, game: &Game{db: db, q: storage.New(db)}}
	s.actor = &participant{id: member.id, clan: clanRecord{id: leader.id}}
	s.trial.due = 1000
	s.journal[501] = 1
	if err := s.leaveProofClan(); err != nil {
		t.Fatal(err)
	}
	if err := s.proofTick(time.UnixMilli(5000)); err != nil {
		t.Fatal(err)
	}
	v, err := readTrial(ctx, db, leader.id, 501)
	if err != nil || v.One != 0 || v.Phase != 2 || v.Run != 77 {
		t.Fatal(v, err)
	}
	var stage int32
	var joined, granted bool
	if err = db.QueryRowContext(ctx, `SELECT stage, EXISTS(SELECT FROM interlude_members WHERE member=$1),
 EXISTS(SELECT FROM interlude_items WHERE character_id=$1 AND item_id=3837)
 FROM interlude_quests WHERE character_id=$1 AND quest_id=501`, member.id).Scan(&stage, &joined, &granted); err != nil {
		t.Fatal(err)
	}
	if stage != 0 || joined || granted || s.trial.due != 0 || s.journal[501] != 0 {
		t.Fatal(stage, joined, granted, s.trial)
	}
}
