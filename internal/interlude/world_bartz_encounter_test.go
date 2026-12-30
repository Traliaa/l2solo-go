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
	t.Setenv("L2SOLO_BARTZ_RAID", "1")
	clans := os.Getenv("L2SOLO_BARTZ_CLAN") == "1"
	home := point{-71354, 258267, -3104}
	c := g.classes[0]
	c.pAtk, c.pDef, c.pSpeed, c.reach = 100, 100, 450, 100
	c.curve = &experienceData{Max: 22, ToLevel: make([]int64, 23)}
	g.experience = c.curve
	c.gains = map[int]levelGain{}
	for i := 1; i <= 22; i++ {
		c.curve.ToLevel[i] = int64(i * 10000)
		c.gains[i] = levelGain{Level: i, HP: 1000, MP: 400}
	}
	g.classes[0] = c
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 4: json.RawMessage("[]")}
	mixedTemplates(g, c)
	c.class = 4
	g.classes[4] = c
	g.defs = itemDefs{57: {slot: -1, stackable: true}}
	g.npcs = cells{}
	if clans {
		g.nobleSkills = []skillDefinition{{ID: 1323, DisplayLevel: 1}}
	}
	p := &huntingParty{home: home, origin: home}
	var guest *play
	var leader int32
	for i, class := range []int32{4, 11, 15, 0} {
		user := fmt.Sprintf("w1_starter_%d", i+4)
		if i == 3 {
			user = "observer"
		}
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z,xp)
 VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6,200000) RETURNING object_id`, user, []string{"Tank", "Caster", "Healer", "Observer"}[i], class, home.x, home.y, home.z).Scan(&id))
		exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		if i == 1 || i == 2 {
			exec("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,$2,1)", id, []int32{0, 1177, 1011}[i])
		}
		if clans && (i == 0 || i == 3) {
			if i == 0 {
				leader = id
				exec("INSERT INTO interlude_clans(leader,name,rank) VALUES ($1,'Hunters',3)", leader)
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
			p.members = append(p.members, s)
		}
	}
	now := time.Now()
	if !p.assemble(now) {
		t.Fatal("party assembly")
	}
	for _, s := range p.members {
		must(s.syncPeers())
	}
	if clans {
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
	}
	boss := &npcData{ID: 25038, Type: "RaidBoss", Level: 20}
	guard := &npcData{ID: 25039, Type: "Monster", Level: 20}
	var privates raidPrivateList
	must(xml.Unmarshal([]byte(`<list name="Privates"><npc id="25039" count="1"/></list>`), &privates))
	boss.Privates = []raidPrivateList{privates}
	for _, d := range []*npcData{boss, guard} {
		d.Stats.HP.Value = 300
		d.Stats.Defence.Physical, d.Stats.Defence.Magic = 50, 50
		d.Stats.Attack.Power, d.Stats.Attack.Speed, d.Stats.Attack.Reach = 2, 500, 90
		d.Reward.XP, d.Reward.SP = 900, 90
	}
	r, err := g.addRaid(raidSpawn{id: boss.ID, x: home.x + 50, y: home.y, z: home.z, hp: 300, delay: 3600}, map[int32]*npcData{boss.ID: boss, guard.ID: guard}, func(int32) int32 { return 0 })
	must(err)
	if len(r.guards) != 1 {
		t.Fatal("guard registration")
	}
	for i := 0; i < 600 && !r.down.Load(); i++ {
		now = now.Add(100 * time.Millisecond)
		must(p.pulse(now))
		if r.boss.hp < r.boss.maxHP && r.guards[0].hp > 0 {
			t.Fatal("boss attacked before guard")
		}
	}
	if !r.down.Load() {
		t.Fatal("raid did not finish", r.guards[0].hp, r.boss.hp, p.members[0].base().level, p.members[0].health)
	}
	deadline, err := g.q.RaidDeadline(ctx, boss.ID)
	must(err)
	if deadline != r.boss.revive.UnixMilli() || deadline <= now.UnixMilli() {
		t.Fatal("raid deadline", deadline)
	}
	for _, s := range p.members {
		var xp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp))
		if xp <= 200000 {
			t.Fatal("no group reward", s.user, xp)
		}
	}
	t.Log("guard and boss defeated, respawn persisted, three hunters rewarded")
}
