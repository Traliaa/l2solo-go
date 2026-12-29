//go:build localdev && botworldtest

package interlude

import (
	"bytes"
	"testing"
	"time"

	pop "l2solo/internal/bots/population"
)

func checkLocalPartner(t *testing.T, g *Game, lead *play) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Reuse the two accounts on the private cluster. Measure only new rewards.
	_, err := g.db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$1,pos_y=$2,pos_z=$3 WHERE owner_name='localbot1dps'", spawnX, spawnY, spawnZ)
	must(err)
	g.mobiles = nil
	configureHunt(g, 1)
	must(lead.loadBags(ctx))
	lead.watchAnimations()
	g.npcs = cells{}
	for i, n := range g.mobiles {
		n.id += 100
		n.point = point{spawnX + 200 + int32(i)*420, spawnY, spawnZ}
		n.maxHP, n.hp = 240, 240
		n.respawn = time.Hour
		n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 10, Max: 10, Chance: 100}}}, {Chance: 100, Items: []dropEntry{{ID: 1060, Min: 1, Max: 1, Chance: 100}}}}
		g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
	}
	lead.visible = nil
	must(lead.syncNPCs())
	lead.publishPeer()
	w := localWorld{game: g, solo: true, parties: make([]botParty, 1)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	bot := w.owned[0]
	syncPlayers(t, lead)
	now := time.Now()
	tick := func() {
		now = now.Add(100 * time.Millisecond)
		must(w.pulse(now))
		lead.advance(now)
		must(lead.syncNPCs())
		must(lead.tick(now))
		syncPlayers(t, lead)
		must(lead.flushAnimations())
	}
	invite := packet{0x29}.text(bot.actor.name).ints(3)
	must(lead.process(ctx, invite))
	tick()
	if r := lead.actor.roster(); r == nil || r != bot.actor.roster() || r.mode != 3 || len(r.members) != 2 || lead.shown != r {
		t.Fatal("party invite")
	}
	type before struct {
		xp               int64
		sp, coins, items int32
	}
	players := []*play{lead, bot}
	start := map[*play]before{}
	for _, s := range players {
		start[s] = before{s.selected.Xp, s.selected.Sp, s.count(57), s.count(1060)}
	}
	// Follow the moving player and ignore the nearest free mob.
	must(lead.partyMove(now, point{spawnX + 250, spawnY, spawnZ}))
	for range 45 {
		tick()
	}
	if position(bot.selected).x <= spawnX || distance3(position(lead.selected), position(bot.selected)) > 120 || bot.target != 0 {
		t.Fatal("follow", position(bot.selected), position(lead.selected), bot.target)
	}
	// A cancelled selection must stop pursuit before an auto hit.
	distant := g.mobiles[1]
	must(lead.process(ctx, packet{4}.ints(distant.id, 0, 0, 0).bytes(0)))
	lead.publishPeer()
	tick()
	if bot.closingOn != distant {
		t.Fatal("did not approach leader target")
	}
	must(lead.process(ctx, packet{0x37}.short(0)))
	lead.publishPeer()
	tick()
	if bot.closingOn != nil || bot.auto != nil || bot.target != 0 || distant.hp != distant.maxHP {
		t.Fatal("continued after cancel")
	}
	for _, n := range []*npc{g.mobiles[1], g.mobiles[0]} {
		must(lead.process(ctx, packet{4}.ints(n.id, 0, 0, 0).bytes(0)))
		lead.publishPeer()
		assisted := false
		for range 400 {
			tick()
			if bot.target == n.id && (bot.auto == n || bot.closingOn == n) {
				assisted = true
			}
			if n.hp == 0 && len(g.ground.items) == 0 {
				break
			}
		}
		if !assisted || n.hp != 0 || len(g.ground.items) != 0 {
			t.Fatal("assist", n.id, n.hp, bot.target, len(g.ground.items))
		}
		tick()
	}
	for _, s := range players {
		b := start[s]
		var xp int64
		var sp, coins, items int32
		must(g.db.QueryRowContext(ctx, "SELECT xp,sp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp, &sp))
		must(g.db.QueryRowContext(ctx, "SELECT sum(quantity) FILTER(WHERE item_id=57),sum(quantity) FILTER(WHERE item_id=1060) FROM interlude_items WHERE character_id=$1", s.actor.id).Scan(&coins, &items))
		t.Log(s.user, "XP SP adena potions", xp-b.xp, sp-b.sp, coins-b.coins, items-b.items)
		if xp-b.xp != 1100 || sp-b.sp != 110 || coins-b.coins != 10 || items-b.items != 1 || s.count(57) != coins || s.count(1060) != items || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatal("party settlement")
		}
	}
	must(lead.process(ctx, packet{0x2c}.text(bot.actor.name)))
	tick()
	if lead.actor.roster() != nil || bot.actor.roster() != nil || lead.shown != nil || w.partner.leader != nil {
		t.Fatal("kick")
	}
	// The simulated hunt has advanced past the real-time invitation TTL.
	if !g.partyRequest(lead.actor, invite, now) {
		t.Fatal("second offer failed")
	}
	tick()
	if lead.actor.roster() == nil {
		t.Fatal("reinvite failed")
	}
	must(w.close(ctx))
	if lead.actor.roster() != nil || len(g.active) != 0 {
		t.Fatal("party remained after disconnect")
	}
	// Restart the bot with a fresh session and memory loaded from PostgreSQL.
	restart := func() {
		w = localWorld{game: g, solo: true, parties: make([]botParty, 1)}
		must(w.enter(ctx))
		bot = w.owned[0]
		syncPlayers(t, lead)
	}
	relation := func() pop.SocialSnapshot {
		return w.partner.memory.Snapshot(int64(bot.actor.id), int64(lead.actor.id), now, nil)
	}
	now = now.Add(6 * time.Minute)
	restart()
	if r := relation(); r.Counts["party_formed"] != 2 || r.Counts["party_kicked"] != 1 || r.Counts["hunted_together"] != 1 {
		t.Fatal("lost relationship", r)
	}
	tick()
	if i := lead.actor.invite; i == nil || i.leader != bot.actor || i.guest != lead.actor || lead.actor.roster() != nil {
		t.Fatal("no autonomous offer")
	}
	must(lead.process(ctx, packet{0x2a}.ints(0)))
	tick()
	if r := relation(); r.Counts["party_refused"] != 1 || r.Counts["invite_attempt"] != 1 {
		t.Fatal("missing decline", r)
	}
	must(w.close(ctx))
	restart()
	tick()
	if lead.actor.pendingInvite.Load() {
		t.Fatal("invitation spam after restart")
	}
	now = now.Add(6 * time.Minute)
	tick()
	if !lead.actor.pendingInvite.Load() {
		t.Fatal("missing second offer")
	}
	must(lead.process(ctx, packet{0x2a}.ints(1)))
	tick()
	if r := lead.actor.roster(); r == nil || r.members[0] != bot.actor || r != bot.actor.roster() {
		t.Fatal("bot leader")
	}
	sink := lead.Conn.(*packetSink)
	sink.buf.Reset()
	must(lead.process(ctx, packet{0x38}.text("bot1dps, помнишь меня?").ints(3)))
	tick()
	if !bytes.Contains(sink.buf.Bytes(), packet{0x4a}.ints(bot.actor.id, 3).text(bot.actor.name).text("Привет! Помню, мы вместе охотились.")) {
		t.Fatal("missing party memory reply")
	}
	// Both sessions fight a fresh ordinary monster. Keep drops deterministic.
	g.mobiles = nil
	configureHunt(g, 1)
	n := g.mobiles[0]
	g.mobiles = g.mobiles[:1]
	n.id += 200
	n.point = position(lead.selected)
	n.x += 40
	n.respawn = time.Hour
	n.hp, n.maxHP = 900, 900
	n.data.Groups[0].Items[0].Min, n.data.Groups[0].Items[0].Max = 10, 10
	g.npcs = cells{cellID(n.point): {n}}
	w.sight = localSight{}
	lead.visible = nil
	bot.visible = nil
	must(lead.syncNPCs())
	xpA, xpB := lead.selected.Xp, bot.selected.Xp
	moneyA, moneyB := lead.count(57), bot.count(57)
	tick()
	must(lead.engage(now, n, true))
	for range 500 {
		tick()
		if n.hp == 0 {
			if len(g.ground.items) == 0 {
				tick()
				break
			}
			for id, v := range g.ground.items {
				if v.owner == lead.actor.id && lead.seen[id] != nil && lead.picking == 0 && len(lead.pending) == 0 {
					must(lead.action(packet{4}.ints(id, 0, 0, 0).bytes(0), now))
				}
			}
		}
	}
	t.Log("shared damage", n.damage[lead.actor], n.damage[bot.actor], "xp", lead.selected.Xp-xpA, bot.selected.Xp-xpB, "coins", lead.count(57)-moneyA, bot.count(57)-moneyB)
	if n.hp != 0 || n.damage[lead.actor] <= 0 || n.damage[bot.actor] <= 0 || lead.selected.Xp-xpA != 550 || bot.selected.Xp-xpB != 550 || lead.count(57)-moneyA != 5 || bot.count(57)-moneyB != 5 || len(g.ground.items) != 0 {
		t.Fatal("joint hunt failed", n.hp)
	}
	for _, actor := range []*play{lead, bot} {
		var xp, coins int64
		must(g.db.QueryRowContext(ctx, `SELECT c.xp, (SELECT sum(quantity) FROM interlude_items WHERE character_id=c.object_id AND item_id=57)
 FROM interlude_characters c WHERE c.object_id=$1`, actor.actor.id).Scan(&xp, &coins))
		if xp != actor.selected.Xp || coins != int64(actor.count(57)) {
			t.Fatal("joint rewards diverged", actor.user, xp, coins)
		}
	}
	if r := relation(); r.Counts["party_formed"] != 3 || r.Counts["hunted_together"] != 1 || r.Counts["chat"] == 0 {
		t.Fatal("hunt credit cooldown", r)
	}
	// A stale local owner must not overwrite more recent relationship history.
	stale := w.partner.localMemory
	stale.revision--
	stale.dirty = true
	if err := stale.save(ctx, g); err == nil {
		t.Fatal("stale social save accepted")
	}
	must(w.close(ctx))
	restart()
	if r := relation(); r.Counts["chat"] == 0 || r.Counts["party_formed"] != 3 {
		t.Fatal("lost saved chat or party", r)
	}
}

func TestLocalPartnerVeto(t *testing.T) {
	lead, bot := peerPair(t)
	lead.publishPeer()
	bot.publishPeer()
	now := time.Now()
	partner := testPartner(bot)
	invite := func(at time.Time) {
		t.Helper()
		if !lead.game.partyRequest(lead.actor, packet{0x29}.text(bot.actor.name).ints(0), now) {
			t.Fatal("failed to offer")
		}
		partner.answer(bot, at)
		if bot.actor.roster() != nil || lead.actor.roster() != nil || lead.actor.pendingInvite.Load() || bot.actor.pendingInvite.Load() {
			t.Fatal("accepted invalid invitation")
		}
	}
	invite(now.Add(15 * time.Second))
	lead.selected.PosX += 1600
	lead.publishPeer()
	invite(now)
	lead.selected.PosX -= 1600
	lead.publishPeer()
	for _, kind := range []string{"killed", "attacked"} {
		if partner.memory.Record(now, pop.Interaction{Key: kind, Type: kind, Bot: 2, Player: 1, At: now.UnixMilli()}) != "applied" {
			t.Fatal(kind)
		}
	}
	invite(now)

	if partner.recruit(bot, now, lead.actor) {
		t.Fatal("invited hostile player")
	}
}

func testPartner(bot *play) *localPartner {
	id := int64(bot.actor.id)
	return &localPartner{localMemory: localMemory{owner: id, memory: pop.NewSocialMemory(id)}}
}

func TestLocalPartnerRecruit(t *testing.T) {
	for _, direct := range []bool{false, true} {
		player, bot := peerPair(t)
		player.publishPeer()
		bot.publishPeer()
		p := testPartner(bot)
		now := time.Now()
		if p.recruit(bot, now, nil) {
			t.Fatal("unsolicited stranger invite")
		}
		if direct {
			msg := packet{0x4a}.ints(player.actor.id, 0).text(player.actor.name).text("Two, в группу?")
			if err := p.chat(bot, msg); err != nil {
				t.Fatal(err)
			}
		} else {
			if !bot.game.match(player.actor, 0x6f, packet{}.ints(1, 0, 0), now, false) {
				t.Fatal("waiting list")
			}
			p.recruit(bot, now.Add(6*time.Second), nil)
		}
		if i := player.actor.invite; i == nil || i.leader != bot.actor || i.guest != player.actor {
			t.Fatal("missing invitation", direct)
		}
		p.answer(bot, now.Add(time.Minute))
		if bot.actor.pendingInvite.Load() || player.actor.roster() != nil || p.recruit(bot, now.Add(time.Minute), player.actor) {
			t.Fatal("timeout or invite throttle")
		}
	}
}
