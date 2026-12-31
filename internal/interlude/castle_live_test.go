package interlude

import (
	"context"
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestDestinyLiveCastle(t *testing.T) {
	root := os.Getenv("TEST_DESTINY")
	if root == "" {
		t.Skip("requires private CT0 pack and temporary cluster")
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p, e := loadGamePack(root, "")
	must(e)
	p.geo, e = parseRegion(flatMap(0))
	must(e)
	ctx, _, db, ca := quest404Database(t)
	_, _, _, cb := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), olympiadLimit: -1}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
	for i, c := range []characterKey{ca, cb} {
		exec("UPDATE interlude_characters SET xp=$2,pos_x=$3,pos_y=$4,pos_z=0 WHERE object_id=$1", c.id, p.experience.ToLevel[76], regionX+8+int32(i)*24, regionY+8)
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3031,50),($1,1785,100)", c.id)
	}
	exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,247,-1)", ca.id)
	login := func(c characterKey) *play {
		s := &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		t.Cleanup(s.leave)
		s.publishPeer()
		return s
	}
	if p.gludio == nil {
		t.Skip("prepare_castle.py required")
	}
	for item := int32(4422); item <= 4424; item++ {
		w := p.petFor(item)
		if w == nil || w.npc.Level != 55 || len(w.base) != p.experience.PetMax+1 || len(w.levels) != len(w.base) {
			t.Fatal("missing strider stats", item)
		}
		for level := 55; level < p.experience.PetMax; level++ {
			base, stats := w.base[level], w.levels[level]
			if int32(base.hp) != stats["org_hp"] || int32(base.attack) != stats["org_pattack"] || int32(base.defence) != stats["org_pdefend"] || int32(base.magic) != stats["org_mattack"] || int32(base.mDef) != stats["org_mdefend"] {
				t.Fatal("strider level", item, level)
			}
		}
	}
	var created bool
	t.Cleanup(func() {
		for _, sql := range []string{"DELETE FROM interlude_attackers WHERE clan=$1", "DELETE FROM interlude_castles WHERE castle=1 AND ($1::integer=lord OR lord IS NULL)", "DELETE FROM interlude_members WHERE clan=$1", "DELETE FROM interlude_clans WHERE leader=$1"} {
			if !created && sql == "DELETE FROM interlude_castles WHERE castle=1 AND ($1::integer=lord OR lord IS NULL)" {
				continue
			}
			if _, err := db.ExecContext(context.Background(), sql, ca.id); err != nil {
				t.Error(err)
			}
		}
	})
	exec("UPDATE interlude_characters SET sp=1470000 WHERE object_id=$1", ca.id)
	exec("UPDATE interlude_items SET quantity=3150000 WHERE character_id=$1 AND item_id=57", ca.id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,4422,1),($1,1419,1),($1,3874,1),($1,2131,300),($1,1460,25),($1,5806,4)", ca.id)
	a, b := login(ca), login(cb)
	send := func(s *play, p packet) { t.Helper(); must(s.process(ctx, p)) }
	send(b, packet{0x2a}.ints(1))
	if b.actor.roster() != nil {
		t.Fatal("unsolicited join")
	}
	send(a, packet{0x29}.text(b.selected.Name).ints(0))
	send(b, packet{0x2a}.ints(1))
	if a.actor.roster() == nil || b.actor.roster() != a.actor.roster() {
		t.Fatal("party")
	}
	skill := func(id int32) {
		t.Helper()
		a.ready = time.Time{}
		a.mp = 1500
		send(a, packet{0x2f}.ints(id, 0).bytes(0))
		if len(a.pending) != 1 {
			t.Fatal("cast refused", id)
		}
		must(a.tick(a.ready))
	}
	skill(1325)
	must(b.tick(a.ready))
	if b.boosts[1325].id != 1325 {
		t.Fatal("party buff")
	}
	send(b, packet{0x2b})
	if a.actor.roster() != nil {
		t.Fatal("disband")
	}
	master := &npc{id: 99999, data: &npcData{Type: "VillageMasterFighter"}, point: position(a.selected)}
	a.visible[master.id] = master
	a.target = master.id
	click := func(cmd string) {
		t.Helper()
		must(a.showPage(master, a.clanMenu("<html><body></body></html>")))
		send(a, packet{0x21}.text(cmd))
	}
	click("ClanCreate Dawn")
	for _, rank := range []string{"0", "1", "2", "3"} {
		click("ClanRaise " + rank)
	}
	if a.actor.clan.rank != 4 || a.selected.Sp != 0 || a.count(57) != 0 {
		t.Fatal("clan", a.actor.clan, a.selected.Sp, a.count(57))
	}
	send(a, packet{0x24}.ints(cb.id, 0))
	send(b, packet{0x25}.ints(1))
	b.leave()
	b = login(cb)
	if b.actor.clan.id != ca.id || b.actor.clan.leader {
		t.Fatal("membership")
	}
	exec("INSERT INTO interlude_castles(castle,start_at) VALUES(1,now()+interval '2 days')")
	created = true
	send(a, packet{0xa4}.ints(1, 1, 1))
	exec("UPDATE interlude_castles SET start_at=now()-interval '1 minute' WHERE castle=1")
	exec("UPDATE interlude_attackers SET start_at=(SELECT start_at FROM interlude_castles WHERE castle=1) WHERE clan=$1", ca.id)
	set := func(x, y, z int32) { a.selected.PosX = x; a.selected.PosY = y; a.selected.PosZ = z }
	set(-18000, 115000, -2500)
	skill(1326)
	skill(1327)
	skill(326)
	if _, flag := a.battlefield.Status(ca.id); flag.NPC != 35062 {
		t.Fatal("HQ")
	}
	must(a.syncNPCs())
	found := false
	for _, v := range a.visible {
		if v.flagClan == ca.id {
			found = true
		}
	}
	if !found {
		t.Fatal("flag invisible")
	}
	set(regionX+8, regionY+8, 0)
	send(a, packet{0x14}.ints(a.findItem(4422).ObjectID, 0))
	ride := packet{0x45}.ints(38, 0).bytes(0)
	send(a, ride)
	if a.mount != 12526 {
		t.Fatal("strider", a.mount)
	}
	m := p.gludio
	set(m.Gate[0], m.Gate[1], m.Gate[2])
	send(a, packet{4}.ints(19210001, 0, 0, 0).bytes(0))
	skill(325)
	if hp, _ := a.battlefield.Status(ca.id); hp >= m.HP {
		t.Fatal("gate")
	}
	var manager *npc
	for _, cell := range p.npcs {
		for _, n := range cell {
			if n.data.ID == 35101 {
				manager = n
			}
		}
	}
	if manager == nil {
		t.Fatal("manager")
	}
	a.visible[manager.id] = manager
	a.target = manager.id
	set(m.Manager[0], m.Manager[1], m.Manager[2])
	must(a.talk(manager, 0))
	send(a, packet{0x21}.text("RideWyvern"))
	if a.mount != 12526 || a.count(1460) != 25 {
		t.Fatal("unowned castle")
	}
	send(a, ride)
	set(m.Spawn[0], m.Spawn[1], m.Spawn[2])
	must(a.syncNPCs())
	send(a, packet{4}.ints(p.relic.id, 0, 0, 0).bytes(0))
	a.ready = time.Time{}
	send(a, packet{0x2f}.ints(246, 0).bytes(0))
	if len(a.pending) != 1 {
		t.Fatal("seal launch")
	}
	end := a.ready
	send(a, packet{0x37, 0, 0})
	must(a.tick(end))
	unclaimed, e := g.q.CastleStatus(ctx, 1)
	must(e)
	if unclaimed.Lord.Valid {
		t.Fatal("interrupted engraving")
	}
	delete(a.skillReuse, 246)
	send(a, packet{4}.ints(p.relic.id, 0, 0, 0).bytes(0))
	skill(246)
	row, err := g.q.CastleStatus(ctx, 1)
	must(err)
	if row.Lord.Int32 != ca.id || !row.StartAt.After(time.Now()) {
		t.Fatal("capture", row)
	}
	set(regionX+8, regionY+8, 0)
	send(a, packet{0x14}.ints(a.findItem(4422).ObjectID, 0))
	send(a, ride)
	a.visible[manager.id] = manager
	a.target = manager.id
	set(m.Manager[0], m.Manager[1], m.Manager[2])
	must(a.talk(manager, 0))
	send(a, packet{0x21}.text("RideWyvern"))
	if a.mount != 12621 || a.count(1460) != 0 {
		t.Fatal("wyvern")
	}
	set(regionX+8, regionY+8, 0)
	skill(327)
	if a.boosts[327].id == 0 {
		t.Fatal("aegis")
	}
	send(a, packet{1}.ints(regionX+48, regionY+8, 100, regionX+8, regionY+8, 0, 1))
	a.advance(time.Now().Add(5 * time.Second))
	if a.selected.PosZ != 100 {
		t.Fatal("flight", a.selected.PosZ)
	}
	send(a, ride)
	if a.mount != 0 || a.selected.PosZ != 0 {
		t.Fatal("landing")
	}
}
