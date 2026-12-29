package interlude

import (
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkNobleList(t *testing.T, s *play, expected bool) {
	t.Helper()
	p := s.base().skillList()
	got := map[int32]byte{}
	for off := 5; off+13 <= len(p); off += 13 {
		id := int32(le.Uint32(p[off+8:]))
		if id >= 325 && id <= 327 || id >= 1323 && id <= 1327 {
			if _, exists := got[id]; exists || le.Uint32(p[off+4:]) != 1 {
				t.Fatal("duplicate or invalid rank", id)
			}
			got[id] = p[off+12]
		}
	}
	if !expected && len(got) != 0 || expected && (len(got) != 8 || got[1323] != 0 || got[1324] != 0) {
		t.Fatal("noble list", got)
	}
	for id, disabled := range got {
		if disabled != 0 {
			t.Fatal("missing noble skill", id)
		}
	}
}

func TestDestinyNobleSkills(t *testing.T) {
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
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3031,10),($1,1785,100)", c.id)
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
	a, b := login(ca), login(cb)
	checkNobleList(t, a, true)
	checkNobleList(t, b, false)
	syncPlayers(t, a, b, a)
	clickPlayer(t, a, cb.id)
	cast := func(s *play, id int32) { t.Helper(); must(s.process(ctx, packet{0x2f}.ints(id, 0).bytes(0))) }
	cast(b, 1324)
	cast(a, 1326)
	if len(a.pending)+len(b.pending) != 0 || a.count(3031) != 10 || b.count(1785) != 100 {
		t.Fatal("invalid cast charged")
	}
	old := a.mp
	cast(a, 1323)
	if len(a.pending) != 1 || a.count(3031) != 5 || a.mp != old-14 {
		t.Fatal("blessing launch", len(a.pending), a.count(3031), a.mp, old)
	}
	end := a.ready
	must(a.tick(end))
	must(b.tick(end))
	if b.boosts[1323].until != end.Add(time.Hour) || a.mp != old-69 {
		t.Fatal("blessing impact", b.boosts, a.mp, old)
	}
	must(b.saveSkillState(ctx, end))
	b.leave()
	b = login(cb)
	if b.boosts[1323].id != 1323 {
		t.Fatal("non-noble recipient lost blessing")
	}
	b.applyModifier(end, herbEffect{id: 1068, level: 1, group: "PA_UP", stat: "pAtk", amount: 1.08, until: end.Add(time.Minute)})
	b.takeDamageAt(b.health, end)
	if len(b.boosts) != 1 || b.boosts[1068].id == 0 {
		t.Fatal("first death", b.boosts)
	}
	b.takeDamageAt(1, end)
	if rows, _ := b.snapshotSkills(end); len(rows) != 1 || rows[0].ID != 1068 {
		t.Fatal("lost effects on protected death", rows)
	}
	b.restoreLife(100, 76)
	b.takeDamageAt(100, end)
	if len(b.boosts) != 0 {
		t.Fatal("blessing applied twice")
	}
	b.restoreLife(100, 76)
	b.publishPeer()
	a.ready = time.Time{}
	a.regen = end.Add(time.Hour)
	old = a.mp
	cast(a, 1324)
	if len(a.pending) != 1 || a.count(1785) != 50 || a.mp != old-82 || a.count(5592) != 0 {
		t.Fatal("summon launch", a.mp, old, len(a.pending))
	}
	must(a.tick(a.ready))
	must(a.tick(a.ready))
	if a.count(5592) != 20 || a.mp != old-412 {
		t.Fatal("summon result", a.count(5592), a.mp, old)
	}
	must(a.saveSkillState(ctx, time.Now()))
	a.leave()
	a = login(ca)
	cast(a, 1324)
	if len(a.pending) != 0 || a.count(1785) != 50 || a.count(5592) != 20 {
		t.Fatal("cooldown lost")
	}
	use := func() { t.Helper(); must(a.process(ctx, packet{0x14}.ints(a.findItem(5592).ObjectID, 0))) }
	for _, oly := range []bool{true, false} {
		stop, err := g.BeginPvP(ca.id, cb.id, oly)
		must(err)
		must(a.syncMatch())
		a.matchCP = 1
		use()
		use()
		if oly && (a.matchCP != 1 || a.count(5592) != 20) || !oly && (a.matchCP != 201 || a.count(5592) != 19) {
			t.Fatal("potion", oly, a.matchCP, a.count(5592))
		}
		stop()
		must(a.syncMatch())
	}

	now := a.skillReuse[1324].Add(time.Minute)
	a.regen = now.Add(time.Hour)
	a.target = ca.id
	must(a.action(packet{0x2f}.ints(1323, 0).bytes(0), now))
	if len(a.pending) != 1 {
		t.Fatal("self blessing refused")
	}
	must(a.tick(a.ready))
	if a.boosts[1323].id != 1323 || a.count(3031) != 0 {
		t.Fatal("self blessing")
	}
	now = a.ready.Add(time.Minute)
	old = a.mp
	must(a.action(packet{0x2f}.ints(1323, 0).bytes(0), now))
	if len(a.pending) != 0 || a.mp != old {
		t.Fatal("missing reagent")
	}
	must(a.action(packet{0x2f}.ints(1324, 0).bytes(0), now))
	if len(a.pending) != 1 {
		t.Fatal("second summon refused", a.mp)
	}
	end = a.ready
	must(a.action(packet{0x37, 0, 0}, now.Add(time.Millisecond)))
	must(a.tick(end))
	if a.count(1785) != 0 || a.count(5592) != 19 || a.mp != old-82 {
		t.Fatal("interrupted summon", a.count(1785), a.count(5592), a.mp, old)
	}

	a.leave()
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3031,100),($1,2131,600),($1,5806,8)", ca.id)
	a = login(ca)
	at := time.Now()
	a.regen = at.Add(24 * time.Hour)
	useSkill := func(id int32, allowed bool) {
		t.Helper()
		at = at.Add(time.Minute)
		a.regen = at.Add(time.Hour)
		a.mp = 2000
		must(a.action(packet{0x2f}.ints(id, 0).bytes(0), at))
		if (len(a.pending) == 1) != allowed {
			t.Fatalf("skill %d pending %d expected %t", id, len(a.pending), allowed)
		}
		if allowed {
			at = a.ready
			must(a.tick(at))
		}
	}
	for _, id := range []int32{325, 326, 327, 1326, 1327} {
		useSkill(id, false)
	}
	inside := func(x, y, z int32) bool { return x >= regionX && x <= regionX+128 }
	castle := CastleField{Inside: inside, Headquarters: inside, Attackers: map[int32]bool{10: true}, GateID: 900000, GateX: regionX + 16, GateY: regionY + 8, GateDef: 500, GateHP: 100000}
	start := func(r NobleRole) *NobleField {
		f, err := g.BeginNobleField(castle, map[int32]NobleRole{ca.id: r, cb.id: {Party: 1}})
		must(err)
		t.Cleanup(f.End)
		return f
	}
	f := start(NobleRole{Strider: true})
	must(a.action(packet{4}.ints(castle.GateID, 0, 0, 0).bytes(0), at))
	useSkill(325, true)
	if hp, _ := f.Status(10); hp >= castle.GateHP || a.count(3031) != 95 || a.mp != 1832 {
		t.Fatal("gate", hp, a.mp)
	}
	f.End()
	f = start(NobleRole{Clan: 10})
	useSkill(326, false)
	f.End()
	f = start(NobleRole{Clan: 10, Leader: true, Party: 1})
	useSkill(326, true)
	if _, flag := f.Status(10); flag.NPC != 35062 || flag.HP <= 0 || a.count(2131) != 300 || a.mp != 1970 {
		t.Fatal("flag", flag)
	}
	delete(a.skillReuse, 326)
	useSkill(326, false)
	if !f.DamageHeadquarters(10, 100) {
		t.Fatal("flag damage")
	}
	if _, flag := f.Status(10); flag.HP != 99850 {
		t.Fatal(flag)
	}
	before, _, _ := a.attributes()
	hp := a.health
	stop, err := g.BeginPvP(ca.id, cb.id, false)
	must(err)
	must(a.syncMatch())
	a.matchCP = int32(before.cp)/2 - 1
	useSkill(1326, false)
	a.matchCP = (int32(before.cp) + 1) / 2
	useSkill(1326, true)
	if rate, ok := f.CancelRate(ca.id, 90, 0); !ok || rate != 50 {
		t.Fatal("cancel rate", rate)
	}
	stop()
	must(a.syncMatch())
	after, _, _ := a.attributes()
	if after.pDef != before.pDef+3000 || after.cp >= before.cp || a.health != hp-200 || a.mp != 1900 {
		t.Fatal("harmony", after.pDef, before.pDef, a.health, hp, a.mp)
	}
	a.expireBoosts(at.Add(15 * time.Second))
	useSkill(1327, true)
	after, _, _ = a.attributes()
	if after.mDef != before.mDef+4500 || after.pDef != before.pDef {
		t.Fatal("symphony")
	}
	a.expireBoosts(at.Add(15 * time.Second))
	useSkill(1325, true)
	must(b.tick(at))
	if b.boosts[1325].id != 1325 || a.count(5806) != 4 || a.mp != 1725 {
		t.Fatal("party", a.mp, a.count(5806), b.boosts)
	}
	f.End()
	boss := &npc{raid: &raidParty{}}
	zero := func(int32) int32 { return 0 }
	b.applyModifier(at, herbEffect{id: 1323, level: 1, group: "PRESERVE_ABNORMAL", until: at.Add(time.Hour)})
	b.damageFrom(boss, b.health, at, zero)
	if b.raidPenalty != 0 || b.boosts[1325].id != 1325 {
		t.Fatal("fortune")
	}
	b.restoreLife(100, 76)
	b.damageFrom(boss, b.health, at, zero)
	if b.raidPenalty != 1 {
		t.Fatal("penalty", b.raidPenalty)
	}
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8598,1),($1,8599,2)", cb.id)
	must(b.saveSkillState(ctx, at))
	b.leave()
	b = login(cb)
	if b.raidPenalty != 1 {
		t.Fatal("penalty lost")
	}
	for _, item := range []int32{8598, 8599, 8599} {
		must(b.process(ctx, packet{0x14}.ints(b.findItem(item).ObjectID, 0)))
	}
	if b.count(8598) != 1 || b.count(8599) != 1 || b.raidPenalty != 0 {
		t.Fatal("recovery", b.base().level, b.raidPenalty)
	}
	f = start(NobleRole{Flying: true})
	useSkill(327, true)
	after, _, _ = a.attributes()
	if after.pDef != before.pDef+7000 || after.mDef != before.mDef+6000 || a.count(3031) != 65 {
		t.Fatal("aegis", a.count(3031))
	}
	f.End()
	after, _, _ = a.attributes()
	if after.pDef != before.pDef || after.mDef != before.mDef {
		t.Fatal("ground defence")
	}
}
