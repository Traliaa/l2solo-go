package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func captainFixture(t *testing.T) (*worldTrio, *huntingParty, time.Time) {
	t.Helper()
	t.Setenv(captainFlag, "1")
	w, all := meetupFixture(t)
	now := time.Now()
	w.members = []*play{all[1], all[4], all[0]}
	for _, s := range w.members {
		s.ctx = t.Context()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		s.actor.here.Store(&presence{position(s.selected), 40})
	}
	p := &huntingParty{members: []*play{all[0], all[1], all[4]}}
	w.parties = []*huntingParty{p}
	if !p.assemble(now) {
		t.Fatal("failed trio")
	}
	return w, p, now
}

func captainDisconnect(t *testing.T, w *worldTrio, p *huntingParty) {
	t.Helper()
	losses := w.departingCaptains(2)
	if len(losses) != 1 {
		t.Fatal("not tracking outgoing leader")
	}
	p.members[0].leave()
	w.g.mu.Lock()
	losses[0].inherit()
	w.g.mu.Unlock()
	w.members = w.members[:2]
	w.parties = nil
	w.formTeams(p.origin, w.members, []*huntingParty{p})
	if p.captain == nil || len(p.members) != 2 || p.members[0].actor.roster() != p.captain.group {
		t.Fatal("invalid succession")
	}
}

func TestBartzCaptainPromotion(t *testing.T) {
	w, p, now := captainFixture(t)
	prior := p.members[0].actor.roster()
	captainDisconnect(t, w, p)
	a, b := p.members[0], p.members[1]
	old := a.actor.roster()
	p.focus = &npc{id: 502}
	p.response.last = p.focus
	for _, d := range []time.Duration{0, time.Second, 2*time.Second - time.Nanosecond} {
		if err := w.reviewCaptain(p, now.Add(d)); err != nil || p.captain == nil || p.focus != nil || p.response.last != nil || a.actor.roster() != old {
			t.Fatal("early transfer or stale focus", d, err)
		}
	}
	if err := w.reviewCaptain(p, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	r := b.actor.roster()
	if p.captain != nil || r == nil || r == old || r.members[0] != b.actor || p.members[0] != b || p.members[1] != a || a.actor.roster() != r || r.mode != prior.mode || r.cursor != prior.cursor {
		t.Fatal("lost order or loot")
	}
	w.parties = nil
	w.formTeams(p.origin, w.members, []*huntingParty{p})
	if p.captain != nil || p.members[0] != b || b.actor.roster() != r {
		t.Fatal("repeated promotion")
	}
	b.leave()
	w.parties = nil
	w.formTeams(p.origin, []*play{a}, []*huntingParty{p})
	if a.actor.roster() != nil || p.captain != nil || len(p.members) != 1 {
		t.Fatal("a duo must disband after another disconnect")
	}
}

func TestBartzCaptainExclusions(t *testing.T) {
	for _, why := range []string{"off", "qa", "world", "protected", "guest", "human", "pending", "raid", "channel", "camp", "ordinary", "both", "trade"} {
		t.Run(why, func(t *testing.T) {
			w, p, _ := captainFixture(t)
			a := p.members[1]
			switch why {
			case "off":
				t.Setenv(captainFlag, "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "protected":
				a.user = "world1_trio_1"
				a.actor.owner = a.user
				a.selected.OwnerName = a.user
			case "guest":
				r := a.actor.roster()
				original := r.members
				r.members = append(r.members, &participant{})
				defer func() { r.members = original }()
			case "human":
				a.worldBot = false
			case "pending":
				a.actor.pendingInvite.Store(true)
			case "raid":
				p.raid.boss = &npc{}
			case "channel":
				a.actor.roster().channelPool = true
			case "camp":
				a.actor.roster().campOrder.Store(&bartzCampOrder{})
			case "ordinary":
				w.members[0], w.members[2] = w.members[2], w.members[0]
			case "both":
				w.members = append([]*play{{}}, w.members...)
			case "trade":
				a.actor.deal = &tradeEnd{}
				defer func() { a.actor.deal = nil }()
			}
			if len(w.departingCaptains(2)) > 0 {
				t.Fatal("unexpected candidate")
			}
		})
	}
}

func TestBartzCaptainReviewCancel(t *testing.T) {
	for _, why := range []string{"off", "dead", "hurt", "recent", "range", "clock", "expiry", "tie", "unknown", "blocked", "pending", "changed", "combat", "ambiguous"} {
		t.Run(why, func(t *testing.T) {
			w, p, now := captainFixture(t)
			captainDisconnect(t, w, p)
			a, b := p.members[0], p.members[1]
			if err := w.reviewCaptain(p, now); err != nil {
				t.Fatal(err)
			}
			at := now.Add(2 * time.Second)
			switch why {
			case "off":
				t.Setenv(captainFlag, "")
			case "dead":
				b.health = 0
			case "hurt":
				b.health = b.base().hp * .65
			case "recent":
				b.woundedUntil = at.Add(time.Second)
			case "range":
				b.selected.PosX += 480
			case "clock":
				at = now.Add(-time.Millisecond)
			case "expiry":
				at = now.Add(10 * time.Second)
			case "tie":
				a.selected.ClassID = b.selected.ClassID
			case "unknown":
				b.selected.ClassID = 119
			case "blocked":
				a.selected.PosX, b.selected.PosX = regionX, regionX-8
			case "pending":
				a.actor.pendingInvite.Store(true)
			case "changed":
				a.actor.roster().campOrder.Store(&bartzCampOrder{})
			case "combat":
				a.auto = &npc{}
			case "ambiguous":
				other := &participant{name: b.actor.name}
				w.g.chat[other] = a.inbox
				defer delete(w.g.chat, other)
			}
			if err := w.reviewCaptain(p, at); err != nil || p.members[0] != a || a.actor.roster().members[0] != a.actor || p.captain != nil {
				t.Fatal("unexpected transfer", why, err)
			}
		})
	}
}

func TestBartzCaptainHealer(t *testing.T) {
	w, p, now := captainFixture(t)
	s := p.members[1]
	c := w.g.classes[15]
	c.mSpeed = 333
	w.g.classes[15] = c
	s.selected.ClassID = 15
	s.mp = 50
	if s.captainRank(now) != 0 {
		t.Fatal("untrained healer")
	}
	s.learned = []skillDefinition{aidRank(1011)}
	if s.captainRank(now) != 2 || p.members[2].captainRank(now) != 3 {
		t.Fatal("invalid healer or tank rank")
	}
	s.mp = 12
	if s.captainRank(now) != 0 {
		t.Fatal("insufficient mana reserve")
	}
	s.mp = 50
	s.skillReuse = map[int32]time.Time{1011: now.Add(time.Minute)}
	if s.captainRank(now) != 0 {
		t.Fatal("spell reuse")
	}
}

func testBartzCaptainStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(captainFlag, "1")
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	t.Setenv(recruitDeskFlag, "1")
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	base := g.classes[0]
	base.pAtk, base.pDef, base.pSpeed, base.reach = 100, 100, 450, 100
	g.classes[0] = base
	first := player("w1_starter_4", "Ranger", true, "")
	defer first.leave()
	at := position(first.selected)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	create := func(user, name string, class int32) *play {
		cls := base
		cls.class = class
		g.classes[class] = cls
		g.kits[class] = json.RawMessage("[]")
		_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		must(err)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6) RETURNING object_id`, user, name, class, at.x, at.y, at.z).Scan(&id))
		_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		must(err)
		s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.publishPeer()
		return s
	}
	knight := create("w1_starter_5", "Knight", 4)
	defer knight.leave()
	cleric := create("w1_starter_6", "Cleric", 15)
	defer cleric.leave()
	paladin := create("w1_starter_7", "Paladin", 5)
	w := worldTrio{g: g, members: []*play{first, knight, cleric, paladin}}
	for _, s := range w.members {
		w.ids = append(w.ids, trioID{user: s.user, name: s.actor.name, id: s.actor.id, class: s.selected.ClassID})
	}
	w.organize()
	now := time.Now()
	if len(w.parties) != 2 || w.parties[0].members[0] != paladin || w.parties[1].members[0] != knight || !w.parties[0].assemble(now) {
		t.Fatal("missing initial paladin")
	}
	p := w.parties[0]
	before := paladin.actor.roster()
	must(w.trim(3))
	w.organize()
	inherited := first.actor.roster()
	if inherited == nil || inherited.members[0] != cleric.actor || p.captain == nil {
		t.Fatal("no inherited duo")
	}
	n := &npc{id: 810059, point: at, hp: 180, maxHP: 180, respawn: time.Hour, data: &npcData{ID: 20001, Type: "Monster", Level: 1}}
	n.x += 45
	n.data.Stats.Defence.Physical, n.data.Stats.Defence.Magic = 50, 50
	n.data.Reward.XP, n.data.Reward.SP = 100, 10
	n.data.Stats.Attack.Power, n.data.Stats.Attack.Speed, n.data.Stats.Attack.Reach = 2, 500, 90
	engaged, joined := false, false
	for tick := 0; tick < 200; tick++ {
		must(w.partyTick(now.Add(time.Duration(tick) * 100 * time.Millisecond)))
		r := first.actor.roster()
		if tick < 20 {
			if r != inherited || p.focus != nil || knight.actor.roster() != nil {
				t.Fatal("early transfer or attack", tick)
			}
			continue
		}
		if r == nil || r != cleric.actor.roster() || r.members[0] != first.actor || p.members[0] != first || r.cursor != before.cursor || r.mode != before.mode || p.captain != nil {
			t.Fatal("handover failed", tick)
		}
		if !joined && len(r.members) == 2 {
			if tick >= 60 {
				t.Fatal("captain did not recruit a tank")
			}
			continue
		}
		if len(w.parties) != 1 || len(r.members) != 3 || r.members[2] != knight.actor || knight.actor.roster() != r || knight.actor.pendingInvite.Load() {
			t.Fatal("invalid recruitment")
		}
		if !joined {
			joined = true
			g.mobiles = append(g.mobiles, n)
			g.npcs[cellID(n.point)] = []*npc{n}
		}
		engaged = engaged || p.focus == n
		if n.hp == 0 && engaged {
			var count int
			must(g.db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_characters WHERE object_id IN ($1,$2,$3) AND xp>0", first.actor.id, knight.actor.id, cleric.actor.id).Scan(&count))
			if count != 3 {
				t.Fatal("expected actual shared XP", count)
			}
			return
		}
	}
	t.Fatal("no fresh fight with new leader", engaged, n.hp)
}
