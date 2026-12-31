package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestDestinyMultiCastle(t *testing.T) {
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
	p.geo, e = parseRegion(flatMap(-2800))
	must(e)
	ctx, _, db, ca := quest404Database(t)
	_, _, _, cb := quest404Database(t)
	_, _, _, cc := quest404Database(t)
	_, _, _, cd := quest404Database(t)
	tile := p.geo
	p.geo, e = parseRegion(flatMap(0))
	must(e)
	g := &Game{gamePack: p, db: db, q: storage.New(db), olympiadLimit: -1}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, sql, args...); must(err) }
	for i, c := range []characterKey{ca, cb, cc, cd} {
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
	ids := []int32{ca.id, cb.id, cc.id, cd.id}
	created := false
	t.Cleanup(func() {
		for _, id := range ids {
			_, err := db.Exec("DELETE FROM interlude_attackers WHERE clan=$1", id)
			must(err)
		}
		if created {
			_, err := db.Exec("DELETE FROM interlude_castles WHERE castle=1")
			must(err)
		}
		for _, id := range ids {
			for _, sql := range []string{"DELETE FROM interlude_members WHERE clan=$1", "DELETE FROM interlude_clans WHERE leader=$1"} {
				_, err := db.Exec(sql, id)
				must(err)
			}
		}
	})
	for i, id := range ids {
		alliance := 0
		if i == 0 || i == 2 {
			alliance = 77
		}
		exec("INSERT INTO interlude_clans(leader,name,rank,alliance) VALUES($1,$2,4,$3)", id, []string{"Alpha", "Bravo", "Charlie", "Delta"}[i], alliance)
		exec("INSERT INTO interlude_members VALUES($1,$1)", id)
		exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,2131,600)", id)
		if i != 0 {
			exec("INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,247,-1)", id)
		}
	}
	exec("INSERT INTO interlude_castles(castle,start_at) VALUES(1,now()-interval '10 minutes')")
	created = true
	for _, id := range ids {
		exec("INSERT INTO interlude_attackers(castle,start_at,clan) SELECT castle,start_at,$1 FROM interlude_castles WHERE castle=1", id)
	}
	exec("UPDATE interlude_characters SET class_id=57,sp=1000000 WHERE object_id=$1", cc.id)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3038,1),($1,1458,20),($3,6387,2),($1,3940,1),($1,1459,600),($2,2375,1),($3,2375,1)", cc.id, ca.id, cb.id)
	a, b, c, d := login(ca), login(cb), login(cc), login(cd)
	g.geo = &region{tiles: map[[2]int32]*region{{19, 21}: tile}}
	set := func(s *play, p point) {
		s.selected.PosX = p.x
		s.selected.PosY = p.y
		s.selected.PosZ = p.z
		s.publishPeer()
	}
	// Learn the skill using the actual trainer flow.
	var teacher *npc
	for _, group := range p.npcs {
		for _, n := range group {
			if slices.Contains(p.teachers[n.data.ID], 118) && slices.Contains(p.teachers[n.data.ID], c.selected.ClassID) && n.data.Type == "Trainer" && hasBypass(n.data.pages[0], "npc_%objectId%_SkillList") {
				teacher = n
				break
			}
		}
	}
	if teacher == nil {
		t.Fatal("no Warsmith trainer")
	}
	set(c, teacher.point)
	c.target = teacher.id
	c.visible[c.target] = teacher
	must(c.talk(teacher, 0))
	must(c.process(ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_SkillList", c.target))))
	must(c.process(ctx, packet{0x6c}.ints(13, 1, 0)))
	if c.count(3940) != 0 || c.selected.Sp != 300000 {
		t.Fatal("golem lesson", c.selected.Sp, c.count(3940), c.trainer)
	}
	must(c.process(ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_SkillList", c.target))))
	must(c.process(ctx, packet{0x6c}.ints(25, 1, 0)))
	if c.selected.Sp != 287000 {
		t.Fatal("mechanic lesson", c.selected.Sp)
	}
	must(c.resumeTraining(ctx))

	launch := func(s *play, id int32) {
		t.Helper()
		s.mp = 2000
		s.ready = time.Time{}
		must(s.process(ctx, packet{0x2f}.ints(id, 0).bytes(0)))
		if len(s.pending) != 1 {
			t.Fatal("launch", id, s.actor.clan)
		}
	}
	for i, s := range []*play{a, b, c, d} {
		set(s, point{-18000 + int32(i)*100, 115000, -2800})
		launch(s, 326)
		must(s.tick(s.ready))
		if _, ok := s.hqSpawn(); !ok {
			t.Fatal("flag", i)
		}
	}
	f := a.battlefield
	if len(f.guards) != 384 || len(f.walls) != 9 {
		t.Fatal("pack", len(f.guards), len(f.walls))
	}
	guard := f.guards[0]
	set(a, guard.point)
	must(a.respondWithRoll(guard, time.Now(), func(int32) int32 { return 0 }))
	if guard.victim != a.actor {
		t.Fatal("guard idle")
	}
	hp := a.health
	must(a.respondWithRoll(guard, guard.hit, func(int32) int32 { return 0 }))
	if a.health >= hp {
		t.Fatal("guard hit")
	}
	if guard.control == nil || guard.respawn <= 0 {
		t.Fatal("tower link")
	}
	death := time.Now()
	guard.health(death, guard.maxHP)
	if guard.health(death.Add(guard.respawn), 0) == 0 {
		t.Fatal("guard failed to revive")
	}
	set(c, guard.control.point)
	must(c.land(guard.control, death, guard.control.maxHP))
	guard.health(death, guard.maxHP)
	if guard.health(death.Add(guard.respawn), 0) != 0 {
		t.Fatal("revived without tower")
	}
	a.takeDamageAt(a.health, time.Now())
	must(a.process(ctx, packet{0x6d}.ints(3)))
	h, _ := a.hqSpawn()
	if a.health <= 0 || distance3(position(a.selected), h) > 110 {
		t.Fatal("restart", a.health, position(a.selected), h)
	}
	if !f.DamageHeadquarters(cd.id, 100000) {
		t.Fatal("destroy")
	}
	d.takeDamageAt(d.health, time.Now())
	must(d.process(ctx, packet{0x6d}.ints(3)))
	if d.health != 0 {
		t.Fatal("respawn at destroyed HQ")
	}
	wall := f.walls[19210003]
	at := point{wall.Corners[0][0], wall.Corners[0][1], wall.Z + 10}
	set(a, at)
	if !a.castleBlocks([]point{at}) {
		t.Fatal("unblocked wall")
	}
	a.mount = 12526
	f.durability[wall.ID] = 1
	must(a.process(ctx, packet{4}.ints(wall.ID, 0, 0, 0).bytes(0)))
	launch(a, 325)
	must(a.tick(a.ready))
	a.mount = 0
	if a.castleBlocks([]point{at}) {
		t.Fatal("breach blocked")
	}
	f.durability[19210002] = 12345
	prepare := func(s *play) {
		t.Helper()
		must(s.syncCastle(time.Now()))
		set(s, p.relic.point)
		must(s.syncNPCs())
		must(s.process(ctx, packet{4}.ints(p.relic.id, 0, 0, 0).bytes(0)))
		launch(s, 246)
	}
	prepare(a)
	prepare(b)
	must(a.tick(a.ready))
	must(b.tick(b.ready))
	next := a.battlefield
	if next == nil || next == f || next.lord != ca.id || next.phase != 1 || !next.castle.Defenders[cc.id] || !next.castle.Attackers[cb.id] {
		t.Fatal("sides")
	}
	if next.durability[wall.ID] != wall.HP/2 || next.durability[19210002] != 12345 {
		t.Fatal("wall repair")
	}
	if next.flags[ca.id].HP != 0 || next.flags[cc.id].HP != 0 || next.flags[cb.id].HP == 0 {
		t.Fatal("flag ownership")
	}
	if a.guardHostile(guard) {
		t.Fatal("friendly fire")
	}
	if err := b.transferGludio(ctx, f); err != errRefused {
		t.Fatal("stale phase", err)
	}
	if dest, ok := b.hqSpawn(); !ok || position(b.selected) != dest {
		t.Fatal("relocation", position(b.selected), dest)
	}
	must(c.syncCastle(time.Now()))
	if c.battlefield != next {
		t.Fatal("ally")
	}
	delete(b.skillReuse, 246)
	prepare(b)
	must(b.tick(b.ready))
	final := b.battlefield
	if final == nil || !final.castle.Defenders[cb.id] || !final.castle.Attackers[ca.id] || !final.castle.Attackers[cc.id] || final.phase != 2 {
		t.Fatal("recapture")
	}
	g.siege.current = nil
	g.siege.next = time.Time{}
	must(b.syncCastle(time.Now()))
	if b.battlefield.lord != cb.id || !b.battlefield.castle.Attackers[ca.id] {
		t.Fatal("restore")
	}

	active := b.battlefield
	results := make(chan error, 2)
	for _, leader := range []*play{a, c} {
		go func() { results <- leader.transferGludio(ctx, active) }()
	}
	first, second := <-results, <-results
	if second == nil {
		first, second = second, first
	}
	if first != nil || second != errRefused || g.siege.current.phase != 3 {
		t.Fatal("concurrent transfer", first, second)
	}
	exec("UPDATE interlude_castles SET lord=$1,start_at=now()+interval '3 days',phase=0 WHERE castle=1", cb.id)
	must(c.process(ctx, packet{0xa4}.ints(1, 0, 1)))
	must(a.process(ctx, packet{0xa5}.ints(1, cc.id, 1)))
	check := func(expected int) {
		t.Helper()
		var n int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_attackers a JOIN interlude_castles c USING(castle,start_at) WHERE a.defending AND a.clan=$1", cc.id).Scan(&n))
		if n != expected {
			t.Fatal("defenders", n, expected)
		}
	}
	check(0)
	must(b.process(ctx, packet{0xa5}.ints(1, cc.id, 1)))
	check(1)
	must(b.process(ctx, packet{0xa5}.ints(1, cc.id, 0)))
	check(0)
	// Prepare the next defence as Bravo, using the normal NPC bypass and item-use packets.
	exec("UPDATE interlude_castles SET seal_validation=true WHERE castle=1")
	exec("UPDATE interlude_items SET quantity=30000000 WHERE character_id=$1 AND item_id=57", cb.id)
	must(b.loadBags(ctx))
	officials := map[int32]*npc{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if n.data.ID == 35100 || n.data.ID == 35102 {
				officials[n.data.ID] = n
			}
		}
	}
	if len(officials) != 2 {
		t.Fatal("officials")
	}
	order := func(s *play, id int32, cmd string, cost int32) {
		t.Helper()
		n := officials[id]
		set(s, n.point)
		s.target = n.id
		s.visible[n.id] = n
		must(s.talk(n, 0))
		before := s.count(57)
		must(s.process(ctx, packet{0x21}.text("Gludio "+cmd)))
		if before-s.count(57) != cost {
			t.Fatal("payment", cmd, before, s.count(57), cost)
		}
	}
	order(a, 35100, "Wall 2", 0)
	order(b, 35100, "Wall 5", 2000000)
	order(b, 35100, "Wall 5", 0)
	order(b, 35100, "Wall 2", 0)
	order(b, 35100, "OuterDoor 2", 3000000)
	order(b, 35100, "InnerDoor 3", 900000)
	order(b, 35100, "Trap0 1", 3000000)
	order(b, 35100, "Trap1 1", 3000000)
	order(b, 35100, "Trap0 2", 0)
	order(b, 35102, "Ticket6115 1", 0)
	order(b, 35102, "Ticket3964 1", 204000)
	order(b, 35102, "Ticket3963 1", 204000)
	place := func(item int32, pos point, ok bool) {
		t.Helper()
		set(b, pos)
		v := b.findItem(item)
		if v == nil {
			t.Fatal("no ticket", item)
		}
		must(b.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
		if (b.findItem(item) == nil) != ok {
			t.Fatal("placement", item, ok)
		}
	}
	place(3964, point{-18000, 115000, -2800}, false)
	place(3964, point{-18100, 110000, -2800}, true)
	place(3963, point{-18124, 110000, -2800}, false)
	place(3963, point{-18125, 110000, -2800}, true)
	must(b.syncCastle(time.Now()))
	if len(b.postings) != 2 {
		t.Fatal("missing ticket markers")
	}
	pickup := packet{4}.ints(0x34000000, 0, 0, 0).bytes(0)
	must(b.process(ctx, pickup))
	must(b.process(ctx, pickup))
	if b.count(3964) != 1 || b.count(3963) != 0 || len(b.postings) != 1 {
		t.Fatal("reclaim")
	}
	place(3964, point{-18100, 110000, -2800}, true)
	order(b, 35102, "Ticket3965 1", 60000)
	place(3965, point{-18300, 110000, -2800}, true)
	exec("UPDATE interlude_castles SET start_at=now()-interval '10 minutes' WHERE castle=1")
	for _, id := range []int32{ca.id, cc.id} {
		exec("INSERT INTO interlude_attackers(castle,start_at,clan) SELECT castle,start_at,$1 FROM interlude_castles WHERE castle=1", id)
	}
	g.siege.next = time.Time{}
	for _, s := range []*play{a, b, c} {
		s.battlefield = nil
		set(s, point{-18100, 110000, -2800})
		must(s.syncCastle(time.Now()))
	}
	battle := a.battlefield
	if battle == nil || len(battle.guards) != 3 || len(battle.towers) != 5 || len(battle.traps) != 2 {
		t.Fatal("hired army")
	}
	for id, ratio := range map[int32]int32{19210001: 2, 19210002: 2, 19210003: 5, 19210004: 5, 19210005: 3, 19210006: 3} {
		if battle.durability[id] != f.walls[id].HP*ratio {
			t.Fatal("upgrade", id)
		}
	}
	order(b, 35100, "OuterDoor 5", 0)
	set(b, point{-18125, 110000, -2800})
	mage, healer := battle.guards[1], battle.guards[0]
	mobile := battle.guards[2]
	now := time.Now()
	roll := func(int32) int32 { return 10 }
	command := func(s *play, id int32) { t.Helper(); must(s.process(ctx, packet{0x45}.ints(id, 0).bytes(0))) }
	summonPet := func(s *play) {
		t.Helper()
		collar := s.itemObject(collarID)
		must(s.process(ctx, packet{0x14}.ints(collar, 0)))
		checkStoredWolf(t, s, collar)
	}
	set(c, point{-18100, 110000, -2800})
	c.ready = time.Time{}
	c.mp = 2000
	exec("INSERT INTO interlude_cabal(character_id,side) VALUES($1,'dusk')", cc.id)
	exec("UPDATE interlude_castles SET dawn=true WHERE castle=1")
	cast := packet{0x2f}.ints(13, 0).bytes(0)
	must(c.process(ctx, cast))
	if len(c.pending) > 0 || c.count(1459) != 600 || c.mp != 2000 {
		t.Fatal("Dusk exclusion")
	}
	exec("UPDATE interlude_castles SET dawn=false WHERE castle=1")
	launch(c, 13)
	if c.mp != 1470 || c.count(1459) != 300 {
		t.Fatal("cast resources", c.mp, c.count(1459))
	}
	must(c.process(ctx, cast))
	if c.count(1459) != 300 || len(c.pending) != 1 {
		t.Fatal("duplicate cast")
	}
	born := c.ready
	complete := c.pending[0].support
	c.pending = nil
	must(complete(born))
	if !c.pet.servitor() || c.pet.template.npc.ID != 14737 {
		t.Fatal("missing Siege Golem")
	}
	command(c, 19)
	if !c.pet.servitor() {
		t.Fatal("wrong dismiss")
	}
	wallTarget := battle.walls[19210003]
	set(c, point{wallTarget.Corners[0][0] - 50, wallTarget.Corners[0][1], wallTarget.Z + 10})
	c.pet.pos = position(c.selected)
	must(c.process(ctx, packet{4}.ints(wallTarget.ID, 0, 0, 0).bytes(0)))
	command(c, 1000)
	hpWall := battle.durability[wallTarget.ID]
	if c.companion.hit.IsZero() {
		t.Fatal("hammer launch")
	}
	must(c.companionTick(c.companion.hit))
	if battle.durability[wallTarget.ID] >= hpWall {
		t.Fatal("hammer damage")
	}
	must(c.companionTick(born.Add(time.Minute)))
	must(c.companionTick(born.Add(time.Minute)))
	if c.count(2131) != 230 {
		t.Fatal("upkeep", c.count(2131))
	}
	set(c, point{-18100, 110000, -2800})
	c.pet.pos = position(c.selected)
	c.publishPeer()
	set(b, point{-18125, 110000, -2800})
	summonPet(b)
	must(b.respondWithRoll(mobile, now, roll))
	if mobile.focus.owner != nil {
		t.Fatal("defender's wolf targeted")
	}
	summonPet(a)
	a.visible[mobile.id] = mobile
	a.target = mobile.id
	command(a, 16)
	if a.career != nil {
		if a.career.attack.target != mobile || a.career.attack.pet != a.pet.id {
			t.Fatal("career pet attack")
		}
	} else if a.companion.target != mobile {
		t.Fatal("pet attack")
	}
	command(a, 17)
	if a.companion.field != nil || a.career != nil && a.career.attack.target != nil {
		t.Fatal("pet stop")
	}
	command(a, 19)

	a.peers = map[int32]knownPeer{cb.id: {actor: b.actor, view: b.actor.view.Load()}, cc.id: {actor: c.actor, view: c.actor.view.Load()}}
	must(a.respondWithRoll(mobile, now, roll))
	must(a.respondWithRoll(mobile, now.Add(300*time.Millisecond), roll))
	if mage.focus.owner != a.actor && healer.focus.owner != a.actor {
		t.Fatal("idle guard not alerted")
	}
	if mobile.location() == mobile.point || mage.mobileHire {
		t.Fatal("movement")
	}
	a0, b0, c0 := a.health, b.health, c.health
	golemHP := c.companion.hp
	wolfHP := checkStoredWolf(t, b, b.petControl)
	summonPet(a)
	oldWolf := a.pet.id

	must(a.respondWithRoll(mage, now, roll))
	if mage.casting == nil || mage.casting.finish.IsZero() || mage.casting.pool.mp != mage.data.maxMonsterMP(g.mods)-28 {
		t.Fatal("flame cast")
	}
	command(a, 19)
	summonPet(a)
	if oldWolf == a.pet.id {
		t.Fatal("wolf identity")
	}
	newHP := checkStoredWolf(t, a, a.petControl)

	hit := mage.casting.finish
	for _, s := range []*play{a, b, c} {
		must(s.respondWithRoll(mage, hit, roll))
	}
	if a.health >= a0 || c.health >= c0 || b.health != b0 {
		t.Fatal("area", a0, a.health, b0, b.health, c0, c.health)
	}
	if c.companion.hp >= golemHP || checkStoredWolf(t, b, b.petControl) != wolfHP || checkStoredWolf(t, a, a.petControl) != newHP {
		t.Fatal("companion area", golemHP, c.companion.hp, b.companion.hp, a.companion.hp)
	}
	// A summoned target is addressed by its world ID, not merely by its owner.
	// Deliver a real melee swing, then replace the target between two swings.
	set(c, mobile.location())
	c.pet.pos = mobile.location()
	c.publishPeer()
	mobile.forgetGuardTarget()
	mobile.ready = time.Time{}
	mobile.guardAggro(guardFocus{owner: c.actor, pet: c.pet.id}, 0, 10)
	previousHP := c.companion.hp
	must(c.respondWithRoll(mobile, hit, roll))
	if mobile.petBlow != c.pet.id {
		t.Fatal("guard swing against golem")
	}
	// A return hit on the same guard must not cancel its pending swing.
	c.visible[mobile.id] = mobile
	c.companion.field, c.companion.target = c.battlefield, mobile
	c.companion.hit, c.companion.damage = hit, 1
	beforeGuard := mobile.health(hit, 0)
	must(c.companionTick(hit))
	if mobile.health(hit, 0) != beforeGuard-1 || mobile.petBlow != c.pet.id {
		t.Fatal("counterattack interrupted the guard swing")
	}
	c.companion.stop()
	must(c.respondWithRoll(mobile, mobile.hit, roll))
	if c.companion.hp >= previousHP {
		t.Fatal("golem did not take damage")
	}
	savedHP := c.companion.hp
	must(c.respondWithRoll(mobile, mobile.hit, roll))
	if c.companion.hp != savedHP {
		t.Fatal("duplicate guard damage")
	}
	mobile.forgetGuardTarget()
	set(a, mobile.location())
	a.pet.pos = mobile.location()
	a.publishPeer()
	mobile.ready = time.Time{}
	mobile.guardAggro(guardFocus{owner: a.actor, pet: a.pet.id}, 0, 10)
	must(a.respondWithRoll(mobile, hit, roll))
	if mobile.petBlow != a.pet.id {
		t.Fatal("missing wolf target")
	}
	oldWolf, collar := a.pet.id, a.petControl
	oldHP := checkStoredWolf(t, a, collar)
	recalled, replaced := siegeWolfFlame(a, mage, hit), siegeWolfFlame(a, mage, hit)
	command(a, 19)
	if a.pet.id != 0 {
		t.Fatal("wolf not recalled")
	}
	checkMissedWolfFlame(t, a, recalled, hit, roll)
	summonPet(a)
	if a.pet.id == oldWolf {
		t.Fatal("wolf object reused")
	}
	checkMissedWolfFlame(t, a, replaced, hit, roll)
	replacementHP := checkStoredWolf(t, a, collar)
	if replacementHP != oldHP {
		t.Fatal("old flame hit replacement", oldHP, replacementHP)
	}
	must(a.respondWithRoll(mobile, mobile.hit, roll))
	if checkStoredWolf(t, a, a.petControl) != replacementHP || mobile.petBlow != 0 {
		t.Fatal("old melee hit on replacement pet")
	}
	// Resolve one real swing against the replacement, limiting the hit so
	// the same wolf remains available for the threat/recall checks.
	mobile.forgetGuardTarget()
	mobile.ready = time.Time{}
	a.pet.pos = mobile.location()
	a.publishPeer()
	a.chooseGuardTarget(mobile, hit)
	wolfKey := guardFocus{a.actor, a.pet.id}
	if mobile.threats[wolfKey].hate == 0 {
		t.Fatal("live wolf ignored by auto aggro")
	}
	mobile.guardAggro(wolfKey, 0, 10)
	must(a.respondWithRoll(mobile, hit, roll))
	if mobile.petBlow != a.pet.id || mobile.amount <= 0 {
		t.Fatal("missing live wolf blow", mobile.amount)
	}
	mobile.amount = 1
	must(a.respondWithRoll(mobile, mobile.hit, roll))
	must(a.respondWithRoll(mobile, mobile.hit, roll))
	if checkStoredWolf(t, a, a.petControl) != replacementHP-1 || mobile.petBlow != 0 {
		t.Fatal("wolf hit not applied exactly once")
	}
	checkSiegeWolfObserver(t, a, b, mage, hit, roll)
	checkSiegeWolfMagic(t, a, mage, hit, roll)
	// Remove combat targets outside the home leash, even if visible in the zone.
	set(a, point{mobile.x + 1900, mobile.y, mobile.z})
	command(a, 19)
	must(a.respondWithRoll(mobile, hit.Add(6*time.Second), roll))
	if mobile.focus.owner != nil {
		t.Fatal("guard left home leash")
	}

	command(b, 19)
	must(c.companionTick(born.Add(5 * time.Minute)))
	if c.pet.id != 0 || c.count(2131) != 20 {
		t.Fatal("unpaid golem", c.count(2131))
	}

	// Three independent creature objects share a guard. A switch must not erase
	// a lower entry or transfer it across a summon replacement.
	set(a, mobile.location())
	set(c, mobile.location())
	summonPet(a)
	a.pet.pos = mobile.location()
	a.publishPeer()
	mobile.forgetGuardTarget()
	must(a.land(mobile, now, 12))
	must(c.land(mobile, now, 25))
	if a.career != nil {
		must(a.landFrom(mobile, now, 40, false, nil, a.pet.id))
	} else {
		mobile.guardHit(now, 40, guardFocus{a.actor, a.pet.id})
	}
	a.chooseGuardTarget(mobile, now)
	if mobile.focus.pet != a.pet.id || mobile.threats[guardFocus{a.actor, a.pet.id}].damage != 40 || len(mobile.threats) != 3 || mobile.threats[guardFocus{owner: c.actor}].damage != 25 {
		t.Fatal("creature hate", mobile.focus, mobile.threats)
	}
	command(a, 19)
	a.chooseGuardTarget(mobile, now)
	if mobile.focus.owner != c.actor || len(mobile.threats) != 2 {
		t.Fatal("fallback after recall", mobile.threats)
	}
	must(a.land(mobile, now, 20))
	c.chooseGuardTarget(mobile, now)
	if mobile.focus.owner != a.actor {
		t.Fatal("cumulative hate")
	}
	mobile.reduceGuardHate(now, guardFocus{owner: a.actor}, -10000)
	c.chooseGuardTarget(mobile, now)
	if mobile.focus.owner != c.actor {
		t.Fatal("targeted hate reduction")
	}
	mobile.reduceGuardHate(now, guardFocus{}, -100000)
	c.chooseGuardTarget(mobile, now.Add(24*time.Second))
	if len(mobile.threats) != 0 || mobile.focus.owner != nil {
		t.Fatal("global hate reduction")
	}
	// A second summon, learned at the trainer, uses ordinary four-minute upkeep.
	launch(c, 25)
	castAt := c.ready
	fn := c.pending[0].support
	c.pending = nil
	must(fn(castAt))
	if c.pet.id == 0 || c.pet.template.npc.ID != 14663 || c.mp != 1951 || c.count(1458) != 13 {
		t.Fatal("mechanic", c.mp, c.count(1458))
	}
	must(c.companionTick(castAt.Add(239 * time.Second)))
	if c.count(1458) != 13 {
		t.Fatal("early upkeep")
	}
	must(c.companionTick(castAt.Add(240 * time.Second)))
	if c.count(1458) != 9 {
		t.Fatal("missed upkeep")
	}
	command(c, 52)
	// Exercise all resolved ranks, including templates reserved for other classes.
	if len(p.gludio.bySkill) != 860 {
		t.Fatal("catalog size", len(p.gludio.bySkill))
	}
	for key, w := range p.gludio.bySkill {
		if w.template.stats["org_hp"] <= 0 || w.template.summon != w || w.template.npc.ID != w.NPCID {
			t.Fatal("invalid rank", key)
		}
	}

	for _, class := range []int32{11, 26, 39, 56, 57, 118} {
		var count int
		for _, v := range p.classes[class].training {
			if p.gludio.bySkill[[2]int32{v.ID, v.Level}] != nil && v.Def.ID == v.ID {
				count++
			}
		}
		if count == 0 || count != len(p.gludio.Lessons[class]) {
			t.Fatal("missing training", class, count, len(p.gludio.Lessons[class]))
		}
	}
	// Every base and enchanted rank through the same casting and resource path. The catalog
	// fixture supplies ranks directly; it does not grant them to the Warsmith.
	for _, item := range []int32{1458, 1459, 1460, 1461, 8872} {
		must(c.exchange(func(ctx context.Context, q *storage.Queries) error { return c.give(ctx, q, item, 50000) }))
	}
	seen := map[uint32]bool{}
	checkPowers := func() {
		t.Helper()
		for action, skill := range p.gludio.Powers[c.pet.template.npc.ID] {
			if seen[action] {
				continue
			}
			seen[action] = true
			at := position(c.selected)
			dummy := &npc{castleGuard: true, id: 998, data: mobile.data, hp: 10000000, maxHP: 10000000, point: at}
			prev := battle.guards
			battle.guards = []*npc{dummy}
			c.visible[dummy.id] = dummy
			c.pet.pos = at
			c.target = dummy.id
			if skill.ID == 4707 {
				c.target = c.actor.id
			}
			if skill.Target == "AREA_CORPSE_MOB" {
				c.visible[999] = &npc{id: 999, data: &npcData{Type: "Monster"}, point: at, revive: time.Now().Add(time.Hour)}
				c.target = 999
			}
			if c.career != nil && !c.pet.servitor() {
				checkSiegePetPower(t, c, dummy, action, skill)
				battle.guards = prev
				delete(c.visible, dummy.id)
				continue
			}
			c.companion.ready = time.Time{}
			if c.pet.servitor() {
				c.companion.mp = 5000
			}
			mp := c.companion.mp
			command(c, int32(action))
			cast := c.companion.cast
			if cast == nil || cast.w != skill {
				t.Fatal("command", action, skill, mp, c.pet.id, c.companion.hp)
			}
			command(c, int32(action))
			if c.companion.cast != cast {
				t.Fatal("duplicate cast", action)
			}
			must(c.finishCompanion(cast.finish, func(int) int { return 0 }))
			if c.pet.id != 0 && c.companion.mp != mp-skill.MPConsume-skill.MPInitialConsume {
				t.Fatal("power MP", action)
			}
			if skill.Power > 0 && dummy.hp == dummy.maxHP {
				t.Fatal("no damage", action, skill)
			}
			if skill.ID == 4259 || skill.ID == 5140 {
				boundary := cast.finish.Add(3330 * time.Millisecond)
				dummy.tickCurses(boundary.Add(-time.Millisecond))
				if dummy.hp != dummy.maxHP {
					t.Fatal("early tick", action)
				}
				dummy.tickCurses(boundary)
				if dummy.hp >= dummy.maxHP {
					t.Fatal("missing tick", action)
				}
			}
			if skill.ID == 4706 && dummy.focus.pet != c.pet.id {
				t.Fatal("nightshade aggro")
			}
			if skill.ID == 4711 && !c.companion.defend.After(cast.finish) {
				t.Fatal("defence")
			}
			if skill.ID == 4139 && c.pet.id != 0 && !c.pet.dead {
				t.Fatal("suicide")
			}
			battle.guards = prev
			delete(c.visible, dummy.id)
		}
	}
	castClock := now.Add(6 * time.Minute)
	for i := range p.gludio.Summons {
		w := &p.gludio.Summons[i]
		set(c, point{-18100, 110000, -2800})
		c.target = 0
		if w.Corpse {
			body := &npc{id: 999, data: &npcData{Type: "Monster"}, point: position(c.selected), revive: castClock.Add(time.Minute)}
			c.visible[999] = body
			c.target = 999
		}
		c.ready = time.Time{}
		delete(c.skillReuse, w.ID)
		c.mp = 2000
		stock := c.count(w.ItemConsumeID)
		must(c.summonServitor(castClock, w))
		if len(c.pending) != 1 || stock-c.count(w.ItemConsumeID) != w.ItemConsumeCount {
			t.Fatal("cast", w.ID, w.Rank)
		}
		apply := c.pending[0].support
		c.pending = nil
		must(apply(c.ready))
		if !c.pet.servitor() || c.pet.template.npc.ID != w.NPCID || c.mp != 2000-w.MPConsume-w.MPInitialConsume {
			t.Fatal("effect", w.ID, w.Rank)
		}
		if w.Corpse && c.summonBody(c.visible[999], c.ready, w.EffectRange, true) {
			t.Fatal("reused corpse")
		}
		checkPowers()
		if w.Rank == 1 && (w.ID == 299 || w.ID == 448) {
			c.target = 19210001
			c.pet.pos = position(c.selected)
			action := int32(41)
			if w.ID == 448 {
				action = 1039
				command(c, action)
				if c.companion.shot != 0 || c.count(8872) != 50000 {
					t.Fatal("forbidden cannon zone")
				}
			}
			set(c, point{-18400, 114100, -2800})
			c.pet.pos = position(c.selected)
			before := battle.durability[c.target]
			command(c, action)
			if c.companion.hit.IsZero() {
				t.Fatal("no artillery", w.ID, before)
			}
			must(c.companionTick(c.companion.hit))
			if battle.durability[c.target] >= before {
				t.Fatal("no gate damage", w.ID)
			}
			if w.ID == 448 {
				c.target = 19210002
				must(c.commandCompanion(1040, c.companion.ready))
				if c.companion.shot != 5111 || c.companion.hit.IsZero() {
					t.Fatal("Big Bang")
				}
				must(c.companionTick(c.companion.hit))
			}
			if w.ID == 448 && c.count(8872) != 49991 {
				t.Fatal("powder")
			}
		}
		command(c, 52)
	}
	set(c, point{-18100, 110000, -2800})
	c.ready = time.Time{}

	for _, flute := range []int32{3500, 3501} {
		must(c.exchange(func(ctx context.Context, q *storage.Queries) error { return c.give(ctx, q, flute, 1) }))
		use := packet{0x14}.ints(c.itemObject(flute), 0)
		must(c.process(ctx, use))
		if c.pet.id == 0 {
			t.Fatal("hatchling", flute)
		}
		checkPowers()
		mp := siegePetMP(c)
		command(c, 19)
		must(c.process(ctx, use))
		if c.pet.id == 0 || siegePetMP(c) != mp {
			t.Fatal("restored mana", mp, siegePetMP(c))
		}
		command(c, 19)
	}
	if len(seen) != 32 {
		t.Fatal("missing actions", seen)
	}
	after := a.health
	must(a.respondWithRoll(mage, hit, roll))
	if a.health != after {
		t.Fatal("duplicate hit")
	}
	b.takeDamageAt(b.health*.65, now)
	injured := b.health
	must(b.respondWithRoll(healer, now, roll))
	if healer.casting == nil || healer.casting.finish.IsZero() {
		t.Fatal("heal cast")
	}
	must(b.respondWithRoll(healer, healer.casting.finish, roll))
	if b.health <= injured {
		t.Fatal("heal")
	}
	pit := point{-18100, 111000, -2500}
	set(a, pit)
	set(b, pit)
	speed := a.speed()
	must(a.trapTick(now))
	must(b.trapTick(now))
	if !a.swamp || a.speed() >= speed || b.swamp {
		t.Fatal("slow")
	}
	hpBefore := a.health
	must(a.trapTick(now.Add(time.Second)))
	if a.health != hpBefore-200 {
		t.Fatal("trap hp", hpBefore, a.health)
	}
	flame := battle.towers[3]
	set(b, flame.point)
	must(b.land(flame, now, flame.maxHP))
	if flame.destroyed.Load() {
		t.Fatal("defender damaged tower")
	}
	set(c, flame.point)
	must(c.land(flame, now, flame.maxHP))
	must(a.trapTick(now.Add(6 * time.Second)))
	if !flame.destroyed.Load() || a.swamp || a.speed() != speed || a.health != hpBefore-200 {
		t.Fatal("trap disabled")
	}
	mage.health(now, mage.maxHP)
	if mage.health(now.Add(24*time.Hour), 0) != 0 {
		t.Fatal("hired guard respawn")
	}
	set(a, flame.point)
	must(a.syncNPCs())
	if a.visible[flame.id] != flame {
		t.Fatal("missing tower")
	}
	must(a.transferGludio(ctx, battle))
	must(a.syncNPCs())
	if a.visible[flame.id] != a.battlefield.towers[3] {
		t.Fatal("stale tower")
	}
	row, err := g.q.CastleStatus(ctx, 1)
	must(err)
	if string(row.Fortifications) != "{}" || string(row.Mercenaries) != "[]" || len(a.battlefield.traps) != 0 || a.battlefield.towers[3].destroyed.Load() || a.battlefield.durability[19210003] != f.walls[19210003].HP {
		t.Fatal("reset after conquest")
	}
	// Use a real fresh session and a new object ID on each reconnect.
	g.geo, e = parseRegion(flatMap(0))
	must(e)
	b.leave()
	b = login(cb)
	summonPet(b)
	naked := siegeWolfStats(b, now)
	giveGear := func(item int32) int32 {
		must(b.exchange(func(ctx context.Context, q *storage.Queries) error { return b.give(ctx, q, item, 1) }))
		obj := b.itemObject(item)
		for range 2 {
			must(b.process(ctx, packet{0x8b}.ints(obj, 1)))
		}
		if b.career != nil {
			for _, v := range b.career.pet.bag {
				if v.ItemID == item {
					obj = v.ObjectID
					break
				}
			}
		}
		must(b.process(ctx, packet{0x8a}.ints(obj)))
		return obj
	}
	weapon, armor, wrong := giveGear(2505), giveGear(2506), giveGear(3912)
	dressed := siegeWolfStats(b, now)
	// The profession inventory accepts other species in the bag, but
	// must reject equipping their armor. The siege bag rejects the transfer.
	if b.career == nil {
		if b.itemObject(3912) != wrong || len(siegeWolfBag(b)) != 2 {
			t.Fatal("wrong species transfer")
		}
	} else {
		if b.itemObject(3912) != 0 || len(siegeWolfBag(b)) != 3 || siegeWolfBag(b).gear() != [2]int32{2505, 2506} {
			t.Fatal("pet inventory", b.itemObject(3912), len(siegeWolfBag(b)))
		}
		must(b.process(ctx, packet{0x8c}.ints(wrong, 1, 0)))
		if b.count(3912) != 1 || len(siegeWolfBag(b)) != 2 {
			t.Fatal("wrong species return")
		}
	}
	if siegeWolfBag(b).gear() != [2]int32{2505, 2506} || math.Abs(dressed.attack-4*factor(&p.mods.str, b.pet.template.npc.Stats.Str)*float64(b.pet.template.npc.Level+89)/100) > 1e-8 || dressed.defence <= naked.defence {
		t.Fatal("gear", naked, dressed, siegeWolfBag(b).gear(), weapon, armor, wrong)
	}
	control := b.petControl
	maxHP := checkStoredWolf(t, b, control)
	hitWolf := func(s *play, damage int32) {
		t.Helper()
		if s.career != nil {
			must(s.damageDuelPet(mobile, now, damage))
			return
		}
		s.damageCompanion(damage)
		must(s.persistPet(now, true))
	}
	now = time.Now()
	hitWolf(b, 7)
	oldID := b.pet.id
	b.leave()
	b = login(cb)
	if b.petControl != control || b.pet.id == oldID || checkStoredWolf(t, b, control) != maxHP-7 {
		t.Fatal("lost injury", b.companion.hp, maxHP)
	}
	if siegeWolfBag(b).gear() != [2]int32{2505, 2506} {
		t.Fatal("lost equipment")
	}
	for range 2 {
		must(b.process(ctx, packet{0x8c}.ints(weapon, 1, 0)))
	}
	if b.count(2505) != 1 || !returnedSiegeItem(b, 2505, weapon) || siegeWolfStats(b, now).attack != naked.attack {
		t.Fatal("weapon return")
	}
	hitWolf(b, maxHP)
	until := siegeWolfDeadline(b)
	if until != now.Add(24*time.Hour).UnixMilli() {
		t.Fatal("corpse lifetime", until)
	}
	if err := b.exchange(func(ctx context.Context, q *storage.Queries) error { return b.spend(ctx, q, b.findItem(collarID), 1) }); err != errRefused {
		t.Fatal("sold dead pet", err)
	}
	command(b, 19)
	if !b.pet.dead && !b.petDead() {
		t.Fatal("dismissed dead pet")
	}
	b.leave()
	b = login(cb)
	if (!b.pet.dead && !b.petDead()) || b.companion.hp != 0 || siegeWolfDeadline(b) != until || b.petControl != control {
		t.Fatal("dead after login")
	}
	must(b.process(ctx, packet{4}.ints(b.pet.id, 0, 0, 0).bytes(0)))
	scroll := packet{0x14}.ints(b.itemObject(6387), 0)
	must(b.process(ctx, scroll))
	must(b.process(ctx, scroll))
	if b.career != nil {
		due := b.career.revival.due
		if due.IsZero() || b.count(6387) != 1 {
			t.Fatal("wolf scroll", due, b.count(6387), b.target, b.pet.id)
		}
		must(b.tickWolfRevival(due))
		for _, wrong := range []int32{0, int32(nextRevivalRequest())} {
			for _, stale := range []int32{0, 1} {
				must(b.process(ctx, packet{0xc5}.ints(revivePrompt, stale, wrong)))
				if !b.career.pet.offered || !b.petDead() {
					t.Fatal("player response consumed pet offer")
				}
			}
		}
		must(b.process(ctx, packet{0xc5}.ints(revivePrompt, 1, int32(b.career.pet.reviveRequest))))
	} else {
		if len(b.pending) != 1 || b.count(6387) != 1 {
			t.Fatal("scroll", len(b.pending), b.target, b.pet.id, b.count(6387))
		}
		must(b.tick(b.ready))
	}
	if checkStoredWolf(t, b, control) != maxHP*65/100 {
		t.Fatal("revive", b.companion.hp)
	}
	hitWolf(b, maxHP)
	decay := b.decayPet
	if b.career != nil {
		decay = b.wolfDecay
		until++ // Career corpses survive the exact deadline.
	}
	must(decay(time.UnixMilli(until - 1)))
	if b.pet.id == 0 {
		t.Fatal("early decay")
	}
	must(decay(time.UnixMilli(until)))
	if b.pet.id != 0 || b.count(collarID) != 0 || !returnedSiegeItem(b, 2506, armor) || b.count(2506) != 1 {
		t.Fatal("expired pet")
	}
	// Expired pets are also retired with no session running.
	a.leave()
	a = login(ca)
	summonPet(a)
	hitWolf(a, checkStoredWolf(t, a, a.petControl))
	a.leave()
	g.active = map[string]bool{ca.owner: true}
	must(g.decayOfflinePets(ctx, time.UnixMilli(until)))
	checkCollar := func(want int) {
		var count int
		must(db.QueryRow("SELECT count(*) FROM interlude_items WHERE character_id=$1 AND item_id=2375", ca.id).Scan(&count))
		if count != want {
			t.Fatal("offline decay", count, want)
		}
	}
	checkCollar(1)
	delete(g.active, ca.owner)
	must(g.decayOfflinePets(ctx, time.UnixMilli(until)))
	checkCollar(0)

	c.leave()
	exec("UPDATE interlude_characters SET class_id=118,xp=$2,sp=3000000 WHERE object_id=$1", cc.id, p.experience.ToLevel[76]+20000000)
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6622,1)", cc.id)
	openEnchant := func() {
		c = login(cc)
		set(c, teacher.point)
		c.target = teacher.id
		c.visible[c.target] = teacher
		must(c.talk(teacher, 0))
		must(c.process(ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_EnchantSkillList", teacher.id))))
		if c.trainer != teacher.id {
			t.Fatal("enchant teacher", p.teachers[teacher.data.ID], c.selected.ClassID, c.base().level)
		}
	}
	openEnchant()
	request := func(op uint16, rank int32) packet { return packet{0xd0}.short(op).ints(13, rank) }
	must(c.process(ctx, request(6, 102)))
	if c.summonQuote != nil {
		t.Fatal("skipped rank")
	}
	xp, sp := c.selected.Xp, c.selected.Sp
	must(c.process(ctx, request(6, 101)))
	if c.summonQuote == nil {
		t.Fatal("missing quote", c.summonOptions())
	}
	for range 2 {
		must(c.enchantRequest(request(7, 101), func(int) int { return 0 }))
	}
	if c.count(6622) != 0 || c.selected.Xp != xp-3060000 || c.selected.Sp != sp-306000 {
		t.Fatal("enchant debit", xp-c.selected.Xp, sp-c.selected.Sp)
	}
	c.leave()
	openEnchant()
	must(c.process(ctx, request(6, 102)))
	if c.summonQuote == nil {
		t.Fatal("lost rank")
	}
	must(c.enchantRequest(request(7, 102), func(int) int { return 99 }))
	must(c.process(ctx, request(6, 101)))
	if c.summonQuote == nil || c.selected.Xp != xp-3060000 || c.selected.Sp != sp-306000 {
		t.Fatal("failed enchant reset")
	}
	must(c.process(ctx, request(7, 101)))
	if c.summonQuote != nil || c.selected.Xp != xp-3060000 || c.selected.Sp != sp-306000 {
		t.Fatal("missing book")
	}
	must(c.process(ctx, request(6, 101)))
	if c.summonQuote == nil {
		t.Fatal("enchant without book")
	}

}

func TestGludioContracts(t *testing.T) {
	for _, tc := range []struct {
		name              string
		valid, dawn, dusk bool
		buy, place        string
	}{
		{"closed", false, false, false, "", ""},
		{"neutral", true, false, false, "12", "1256"},
		{"dawn", true, true, false, "1245", "12456"},
		{"dusk", true, false, true, "6", "6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := storage.InterludeCastle{SealValidation: tc.valid, Dawn: tc.dawn, Dusk: tc.dusk}
			for _, v := range "12456" {
				offer := castleContract{Group: v - '0'}
				if offer.allowed(row, true) != strings.ContainsRune(tc.buy, v) || offer.allowed(row, false) != strings.ContainsRune(tc.place, v) {
					t.Fatal(v)
				}
			}
		})
	}
}
func TestGludioResistance(t *testing.T) {
	d := &npcData{SkillList: []npcSkillRef{{ID: 4045, Level: "1"}}}
	d.Stats.Defence.Magic = 100
	mods := &statMods{}
	for i := range mods.men {
		mods.men[i] = 1
	}
	w := attackSkill{id: 1092, curse: &npcCurse{}, activation: 70}
	if w.curseChance(d, mods, 100, 1) != 0 {
		t.Fatal("fear")
	}
	w.id = 1097
	slow := w.curseChance(d, mods, 100, 1)
	d.SkillList = nil
	if slow < 10 || slow >= w.curseChance(d, mods, 100, 1) {
		t.Fatal("sleep resistance", slow)
	}
}

func TestGludioPowerTime(t *testing.T) {
	w := companionPower{HitTime: 1100, CoolTime: 400, ReuseDelay: 12000}
	if hit, reuse := w.timing(600); hit != 750 || reuse != 6660 {
		t.Fatal(hit, reuse)
	}
	w.Magic, w.StaticReuse = true, true
	if hit, reuse := w.timing(1200); hit != 550 || reuse != 12000 {
		t.Fatal(hit, reuse)
	}
	w.Magic = false
	if hit, _ := w.timing(1200); hit != 500 {
		t.Fatal(hit)
	}
}

func TestGludioVictoryAtCapture(t *testing.T) {
	dsn := os.Getenv("TEST_QUEST404_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	for _, tc := range []struct {
		name          string
		before, after int32
		final         bool
	}{
		{"leave during siege", 7, 0, false},
		{"join during siege", 0, 7, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if e := db.Close(); e != nil {
					t.Error(e)
				}
			}()
			// Keep the temporary siege tables on one connection across capture and reload.
			db.SetMaxOpenConns(1)
			const winner, other int32 = 1, 2
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			for _, table := range []string{"interlude_castles", "interlude_clans", "interlude_attackers"} {
				exec("CREATE TEMP TABLE " + table + " (LIKE " + table + " INCLUDING ALL)")
			}
			exec("INSERT INTO pg_temp.interlude_castles(castle,start_at) VALUES(1,now()-interval '10 minutes')")
			exec("INSERT INTO pg_temp.interlude_clans(leader,name,rank,alliance) VALUES($1,'Alpha',4,7),($2,'Beta',4,$3)", winner, other, tc.before)
			exec("INSERT INTO pg_temp.interlude_attackers(castle,start_at,clan) SELECT castle,start_at,leader FROM pg_temp.interlude_castles CROSS JOIN pg_temp.interlude_clans")
			g := &Game{db: db, q: storage.New(db)}
			g.gludio = &castleMap{}
			s := &play{game: g, ctx: ctx, life: life{actor: &participant{id: winner}}}
			f, err := s.refreshCastle(time.Now())
			if err != nil || f == nil || len(f.castle.Attackers) != 2 {
				t.Fatalf("expected two attackers at start, err=%v", err)
			}
			s.battlefield = f
			exec("UPDATE pg_temp.interlude_clans SET alliance=$1 WHERE leader=$2", tc.after, other)
			if err := s.transferGludio(ctx, f); err != nil {
				t.Fatal(err)
			}
			if err := s.transferGludio(ctx, f); err != errRefused {
				t.Fatalf("replayed capture: %v", err)
			}
			row, err := g.q.CastleStatus(ctx, 1)
			if err != nil || !row.Lord.Valid || row.Lord.Int32 != winner || !f.retired.Load() {
				t.Fatalf("capture failed: lord=%v err=%v", row.Lord, err)
			}
			next := s.battlefield
			if tc.final {
				if next != nil || row.Phase != 0 || !row.StartAt.After(time.Now()) {
					t.Fatal("united attackers should end the siege")
				}
			} else if next == nil || row.Phase != 1 || !row.StartAt.Equal(f.start) || !next.castle.Defenders[winner] || !next.castle.Attackers[other] {
				t.Fatal("former ally should attack the new lord in phase 1")
			}
		})
	}
}
