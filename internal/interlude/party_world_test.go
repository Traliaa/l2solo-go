package interlude

import (
	"context"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkPartyWorld(t *testing.T, p gamePack) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var g *Game
	pos := p.classes[0].points[0]
	join := func() *play {
		ctx, _, conn, c := quest404Database(t)
		if g == nil {
			g = &Game{gamePack: p, db: conn, q: storage.New(conn), reference: time.Now()}
		}
		_, err := conn.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=11,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, p.experience.ToLevel[25], pos.x, pos.y, pos.z)
		must(err)
		s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.pathDraw = func(int) int { return 0 }
		t.Cleanup(s.leave)
		must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, 3501, 1) }))
		must(s.process(ctx, packet{0x14}.ints(s.findItem(3501).ObjectID, 0)))
		return s
	}
	a, b := join(), join()
	if _, ok := p.defs[8871]; !ok {
		t.Fatal("Strategy Guide missing from inventory types")
	}
	must(a.exchange(func(ctx context.Context, q *storage.Queries) error { return a.give(ctx, q, 8871, 1) }))
	must(a.process(a.ctx, packet{0x29}.text(b.actor.name).ints(4)))
	must(b.process(b.ctx, packet{0x2a}.ints(1)))
	if !a.actor.roster().contains(b.actor.id) {
		t.Fatal("party")
	}
	now := time.Now()
	for _, s := range []*play{a, b, a} {
		must(s.syncPeers())
		must(s.partyTick(now))
	}
	drop := func(id, item, count int32) {
		v := &pile{id: id, item: item, count: count, point: pos, owner: b.actor.id, at: now, duration: time.Minute}
		g.ground.items = map[int32]*pile{id: v}
		must(a.syncLoot(now))
		must(a.pick(id, now))
		must(b.syncPartyLoot())
		if len(g.ground.items) != 0 {
			t.Fatal("not picked", id)
		}
	}
	c, d := join(), join()
	must(c.process(c.ctx, packet{0x29}.text(d.actor.name).ints(1)))
	must(d.process(d.ctx, packet{0x2a}.ints(1)))
	must(a.process(a.ctx, packet{0xd0}.short(13).text(d.actor.name)))
	must(c.process(c.ctx, packet{0xd0}.short(14).ints(1)))
	if !a.actor.roster().contains(d.actor.id) || a.count(8871) != 1 {
		t.Fatal("channel invite")
	}
	must(c.process(c.ctx, packet{0xaa}.ints(96)))
	c.leave()
	d.leave()
	must(a.syncPeers())
	must(b.syncPeers())
	drop(12341, 57, 7)
	if a.count(57) != 127 || b.count(57) != 126 {
		t.Fatal("adena split", a.count(57), b.count(57))
	}
	drop(12342, 2515, 2)
	if a.count(2515) != 0 || b.count(2515) != 2 {
		t.Fatal("turn", a.count(2515), b.count(2515))
	}
	corpse := &npc{data: &npcData{Type: "Monster"}, point: pos}
	corpse.revive = now.Add(time.Minute)
	corpse.spoil = &spoilClaim{owner: b.actor.id, loot: map[int32]int32{2515: 100000000}}
	must(a.sweep(corpse, now))
	if corpse.spoil == nil || corpse.spoil.busy {
		t.Fatal("overweight sweep consumed claim")
	}
	corpse.spoil.loot[2515] = 3
	beforeMP := a.mp
	if beforeMP < 3 {
		t.Fatal("missing sweep MP")
	}
	sweep := impact{spell: &attackSkill{id: 42, rank: 1, cost: 3}, sweepClaim: corpse.spoil}
	must(a.finishSweep(corpse, now, &sweep))
	must(a.finishSweep(corpse, now, &sweep))
	if a.mp != beforeMP-3 || corpse.spoil != nil {
		t.Fatal("sweep settlement", beforeMP, a.mp)
	}
	must(b.syncPartyLoot())
	if a.count(2515) != 3 || b.count(2515) != 2 {
		t.Fatal("sweep", a.count(2515), b.count(2515))
	}
	r := a.actor.party.Load()
	if err := a.shareLoot(r, map[int32]int32{57: 5, 999999: 1}, pos, false); err == nil {
		t.Fatal("invalid distribution accepted")
	}
	must(a.loadBags(a.ctx))
	must(b.loadBags(b.ctx))
	if a.count(57) != 127 || b.count(57) != 126 {
		t.Fatal("rollback")
	}
	// Both owners race to pick the same pile. Only one reservation may pay out.
	shared := &pile{id: 12343, item: 57, count: 10, point: pos, owner: a.actor.id, at: now, duration: time.Minute}
	g.ground.items = map[int32]*pile{shared.id: shared}
	must(a.syncLoot(now))
	must(b.syncLoot(now))
	done := make(chan error, 2)
	for _, s := range []*play{a, b} {
		go func() { done <- s.pick(shared.id, now) }()
	}
	one, two := <-done, <-done
	must(one)
	must(two)
	must(a.syncPartyLoot())
	must(b.syncPartyLoot())
	if a.count(57) != 132 || b.count(57) != 131 {
		t.Fatal("duplicate pickup", a.count(57), b.count(57))
	}
	root := os.Getenv("TEST_CT0_0127")
	defs := map[int32]*npcData{}
	for _, name := range []string{"25000-25099.xml", "25100-25199.xml", "20900-20999.xml"} {
		rows, err := readXMLNPCBatch(filepath.Join(root, "data", "stats", "npcs", name))
		must(err)
		for _, d := range rows {
			defs[d.ID] = d
		}
	}
	// No damage from the second player. The party share still reaches both pets.
	mob := &npc{data: defs[20926], point: pos, hp: 3, maxHP: 3, respawn: time.Minute}
	beforeA, beforeB := a.career.pet.xp.current, b.career.pet.xp.current
	must(a.land(mob, now, 3))
	must(a.syncPetReward())
	must(b.syncPetReward())
	if a.actor.progress.Load() == nil || b.actor.progress.Load() == nil || a.career.pet.xp.current <= beforeA || b.career.pet.xp.current <= beforeB {
		t.Fatal("party xp", a.career.pet.xp, b.career.pet.xp)
	}
	for _, test := range []struct {
		id, skill int32
		group     string
	}{{25038, 4182, "POISON"}, {25001, 4197, "ROOT_MAGICALLY"}, {25023, 4183, "PA_DOWN"}, {25140, 4184, "ATTACK_TIME_UP"}} {
		isolated := gamePack{mods: p.mods, npcs: cells{}}
		roll := func(int32) int32 { return 0 }
		party, err := isolated.addRaid(raidSpawn{id: test.id, x: pos.x, y: pos.y, z: pos.z, delay: 1, hp: 1000000, mp: 100000}, defs, roll)
		must(err)
		n := party.boss
		isolated.npcs = cells{{}: {n}}
		must(isolated.loadMonsterDots(root))
		var skill *attackSkill
		for _, bucket := range n.data.dotSkills {
			for _, w := range bucket {
				if w.id == test.skill {
					skill = w
				}
			}
		}
		if skill == nil {
			t.Fatal("missing original skill", test)
		}
		pet := a.career.pet.actor
		if a.startMonsterCast(n, skill, now, pos, a.pet.pos, pet) == nil || len(n.magic.targets) != 4 {
			t.Fatal("cast targets", test, len(n.magic.targets))
		}
		if test.skill == 4182 {
			must(b.dismissPet())
			must(b.process(b.ctx, packet{0x14}.ints(b.findItem(3501).ObjectID, 0)))
		}
		a.finishAreaPoison(n, n.ready.Add(-shieldFlight), roll)
		b.finishAreaPoison(n, n.ready, roll)
		must(a.tickPetArea(n.ready))
		must(b.tickPetArea(n.ready))
		h, ok := a.career.pet.ailments[test.group]
		if !ok {
			t.Fatal("missing pet effect", test, skill.activation, skill.magicLevel)
		}
		if test.skill == 4182 {
			if len(b.career.pet.ailments) > 0 {
				t.Fatal("effect applied to new summon")
			}
			hp := a.career.pet.hp
			must(a.tickPetArea(h.next))
			if a.career.pet.hp >= hp || a.career.pet.hp < 1 {
				t.Fatal("poison", hp, a.career.pet.hp)
			}
			must(a.syncPeers())
		} else if _, ok = b.career.pet.ailments[test.group]; !ok {
			t.Fatal("second pet", test)
		}
		if test.skill == 4197 && !a.petRooted(n.ready) {
			t.Fatal("root")
		}
		if test.skill == 4197 {
			must(a.dismissPet())
			must(a.process(a.ctx, packet{0x14}.ints(a.findItem(3501).ObjectID, 0)))
			if !a.petRooted(n.ready) {
				t.Fatal("lost root on summon")
			}
			h = a.career.pet.ailments[test.group]
			must(b.syncPeers())
		}
		before, after := a.petStats(n.ready), a.petStats(h.until)
		if test.skill == 4183 && before.attack >= after.attack || test.skill == 4184 && before.speed >= after.speed {
			t.Fatal("missing stat change", test)
		}
		must(a.tickPetArea(h.until))
		end := h.until
		if v := b.career.pet.ailments[test.group].until; v.After(end) {
			end = v
		}
		must(b.tickPetArea(end))
		if len(a.career.pet.ailments) != 0 || len(b.career.pet.ailments) != 0 {
			t.Fatal("expiration")
		}
		now = end
	}
	// Finish with the original cancel and physical AoE from one boss.
	src := defs[25063]
	n := &npc{id: 999, data: src, point: pos, hp: 10000}
	lab := gamePack{mods: p.mods, npcs: cells{{}: {n}}}
	must(lab.loadMonsterDots(root))
	cast := func(id int32) {
		t.Helper()
		for _, w := range n.data.dotSkills[0] {
			if w.id != id {
				continue
			}
			if a.startMonsterCast(n, w, now, pos, a.pet.pos, a.career.pet.actor) == nil {
				t.Fatal("no area cast", id)
			}
			a.finishAreaPoison(n, n.ready, func(int32) int32 { return 0 })
			must(a.tickPetArea(n.ready))
			must(b.tickPetArea(n.ready))
			now = n.ready
			return
		}
		t.Fatal("missing skill", id)
	}
	must(a.petTimer(4215, now.Add(time.Minute), 0, 0))
	cast(4177)
	if len(a.career.pet.effects) != 0 {
		t.Fatal("pet cancel")
	}
	must(a.dismissPet())
	must(a.process(a.ctx, packet{0x14}.ints(a.findItem(3501).ObjectID, 0)))
	if len(a.career.pet.effects) != 0 {
		t.Fatal("canceled effect restored")
	}
	must(a.syncPeers())
	must(b.syncPeers())
	hpA, hpB := a.career.pet.hp, b.career.pet.hp
	cast(4737)
	if a.career.pet.hp >= hpA || b.career.pet.hp >= hpB {
		t.Fatal("area hit missed pets", hpA, hpB, a.career.pet.hp, b.career.pet.hp)
	}
	for _, s := range []*play{a, b} {
		row, err := s.activePet(s.ctx)
		must(err)
		if row.Hp != s.career.pet.hp {
			t.Fatal("pet HP not persisted")
		}
	}
}
