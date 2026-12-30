package interlude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestWorldOneTrio verifies an empty loopback database before entering here.
func testJointHunt(t *testing.T, g *Game) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f := g.classes[0]
	f.pAtk, f.pDef, f.pSpeed = 50, 50, 450
	g.classes[0] = f
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	mixedTemplates(g, f)
	checkShots := os.Getenv("L2SOLO_BARTZ_SHOTS") == "1"
	if checkShots {
		jointShotItems(g)
	}
	g.npcs = cells{}
	w := worldTrio{g: g}
	now := time.Now()
	verifyMemory := jointMemory(t, &w, now)
	var guests []*play
	for i := range 3 {
		at := point{-71354 + int32(i)*2000, 258267, -3104}
		p := &huntingParty{home: at, origin: at}
		w.parties = append(w.parties, p)
		for j, class := range []int{0, 11, 15, 0} {
			name := fmt.Sprintf("Joint%d%d", i, j)
			user := fmt.Sprintf("joint%d%d", i, j)
			_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
			must(err)
			var id int32
			must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z) VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6) RETURNING object_id`, user, name, class, at.x, at.y, at.z).Scan(&id))
			_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
			must(err)
			if checkShots && i == 0 && j < 2 {
				_, err = g.db.ExecContext(ctx, `INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot)
 VALUES ($1,6701,1,7),($1,1835,200,-1),($1,2509,200,-1),($1,1463,200,-1)`, id)
				must(err)
			}
			for _, skill := range map[int][]int{11: {1177}, 15: {1011, 1040, 1016}}[class] {
				_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,$2,1)", id, skill)
				must(err)
			}
			s := &play{ctx: ctx, game: g, user: user, worldBot: j < 3, stream: &stream{Conn: &packetSink{}}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(0)))
			must(s.process(ctx, packet{3}))
			defer s.leave()
			s.publishPeer()
			if j < 3 {
				p.members = append(p.members, s)
				continue
			}
			guests = append(guests, s)
			if !p.assemble(now) {
				t.Fatal("assembly")
			}
			must(p.members[0].syncPeers())
			must(s.syncPeers())
			lead := p.members[0]
			must(s.process(ctx, packet{0x38}.text(lead.selected.Name+", пати").ints(0)))
			must(lead.socialTick())
			must(s.socialTick())
			if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), packet{0x39}.text(lead.selected.Name).ints(3)) {
				t.Fatal("missing invitation", i)
			}
			must(s.process(ctx, packet{0x2a}.ints(1)))
			if s.actor.roster() == nil || s.actor.roster() != p.members[0].actor.roster() {
				t.Fatal("guest join")
			}
			s.health = 25
			s.publishPeer()
		}
	}
	step := func() {
		t.Helper()
		now = now.Add(100 * time.Millisecond)
		w.beginHunts()
		for i, s := range guests {
			s.advance(now)
			must(s.syncNPCs())
			must(s.tick(now))
			must(s.syncPeers())
			must(w.hunt(w.parties[i], now))
		}
	}
	for range 120 {
		step()
	}
	for i, s := range guests {
		if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), packet{0x7f}.short(1).ints(1040).short(1)) {
			t.Fatal("missing buff icon", i)
		}
		if s.health < 60 || s.boosts[1040].id != 1040 {
			t.Fatal("joint support", i, s.health, s.boosts[1040].id)
		}
	}
	xp := map[string]int64{}
	for round := range 10 {
		orderTest := round == 0 && g.bartzOrdersEnabled()
		if orderTest {
			must(w.parties[1].members[0].process(ctx, packet{0xd0}.short(4).text(guests[1].selected.Name)))
		}
		var decoys []*npc
		var attacked [3][2]bool
		var targets []*npc
		for i, s := range guests {
			at := position(s.selected)
			at.x += 45
			n := &npc{id: int32(810000 + round*10 + i), point: at, hp: 500, maxHP: 500, respawn: time.Hour, data: &npcData{Type: "Monster", Level: 1}}
			n.data.Stats.Defence.Physical, n.data.Stats.Defence.Magic = 50, 50
			n.data.Reward.XP, n.data.Reward.SP = 100, 10
			n.data.Stats.Attack.Power, n.data.Stats.Attack.Speed, n.data.Stats.Attack.Reach = 2, 500, 90
			decoy := &npc{id: n.id + 500, point: position(s.selected), hp: 500, maxHP: 500, data: n.data}
			decoys = append(decoys, decoy)
			g.mobiles = append(g.mobiles, decoy)
			targets = append(targets, n)
			g.mobiles = append(g.mobiles, n)
			g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
			must(s.syncNPCs())
			click := packet{4}.ints(n.id, 0, 0, 0).bytes(0)
			must(s.processAt(ctx, click, now))
			s.publishPeer()
			if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), packet{0xa6}.ints(n.id)) {
				t.Fatal("missing target", i, n.id)
			}
			if w.parties[i].playerPull() != nil {
				t.Fatal("inspection triggered attack")
			}
			must(s.processAt(ctx, click, now))
			s.publishPeer()
			if w.parties[i].playerPull() != n {
				t.Fatal("joint pull", round, i, s.target, s.auto != nil, len(s.pending), s.visible[n.id] != nil, s.health)
			}
		}
		if orderTest {
			player := guests[1]
			must(player.processAt(ctx, packet{0x38}.text("ассист по мне").ints(3), now))
			if order := player.actor.roster().campOrder.Load(); order == nil || order.assist != targets[1] || !order.pending {
				t.Fatal("leader attack did not create an assist request")
			}
		}
		for k := range 300 {
			step()
			if orderTest && k == 0 {
				player := guests[1]
				if order := player.actor.roster().campOrder.Load(); order == nil || order.assist != targets[1] || order.pending {
					t.Fatal("leader assist not validated by party")
				}
				must(player.socialTick())
				if !bytes.Contains(player.Conn.(*packetSink).buf.Bytes(), packet{}.text("[Бот] Принято, ассист по ПЛ.")) {
					t.Fatal("missing assist confirmation")
				}
				t.Log("party confirmed leader assist", targets[1].id)
			}
			done := true
			for i, n := range targets {
				p := w.parties[i]
				if k == 0 {
					if p.focus != n || p.members[0].visible[decoys[i].id] != decoys[i] {
						t.Fatal("joint assist", round, i, p.focus == nil, p.members[0].visible[n.id] == n, p.waitingParty, p.resting, len(p.members[2].pending))
					}
					decoys[i].hp = 0
				}
				for j, m := range p.members[:2] {
					for _, h := range m.pending {
						if h.target == n {
							attacked[i][j] = true
						}
					}
				}
				if n.hp > 0 {
					done = false
				}
				if p.focus != nil && p.focus != n {
					t.Fatal("joint wrong target", round, i)
				}
				if k == 299 && n.hp > 0 {
					t.Fatal("joint timeout", round, i, n.hp)
				}
			}
			if done {
				break
			}
		}
		for range 45 {
			step()
		}
		if checkShots && round == 0 {
			checkJointShots(t, w.parties[0])
		}
		if orderTest {
			must(guests[1].process(ctx, packet{0xd0}.short(4).text(w.parties[1].members[0].selected.Name)))
		}
		for i, s := range guests {
			if !attacked[i][0] || !attacked[i][1] {
				t.Fatal("joint missing attack", round, i, attacked[i])
			}
			for _, m := range append(w.parties[i].members, s) {
				chars, err := g.q.InterludeCharacters(ctx, m.user)
				must(err)
				if chars[0].Xp <= xp[m.user] {
					t.Fatal("joint xp", round, m.user)
				}
				xp[m.user] = chars[0].Xp
			}
		}
		if round == 4 {
			for i, s := range guests {
				lead := w.parties[i].members[0]
				must(s.process(ctx, packet{0x2b}))
				if s.actor.roster() != nil || len(lead.actor.roster().members) != 3 {
					t.Fatal("leave")
				}
				must(lead.process(ctx, packet{0x29}.text(s.selected.Name).ints(3)))
				must(s.process(ctx, packet{0x2a}.ints(1)))
				if s.actor.roster() != lead.actor.roster() || len(s.actor.roster().members) != 4 {
					t.Fatal("rejoin")
				}
			}
		}
		t.Log("joint completed round", round+1)
	}
	verifyMemory(now)
	if g.bartzOrdersEnabled() {
		leader, guest := w.parties[0].members[0], guests[0]
		call := packet{0x38}.text("ко мне").ints(3)
		must(guest.process(ctx, call))
		if guest.actor.roster().campOrder.Load() != nil {
			t.Fatal("guest issued leader order")
		}
		must(leader.process(ctx, packet{0xd0}.short(4).text(guest.selected.Name)))
		must(guest.process(ctx, call))
		r := guest.actor.roster()
		if order := r.campOrder.Load(); r.members[0] != guest.actor || order == nil || order.until.IsZero() {
			t.Fatal("leader order missing after transfer")
		}
		must(guest.process(ctx, packet{0x38}.text("фармите тут").ints(3)))
		if order := w.parties[0].bartzStay(); order == nil || order != r.campOrder.Load() {
			t.Fatal("leader could not replace regroup with camp order")
		}
		must(guest.process(ctx, packet{0xd0}.short(4).text(leader.selected.Name)))
		if next := leader.actor.roster(); next.members[0] != leader.actor || next.campOrder.Load() != nil {
			t.Fatal("old leader order survived transfer")
		}
		t.Log("party leader handoff and order reset")
	}
	// First life: decline, reject an obsolete yes, then use an ordinary
	// town restart. The fixture town is close enough to get back into range.
	for _, s := range guests {
		s.Conn.(*packetSink).buf.Reset()
		s.health = 0
		s.actor.here.Store(nil)
		s.publishPeer()
	}
	for range 25 {
		step()
	}
	for i, s := range guests {
		prompt := packet{0xed}.ints(revivePrompt, 1, 0).text(w.parties[i].members[2].selected.Name)
		if s.partyOffer == nil || bytes.Count(s.Conn.(*packetSink).buf.Bytes(), prompt) != 1 {
			t.Fatal("missing first prompt", i)
		}
		must(s.processAt(ctx, packet{0xc5}.ints(revivePrompt, 0, 0), now))
		must(s.processAt(ctx, packet{0xc5}.ints(revivePrompt, 1, 0), now))
	}
	now = now.Add(125 * time.Second)
	for range 35 {
		step()
	}
	old := g.restart
	for i, s := range guests {
		if s.health != 0 || s.partyOffer != nil || bytes.Count(s.Conn.(*packetSink).buf.Bytes(), packet{0xed}.ints(revivePrompt)) != 1 {
			t.Fatal("retry after refusal", i)
		}
		g.restart = restartMap{towns: map[string][]point{"talking_island_town": {position(s.selected)}}}
		must(s.processAt(ctx, packet{0x6d}.ints(0), now))
		if s.health <= 0 || s.actor.here.Load() == nil {
			t.Fatal("town restart", i)
		}
		s.publishPeer()
	}
	g.restart = old
	for range 35 {
		step()
	}
	for _, s := range guests {
		s.Conn.(*packetSink).buf.Reset()
		s.health = 0
		s.actor.here.Store(nil)
		s.publishPeer()
	}
	for range 25 {
		step()
	}
	for i, s := range guests {
		if s.partyOffer == nil || s.health != 0 {
			t.Fatal("joint missing prompt", i, w.parties[i].members[2].mp)
		}
		must(s.processAt(ctx, packet{0xc5}.ints(revivePrompt, 1, 0), now))
		if !bytes.Contains(s.Conn.(*packetSink).buf.Bytes(), packet{7}.ints(s.selected.ObjectID)) || bytes.Count(s.Conn.(*packetSink).buf.Bytes(), packet{0xed}.ints(revivePrompt)) != 1 {
			t.Fatal("second life packets", i)
		}
		if s.health <= 0 || s.actor.here.Load() == nil {
			t.Fatal("joint revive", i)
		}
		t.Log("joint group", i+1, "heal shield revive, guest xp", s.selected.Xp)
	}
	// Advance the server clock beyond resurrection reuse. Set up an add
	// attacking each healer, then simulate leader death during recovery.
	now = now.Add(125 * time.Second)
	for range 40 {
		step()
	}
	var adds []*npc
	for i, p := range w.parties {
		tank, h := p.members[0], p.members[2]
		tank.learned = append(tank.learned, guardAura())
		at := position(h.selected)
		n := &npc{id: int32(850000 + i), point: at, data: &npcData{Type: "Monster", Level: 1}, hp: 5000, maxHP: 5000, respawn: time.Hour}
		n.data.Stats.Defence.Physical, n.data.Stats.Defence.Magic = 50, 50
		n.data.Stats.Attack.Power, n.data.Stats.Attack.Speed, n.data.Stats.Attack.Reach = 2, 500, 90
		n.provoke(h.actor)
		g.mobiles = append(g.mobiles, n)
		g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
		adds = append(adds, n)
		must(h.syncNPCs())
		if fieldRole(h) != 2 || h.visible[n.id] != n || !p.underAttack() || p.safeDeparture() {
			t.Fatal("supply departure while healer under attack", i)
		}
		guests[i].health = 20
		guests[i].publishPeer()
	}
	for range 30 {
		step()
	}
	for i, p := range w.parties {
		tank, h := p.members[0], p.members[2]
		n := adds[i]
		if botEnemy(n) != tank.actor || n.hate[tank.actor] < 3594 || tank.skillReuse[18].IsZero() || guests[i].health < 55 {
			t.Fatal("cover", i, n.hate[tank.actor], tank.mp, h.mp, guests[i].health, p.focus == n, len(tank.learned))
		}
		tank.health = 0
		tank.actor.here.Store(nil)
		tank.auto = nil
		tank.pending = nil
		tank.publishPeer()
		h.ready = now.Add(750 * time.Millisecond)
	}
	for range 30 {
		step()
	}
	for i, p := range w.parties {
		tank, h := p.members[0], p.members[2]
		if tank.health < 65 || tank.actor.here.Load() == nil || !h.skillReuse[1016].After(now) || tank.actor.roster() != guests[i].actor.roster() || len(tank.actor.roster().members) != 4 {
			t.Fatal("leader recovery", i, tank.health, h.mp, h.skillReuse[1016].Sub(now), h.raising(), h.auto != nil, h.ready.Sub(now), h.target)
		}
	}
	var before [3]int32
	for i, n := range adds {
		before[i] = n.hp
	}
	for range 55 {
		step()
	}
	for i, n := range adds {
		tank := w.parties[i].members[0]
		if n.hp >= before[i] || botEnemy(n) != tank.actor {
			t.Fatal("leader did not regain aggro", i, before[i], n.hp, n.hate[tank.actor], tank.mp, n.hate[w.parties[i].members[1].actor], n.hate[w.parties[i].members[2].actor])
		}
	}
	for range 495 {
		step()
	}
	for i, n := range adds {
		if n.hp != 0 {
			t.Fatal("did not resume", i, n.hp)
		}
		t.Log("cover, emergency heal, leader recovery and resumed combat", i+1)
	}
	if os.Getenv("L2SOLO_BARTZ_CHANTS") == "1" {
		testBartzChantStorage(t, g)
	}
	if os.Getenv("L2SOLO_BARTZ_SPOIL") == "1" {
		testBartzSweepStorage(t, g)
	}
}

// Separate characters in the disposable joint-hunt database. Exercise the
// bot decision, real inventory transaction and session delivery together.
func testBartzChantStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cls := g.classes[0]
	cls.class, cls.mp = 116, 500
	cls.training = []skillLearn{{ID: 1363, Level: 1, Required: 1, Def: bartzChantSkill(1363)}}
	g.classes[116] = cls
	g.kits[116] = json.RawMessage("[]")
	if g.defs == nil {
		g.defs = itemDefs{}
	}
	g.defs[3031] = itemDef{slot: -1, stackable: true}
	p := &huntingParty{}
	for i, class := range []int{116, 0} {
		user := fmt.Sprintf("voice%d", i)
		_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		must(err)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,$2,$3,0,0,0,0,-71354,258267,-3104) RETURNING object_id`, user, fmt.Sprintf("Singer%d", i), class).Scan(&id))
		_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		must(err)
		if i == 0 {
			_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1363,1)", id)
			must(err)
			_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3031,41)", id)
			must(err)
		}
		s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		s.publishPeer()
		p.members = append(p.members, s)
	}
	s, ally := p.members[0], p.members[1]
	now := time.Now().Add(-5 * time.Second)
	if !p.assemble(now) || s.count(3031) != 41 {
		t.Fatal("chant setup", s.count(3031))
	}
	must(s.syncPeers())
	must(ally.syncPeers())
	must(p.aid(now))
	if len(s.pending) != 1 || s.count(3031) != 1 {
		t.Fatal("chant launch", len(s.pending), s.count(3031), len(s.learned), s.mp)
	}
	must(s.tick(s.ready))
	must(ally.tick(s.ready))
	var left int
	must(g.db.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=3031", s.actor.id).Scan(&left))
	if left != 1 || s.boosts[1363].id != 1363 || ally.boosts[1363].id != 1363 {
		t.Fatal("chant payment or delivery", left, s.boosts[1363].id, ally.boosts[1363].id)
	}
	t.Log("Chant of Victory applied to both members, 41 to 1 Spirit Ore")
}
