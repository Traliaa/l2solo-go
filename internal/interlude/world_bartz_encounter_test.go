package interlude

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestWorldOneTrio has verified an empty disposable PostgreSQL cluster.
// The encounter is registered through CT0 rather than inserted into the AI.
func testBartzRaidStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := g.db.ExecContext(ctx, query, args...)
		must(err)
	}
	mass := os.Getenv("TEST_TRIO_MASS") == "1"
	route := os.Getenv("TEST_TRIO_ROUTE") == "1"
	coach := os.Getenv("TEST_TRIO_COACH") == "1"
	initialXP := int64(200000)
	if coach {
		t.Setenv("L2SOLO_BARTZ_RAID_COACH", "1")
		initialXP = 360000
	}
	if route {
		initialXP = 410000
	}
	coalition := os.Getenv("TEST_TRIO_COALITION") == "1"
	supply := os.Getenv("TEST_TRIO_SUPPLY") == "1"
	buy := os.Getenv("TEST_TRIO_RAID_BUY") == "1"
	treasury := os.Getenv("TEST_TRIO_TREASURY") == "1"
	kit := os.Getenv("TEST_TRIO_RAID_KIT") == "1" || buy
	if buy {
		t.Setenv("L2SOLO_BARTZ_RAID_BUY", "1")
		t.Setenv("L2SOLO_BARTZ_RAID_PLAN", "1")
	}
	fund := os.Getenv("TEST_TRIO_CLAN_FUND") == "1"
	if kit {
		t.Setenv("L2SOLO_BARTZ_RAID_KIT", "1")
		t.Setenv("L2SOLO_BARTZ_RAID_LOOT", "1")
	} else {
		t.Setenv("L2SOLO_BARTZ_RAID_KIT", "")
	}
	if fund {
		t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "1")
		t.Setenv("L2SOLO_BARTZ_CLAN_FUND", "1")
	}
	march := os.Getenv("TEST_TRIO_RAID_TRAVEL") == "1"
	create := os.Getenv("TEST_TRIO_CLAN_CREATE") == "1"
	if march {
		t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "1")
	}
	if create {
		t.Setenv("L2SOLO_BARTZ_CLAN_CREATE", "1")
		t.Setenv("L2SOLO_BARTZ_CLAN_GROWTH", "1")
	}
	growth := os.Getenv("TEST_TRIO_CLAN_GROWTH") == "1"
	if mass {
		t.Setenv("L2SOLO_BARTZ_MASS", "1")
		t.Setenv("L2SOLO_BARTZ_RAID", "")
	} else {
		t.Setenv("L2SOLO_BARTZ_RAID", "1")
	}
	if growth {
		t.Setenv("L2SOLO_BARTZ_CLAN", "1")
		t.Setenv("L2SOLO_BARTZ_CLAN_GROWTH", "1")
	}
	clans := os.Getenv("L2SOLO_BARTZ_CLAN") == "1"
	home := point{-71354, 258267, -3104}
	c := g.classes[0]
	c.maxLoad = 50000
	c.pAtk, c.pDef, c.pSpeed, c.reach = 100, 100, 450, 100
	c.curve = &experienceData{Max: 22, ToLevel: make([]int64, 23)}
	if route || coach {
		c.curve = &experienceData{Max: 43, ToLevel: make([]int64, 44)}
	}
	g.experience = c.curve
	c.gains = map[int]levelGain{}
	for i := 1; i < len(c.curve.ToLevel); i++ {
		c.curve.ToLevel[i] = int64(i * 10000)
		c.gains[i] = levelGain{Level: i, HP: 1000, MP: 400}
	}
	g.classes[0] = c
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 4: json.RawMessage("[]")}
	mixedTemplates(g, c)
	c.class = 4
	if coach {
		c.training = append(c.training, skillLearn{ID: 28, Level: 12, Required: 36, Def: raidCoachAggression()})
	}
	g.classes[4] = c
	g.defs = itemDefs{57: {slot: -1, stackable: true}}
	if treasury {
		h := kitArmor(6, 80)
		h.mask, h.grade, h.price, h.heavy = 64, "NONE", 2000, false
		g.defs[6105] = h
	}
	if kit {
		raidKitFixture(g)
	}
	g.npcs = cells{}
	if clans || create || fund || treasury || coalition {
		g.nobleSkills = []skillDefinition{{ID: 1323, DisplayLevel: 1}}
	}
	p := &huntingParty{home: home, origin: home}
	var guest *play
	var leader int32
	w := worldTrio{g: g, parties: []*huntingParty{p}}
	classes := []int32{4, 11, 15, 0}
	if supply && (os.Getenv("TEST_TRIO_AMMO") == "ss" || os.Getenv("TEST_TRIO_AMMO") == "arrow") {
		c.class = 7
		g.classes[7] = c
		g.kits[7] = json.RawMessage("[]")
		classes[1] = 7
	}
	if mass {
		g.defs[8871] = itemDef{slot: -1, stackable: true}
		classes = append(classes, 4, 11, 15)
		w.parties = append(w.parties, &huntingParty{home: home, origin: home})
	}
	for i, class := range classes {
		if (buy || coalition || route) && i == 3 {
			continue
		}
		user := fmt.Sprintf("w1_starter_%d", i+4)
		if i == 3 {
			user = "observer"
		}
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z,xp)
 VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6,$7) RETURNING object_id`, user, []string{"Tank", "Caster", "Healer", "Observer", "Shield", "Wizard", "Medic"}[i], class, home.x, home.y, home.z, initialXP).Scan(&id))
		exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		if i == 1 && os.Getenv("TEST_TRIO_OUTING") == "1" {
			exec("UPDATE interlude_characters SET pos_x=pos_x-600 WHERE object_id=$1", id)
		}
		if route {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,100000)", id)
		}
		if coalition {
			if i%4 == 0 {
				leader = id
				exec("INSERT INTO interlude_clans(leader,name,rank) VALUES ($1,$2,2)", id, []string{"Hunters", "Rangers"}[i/4])
			}
			exec("INSERT INTO interlude_members(member,clan) VALUES ($1,$2)", id, leader)
		}
		if buy && i != 3 {
			cash := 100000
			if os.Getenv("TEST_TRIO_URGENT") == "1" {
				cash = 12070
			}
			exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES ($1,1,1,7),($1,57,$2,-1)", id, cash)
		} else if kit && i != 3 {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1,1),($1,1060,20),($1,1835,100),($1,2509,100)", id)
		}
		if fund && i == 1 {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,100000)", id)
		}
		if class == 11 || class == 15 {
			exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,$2,1)", id, []int32{0, 1177, 1011}[i%4])
		}
		if coach && class == 4 {
			exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,28,12)", id)
		}
		if mass && i == 0 {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8871,1)", id)
		}
		if create && i == 0 {
			exec("UPDATE interlude_characters SET sp=25000 WHERE object_id=$1", id)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,700000)", id)
		}
		if create && i == 3 {
			exec("INSERT INTO interlude_clans(leader,name,rank) VALUES ($1,'IronOath',2)", id)
			exec("INSERT INTO interlude_members(member,clan) VALUES ($1,$1)", id)
		}
		if treasury && i == 0 {
			exec("UPDATE interlude_characters SET sp=100000 WHERE object_id=$1", id)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,2418000)", id)
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6105,1),($1,6105,1)", id)
		}
		if !coalition && !buy && !create && (treasury && i < 3 || fund && i == 0 || !treasury && !fund && clans && (i == 0 || i == 3)) {
			if i == 0 {
				leader = id
				rank := 3
				if fund || treasury {
					rank = 1
				}
				if growth {
					rank = 0
					exec("UPDATE interlude_characters SET sp=25000 WHERE object_id=$1", leader)
					exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,57,700000)", leader)
				}
				exec("INSERT INTO interlude_clans(leader,name,rank) VALUES ($1,'Hunters',$2)", leader, rank)
			}
			exec("INSERT INTO interlude_members(member,clan) VALUES ($1,$2)", id, leader)
		}
		s := &play{ctx: ctx, game: g, user: user, worldBot: i != 3, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		s.publishPeer()
		if i == 3 {
			guest = s
		} else {
			group := w.parties[i/4]
			group.members = append(group.members, s)
			w.members = append(w.members, s)
		}
	}
	now := time.Now()
	for _, group := range w.parties {
		if !group.assemble(now) {
			t.Fatal("party assembly")
		}
	}
	for _, s := range w.members {
		must(s.syncPeers())
	}
	if os.Getenv("TEST_TRIO_OUTING") == "1" {
		testBartzOutingStorage(t, p, now)
		return
	}
	if create {
		testBartzFoundStorage(t, &w, guest, now)
		return
	}
	if fund {
		testClanFundStorage(t, &w, guest, now)
		return
	}
	if supply {
		testClanSupplyStorage(t, &w, guest, now)
		return
	}
	if treasury {
		testClanPlansStorage(t, &w, guest, now)
		return
	}
	if clans && !buy && !coalition {
		if !p.members[0].actor.clan.leader || guest.actor.clan.id != leader {
			t.Fatal("clan not loaded on entry")
		}
		must(guest.process(ctx, packet{0x38}.text("кто онлайн?").ints(4)))
		must(guest.socialTick())
		reply := packet{0x4a}.ints(leader, 4).text("Tank").text("[Бот] В клане онлайн 2.")
		if bytes.Count(guest.Conn.(*packetSink).buf.Bytes(), reply) != 1 {
			t.Fatal("missing clan reply")
		}
		for _, s := range p.members {
			must(s.socialTick())
			if bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), reply) {
				t.Fatal("clan reply leaked")
			}
		}
		t.Log("clan loaded on entry, one reply to requesting member")
		if growth {
			testBartzRaiseStorage(t, p.members[0], guest, now)
			return
		}
	}
	boss := &npcData{ID: 25038, Type: "RaidBoss", Level: 20}
	guard := &npcData{ID: 25039, Type: "Monster", Level: 20}
	var privates raidPrivateList
	must(xml.Unmarshal([]byte(`<list name="Privates"><npc id="25039" count="1"/></list>`), &privates))
	if coach {
		privates.Members[0].Count = 2
		boss.Level, guard.Level = 36, 36
	}
	boss.Privates = []raidPrivateList{privates}
	if kit {
		// Give each fight its own three guaranteed rolls. A command channel
		// may give the two kills to different parties.
		for i, d := range []*npcData{guard, boss} {
			for j := range 3 {
				d.Groups = append(d.Groups, dropGroup{Chance: 100, Items: []dropEntry{{ID: int32(1864 + i*3 + j), Min: 1, Max: 1, Chance: 100}}})
			}
		}
	}
	for _, d := range []*npcData{boss, guard} {
		d.Stats.HP.Value = 300
		d.Stats.Defence.Physical, d.Stats.Defence.Magic = 50, 50
		d.Stats.Attack.Power, d.Stats.Attack.Speed, d.Stats.Attack.Reach = 2, 500, 90
		d.Reward.XP, d.Reward.SP = 900, 90
	}
	offsetX := int32(50)
	if buy {
		offsetX = 500
		n := &npc{id: 810033, point: home, data: &npcData{ID: 30101, Type: "Merchant", pages: map[int]string{0: `<html><body><a action="bypass -h npc_%objectId%_Buy 89">Shop</a></body></html>`}}}
		n.y += 60
		k := cellID(n.point)
		g.npcs[k] = append(g.npcs[k], n)
		g.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1060}, {ID: 1835}, {ID: 2509}}}}
		g.tax = map[int32]int32{}
		w.campus.index(g)
	}
	if march {
		offsetX = 1300
	}
	if route {
		offsetX = -6500
		boss.Level, guard.Level = 41, 41
		addRaidGateFixture(g, home)
	}
	r, err := g.addRaid(raidSpawn{id: boss.ID, x: home.x + offsetX, y: home.y, z: home.z, hp: 300, delay: 3600}, map[int32]*npcData{boss.ID: boss, guard.ID: guard}, func(int32) int32 { return 0 })
	must(err)
	if len(r.guards) != int(privates.Members[0].Count) {
		t.Fatal("guard registration")
	}
	if buy {
		r.boss.hp = 0
		r.hideUntil(now.Add(15 * time.Second))
	}
	for _, s := range w.members {
		must(s.syncNPCs())
	}
	if buy {
		testRaidSupplies(t, &w, r, now)
		now = now.Add(15 * time.Second)
	}
	if route {
		now = testRaidGatePayment(t, &w, r, now)
	}
	if os.Getenv("TEST_TRIO_STALL_TIMEOUT") == "1" {
		now = checkRaidStallTimeout(t, &w, r, now)
	}
	joined, walking := false, false
	var trail []point
	if os.Getenv("TEST_TRIO_TRAIL") == "1" {
		if !coalition || !march || route || buy {
			t.Fatal("TRAIL requires the two-clan walking scenario")
		}
		for _, s := range w.members {
			if position(s.selected) != home {
				t.Fatal("wrong departure point", s.user, position(s.selected))
			}
		}
		trail = prepareTrail(t, g, home)
	}
	var scheduled time.Time
	var registered *raidCoalition
	proposalTick := -1
	regroup := march && coalition && os.Getenv("TEST_TRIO_REGROUP") == "1"
	var loss time.Time
	resumed := false
	if regroup {
		g.restart.towns = map[string][]point{"talking_island_town": {home}}
	}
	veto := coalition && os.Getenv("TEST_TRIO_VETO") == "1"
	var victim *npc
	pullTick := -1
	var coached, taunt, covered bool
	navigate := os.Getenv("TEST_TRIO_NAVIGATOR") == "1"
	var navigator navigatorCheck
	for i := 0; i < 6500 && !r.down.Load(); i++ {
		now = now.Add(100 * time.Millisecond)
		must(w.partyTick(now))
		if navigate && !navigator.resumed {
			navigator.watch(t, p, r)
		}
		if i == 0 && trail != nil {
			checkTrailDeparture(t, &w, home, trail)
		}
		if coach {
			guard := r.guards[1]
			if !coalition && i == 0 && p.raid.target != r.guards[0] {
				t.Fatal("expected ordinary first pull")
			}
			if victim != nil {
				guard = victim
			}
			if pullTick < 0 && p.raid.target != nil && distance3(position(p.raid.mainTank().selected), r.guards[1].location()) <= 395 && distance3(position(p.raid.mainTank().selected), r.guards[0].location()) <= 395 {
				pullTick = i
				if p.raid.target == guard {
					guard = r.guards[0]
				}
				if p.raid.target == r.boss {
					t.Fatal("skipped guards")
				}
				victim = guard
				t.Log("distance before Aggression", distance3(position(p.raid.mainTank().selected), guard.location()))
				// A coalition may already have aggro on the other guard.
				// Give the medic a clear lead over passive aggro, well
				// below the 3403 hate of the actual Aggression skill.
				guard.mu.Lock()
				guard.provoke(p.raid.medic.actor)
				highest := guard.scriptedHate
				for _, hate := range guard.hate {
					highest = max(highest, hate)
				}
				guard.hate[p.raid.medic.actor] = highest + 100
				guard.mu.Unlock()
				if !p.raid.healerThreat(guard) {
					t.Fatal("fixture did not establish a live threat to the medic")
				}
			} else if pullTick >= 0 && i == pullTick+1 && p.raid.target != guard {
				t.Fatal("ignored guard threatening medic", i, p.raid.healerThreat(guard), distance3(position(p.raid.mainTank().selected), guard.location()), p.raid.target == nil)
			}
			if tank := p.raid.tank; tank != nil && p.raid.target == guard {
				coached = true
				for _, hit := range tank.pending {
					if hit.target == guard && hit.spell != nil && hit.spell.id == 28 {
						taunt = true
					}
				}
				covered = covered || taunt && botEnemy(guard) == tank.actor
			}
			if guard.hp > 0 && r.boss.hp < r.boss.maxHP {
				t.Fatal("skipped second guard")
			}
		}
		if regroup && !loss.IsZero() && !resumed {
			if p.raid.regroup != nil {
				if p.raid.regroup != registered || w.parties[1].raid.regroup != registered || p.members[0].actor.cc != nil || p.raid.travel != nil || r.guards[0].hp != r.guards[0].maxHP {
					t.Fatal("uncoordinated recovery")
				}
				continue
			}
			if p.raid.travel == nil || p.raid.travel.coalition != registered || now.Sub(loss) < time.Minute || w.members[4].health <= 0 {
				t.Fatal("lost regroup", now.Sub(loss), w.members[4].health)
			}
			resumed = true
			t.Log("both clans resumed after town recovery", now.Sub(loss))
		}
		if coalition && p.raid.travel != nil {
			tr := p.raid.travel
			if !march || tr.coalition == nil || w.parties[1].raid.travel != tr || p.raid.coalition != nil || registered != nil && registered != tr.coalition {
				t.Fatal("broken joint registration")
			}
			registered = tr.coalition
			for _, member := range w.members {
				if member.actor.cc != nil {
					t.Fatal("channel while marching")
				}
			}
		} else if coalition {
			if proposalTick < 0 {
				proposalTick = i
				c := p.raid.coalition
				if march {
					if registered == nil || registered != c {
						t.Fatal("registration lost on arrival")
					}
					if trail != nil {
						for _, s := range w.members {
							var cash int64
							must(g.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=57", s.actor.id).Scan(&cash))
							if cash != 0 || s.count(57) != 0 || position(s.selected) != trail[len(trail)-1] {
								t.Fatal("unexpected fare or raid landing", s.user, cash, position(s.selected))
							}
						}
						t.Log("six walkers used 4 instead of 5 clicks after CT0 postFilter, no fare")
					}
					for _, member := range w.members {
						if distance3(position(member.selected), home) < 500 {
							t.Fatal("member left behind", member.user)
						}
					}
				}
				if c == nil || c.confirmed || c.start.Before(now.Add(time.Second)) || !c.start.Equal(c.start.Truncate(5*time.Second)) || c != w.parties[1].raid.coalition {
					t.Fatal("expected shared proposal and scheduled start")
				}
				scheduled = c.start
				if veto {
					exec("INSERT INTO player_accounts(username,password_hash) VALUES ('late_guest','ordinary')")
					exec(`WITH guest AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
					VALUES ('late_guest',0,'LateGuest',0,0,0,0,0,82000,148600,-3464) RETURNING object_id)
					INSERT INTO interlude_members(member,clan) SELECT object_id,$1 FROM guest`, w.parties[1].members[0].actor.id)
				}
			}
			if veto && i > proposalTick {
				for _, q := range w.parties {
					if q.raid.coalition != nil || q.raid.plan != nil || q.raid.mass != nil || q.members[0].actor.cc != nil || r.guards[0].hp != r.guards[0].maxHP {
						t.Fatal("mixed clan not cancelled")
					}
				}
				if now.After(scheduled) {
					t.Log("offline fourth member vetoed both teams before launch")
					return
				}
			} else if i == proposalTick+1 && (p.raid.coalition == nil || !p.raid.coalition.confirmed) {
				t.Fatal("missing confirmation")
			}
			if now.Before(scheduled) && (p.members[0].actor.cc != nil || r.guards[0].hp != r.guards[0].maxHP) {
				t.Fatal("early coalition combat")
			}
			if r.boss.rights.channel != nil || r.guards[0].rights.channel != nil {
				t.Fatal("six hunters acquired exclusive rights")
			}
		}
		if march && p.raid.travel != nil {
			if p.members[0].actor.cc != nil || r.boss.hp != r.boss.maxHP {
				t.Fatal("engaged before arrival")
			}
			d := distance3(position(p.members[0].selected), home)
			walking = walking || d > 0 && d < 500
			if regroup && walking && loss.IsZero() {
				fallen := w.members[4]
				must(fallen.send(fallen.takeDamageAt(fallen.health, now)...))
				if fallen.health != 0 || fallen.actor.here.Load() != nil {
					t.Fatal("expected lethal damage")
				}
				fallen.publishPeer()
				loss = now
			}
		}
		if mass && !joined && p.members[0].actor.cc != nil {
			cc := p.members[0].actor.cc
			for _, s := range w.members {
				if cc == nil || s.actor.cc != cc {
					t.Fatal("missing shared command channel", s.user)
				}
			}
			joined = true
		}
		if r.boss.hp < r.boss.maxHP && r.guards[0].hp > 0 {
			t.Fatal("boss attacked before guard")
		}
	}
	if navigate && !navigator.resumed {
		t.Fatal("no recovery during raid approach")
	}
	if mass && !joined || march && !walking || regroup && !resumed {
		t.Fatal("incomplete raid approach", joined, walking, position(p.members[0].selected))
	}
	if !r.down.Load() {
		t.Fatal("raid did not finish", r.guards[0].hp, r.boss.hp, p.members[0].base().level, p.members[0].health)
	}
	if coach {
		if !coached || !taunt || !covered {
			t.Fatal("raid cover", coached, taunt, covered)
		}
		t.Log("CT0 Aggression redirected second guard from healer before boss kill")
	}
	if kit {
		verifyRaidKitStorage(t, &w, now, len(r.guards))
	}
	deadline, err := g.q.RaidDeadline(ctx, boss.ID)
	must(err)
	if deadline != r.boss.revive.UnixMilli() || deadline <= now.UnixMilli() {
		t.Fatal("raid deadline", deadline)
	}
	for _, s := range w.members {
		var xp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp))
		if xp <= initialXP {
			t.Fatal("no group reward", s.user, xp)
		}
	}
	if os.Getenv("TEST_TRIO_RAID_MODEL") == "1" {
		checkRaidModelStorage(t, &w, p, now)
	}
	if mass && p.members[0].count(8871) != 1 {
		t.Fatal("guide lost")
	}
	if coalition {
		for _, q := range w.parties {
			var members int
			must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_members WHERE clan=$1", q.members[0].actor.id).Scan(&members))
			if members != 3 || !q.clanTeam(q.members[0]) {
				t.Fatal("clan roster changed")
			}
		}
		t.Log("two clans confirmed, no exclusive rights for six characters")
	}
	t.Log("guard and boss defeated, respawn persisted, hunters rewarded", len(w.members))
}

func bartzMasterFixture(lead *play) {
	g := lead.game
	g.dwarves = &dwarfPack{destiny: true}
	n := &npc{id: 99999, point: position(lead.selected), data: &npcData{ID: 30109, Type: "VillageMasterFighter", pages: map[int]string{0: "<html><body></body></html>"}}}
	n.x += 100
	lead.visible = map[int32]*npc{n.id: n}
}

func testBartzFoundStorage(t *testing.T, w *worldTrio, guest *play, now time.Time) {
	t.Helper()
	ctx := t.Context()
	lead := w.members[0]
	id := lead.actor.id
	bartzMasterFixture(lead)
	// A player already owns the first name. A collision must not create
	// a partial membership or cause the bot to touch the existing clan.
	if p, err := w.tryBartzClanCreate(now); err != nil || p != nil || lead.actor.clan.id != 0 {
		t.Fatal("name collision", err, lead.actor.clan)
	}
	now = now.Add(16 * time.Second)
	if p, err := w.tryBartzClanCreate(now); err != nil || p != w.parties[0] {
		t.Fatal("clan creation", err, lead.actor.clan)
	}
	c := lead.actor.clan
	if c.id != id || !c.leader || c.rank != 0 || c.name == "IronOath" || !clanName.MatchString(c.name) || guest.actor.clan.name != "IronOath" {
		t.Fatal("unexpected founder or name", c, guest.actor.clan)
	}
	if acted, e := lead.tryBartzClanGrowth(now); e != nil || acted || lead.count(57) != 700000 || lead.selected.Sp != 25000 {
		t.Fatal("premature spending", e, acted)
	}
	if acted, e := lead.tryBartzClanGrowth(now.Add(61 * time.Second)); e != nil || !acted || lead.actor.clan.rank != 1 {
		t.Fatal("clan did not grow", e, acted, lead.actor.clan)
	}
	lead.leave()
	rejoin := &play{ctx: ctx, game: w.g, user: lead.user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	defer rejoin.leave()
	if err := rejoin.list(ctx); err != nil {
		t.Fatal(err)
	}
	for _, b := range []packet{packet{13}.ints(0), {3}} {
		if err := rejoin.process(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	if clan := rejoin.actor.clan; clan.id != id || !clan.leader || clan.name != c.name || clan.rank != 1 || rejoin.count(57) != 50000 || rejoin.selected.Sp != 5000 {
		t.Fatal("founder after login", clan, rejoin.count(57), rejoin.selected.Sp)
	}
	var members, original int
	err := w.g.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM interlude_members WHERE clan=$1),
	(SELECT count(*) FROM interlude_clans WHERE leader=$2 AND name='IronOath' AND rank=2)`, id, guest.actor.id).Scan(&members, &original)
	if err != nil || members != 1 || original != 1 {
		t.Fatal("incorrect membership", members, original, err)
	}
	t.Log("existing clan preserved, sole founder rejoined", c.name, "at rank 1")
}

func testBartzRaiseStorage(t *testing.T, lead, guest *play, now time.Time) {
	t.Helper()
	g := lead.game
	bartzMasterFixture(lead)
	acted, err := lead.tryBartzClanGrowth(now)
	if err != nil || !acted || lead.actor.clan.rank != 1 {
		t.Fatal("raise clan", acted, err, lead.actor.clan, lead.selected.Sp, lead.count(57))
	}
	if err = guest.socialTick(); err != nil || guest.actor.clan.rank != 1 {
		t.Fatal("member rank", guest.actor.clan, err)
	}
	if again, e := lead.tryBartzClanGrowth(now.Add(time.Second)); again || e != nil {
		t.Fatal("repeat clan raise", again, e)
	}
	var rank, sp, cash int32
	err = g.db.QueryRowContext(t.Context(), `SELECT c.rank,p.sp,i.quantity FROM interlude_clans c
 JOIN interlude_characters p ON p.object_id=c.leader JOIN interlude_items i ON i.character_id=c.leader
 WHERE c.leader=$1 AND i.item_id=57`, lead.actor.id).Scan(&rank, &sp, &cash)
	if err != nil || rank != 1 || sp != 5000 || cash != 50000 || lead.selected.Sp != sp || lead.count(57) != cash {
		t.Fatal("clan costs", rank, sp, cash, err)
	}
	t.Log("clan rank 1 persisted, member updated, leader retained 5000 SP and 50000 adena")
	if os.Getenv("TEST_TRIO_AVAILABILITY") == "1" {
		testClanAvailabilityStorage(t, lead, guest, now)
	}
	if os.Getenv("TEST_TRIO_CLAN_STATUS") == "1" {
		testClanStatusStorage(t, lead, guest, now)
	}
}
