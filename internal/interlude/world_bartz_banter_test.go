package interlude

import (
	"strings"
	"testing"
	"time"
)

func banterFixture(t *testing.T) (*worldTrio, *huntingParty, *play, time.Time) {
	t.Helper()
	t.Setenv(banterFlag, "1")
	w, all := meetupFixture(t)
	now := time.Now()
	p := &huntingParty{members: all[:3]}
	if !p.assemble(now) {
		t.Fatal("party")
	}
	a := &participant{id: 101, name: "Guest"}
	a.here.Store(&presence{point: position(all[0].selected)})
	guest := &play{game: w.g, life: life{actor: a}}
	guest.joinChat()
	joinBanterGuest(t, w.g, p, guest, now)
	return w, p, guest, now
}

func joinBanterGuest(t *testing.T, g *Game, p *huntingParty, guest *play, now time.Time) {
	t.Helper()
	if !g.partyRequest(p.members[0].actor, packet{0x29}.text(guest.actor.name).ints(3), now) || !g.partyRequest(guest.actor, packet{0x2a}.ints(1), now) {
		t.Fatal("guest admission")
	}
	for len(guest.inbox) > 0 {
		<-guest.inbox
	}
}

func banterLines(t *testing.T, guest *play) []int32 {
	t.Helper()
	var ids []int32
	for len(guest.inbox) > 0 {
		b := <-guest.inbox
		if len(b) < 9 || b[0] != 0x4a {
			continue
		}
		_, rest := readText(b[9:], 32)
		text, tail := readText(rest, 105)
		if tail == nil || le.Uint32(b[5:]) != 3 || !strings.HasPrefix(text, "[Бот] ") || strings.Contains(text, guest.actor.name) {
			t.Fatal("unexpected message", text)
		}
		ids = append(ids, int32(le.Uint32(b[1:])))
	}
	return ids
}

func banterKill(w *worldTrio, p *huntingParty, now time.Time, change func()) {
	n := &npc{hp: 1, data: &npcData{Type: "Monster"}}
	n.data.Reward.XP = 10
	p.focus = n
	w.observeBartzPull(p, now)
	n.hp = 0
	for _, s := range p.members {
		s.selected.Xp++
	}
	if change != nil {
		change()
	}
	w.observeBartzPull(p, now.Add(time.Second))
	p.focus = nil
}

func TestBartzBanter(t *testing.T) {
	for _, why := range []string{"normal", "off", "world", "memory", "qa", "pilot", "local", "guest left", "late", "recent reply", "new roster", "distance", "no gain", "full", "dead", "bot guest"} {
		t.Run(why, func(t *testing.T) {
			w, p, g, now := banterFixture(t)
			a, b := p.members[0], p.members[2]
			switch why {
			case "off":
				t.Setenv(banterFlag, "")
			case "world":
				w.g.server.ID = 2
			case "memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "qa":
				w.qa = true
			case "pilot":
				b.qaPilot = true
			case "local":
				b.localMapBot = true
			case "recent reply":
				a.bartzReplyAfter = now.Add(8 * time.Second)
			case "distance":
				g.actor.here.Store(&presence{point: point{x: 999999}})
			case "full":
				for len(g.inbox) < cap(g.inbox) {
					g.inbox <- packet{37}
				}
			case "bot guest":
				g.actor.mapBot = true
			}
			banterKill(w, p, now, func() {
				switch why {
				case "new roster":
					r := &partyRoster{members: a.actor.roster().members}
					for _, m := range r.members {
						m.party.Store(r)
					}
				case "no gain":
					b.selected.Xp--
				case "dead":
					b.health = 0
				}
			})
			ids := banterLines(t, g)
			switch why {
			case "normal", "guest left", "late":
				if len(ids) != 1 || ids[0] != a.actor.id {
					t.Fatal("opener", ids)
				}
			default:
				if len(ids) != 0 || a.banter.reply != nil {
					t.Fatal("unexpected dialogue", ids)
				}
				return
			}
			if why == "guest left" {
				w.g.partyRequest(g.actor, packet{0x2b}, now)
			}
			w.observeBartzPull(p, now.Add(2*time.Second))
			if len(banterLines(t, g)) != 0 {
				t.Fatal("early answer")
			}
			if why == "late" {
				now = now.Add(5 * time.Second)
			}
			w.observeBartzPull(p, now.Add(3*time.Second))
			ids = banterLines(t, g)
			if why == "normal" {
				if len(ids) != 1 || ids[0] != b.actor.id {
					t.Fatal("healer", ids)
				}
				banterKill(w, p, now.Add(10*time.Second), nil)
				if len(banterLines(t, g)) != 0 {
					t.Fatal("cooldown")
				}
			} else if len(ids) != 0 {
				t.Fatal("stale answer")
			}
		})
	}
}

func TestBartzBanterVoice(t *testing.T) {
	_, p, _, _ := banterFixture(t)
	s := p.members[2]
	if !strings.Contains(s.banterLine("pace", true), "лечить") || !strings.Contains(s.banterLine("team", true), "проще") || !strings.Contains(s.banterLine("rest", true), "восстановление") {
		t.Fatal("turn does not match topic")
	}
}

func TestBartzBanterHistory(t *testing.T) {
	for _, topic := range []string{"team", "rest"} {
		t.Run(topic, func(t *testing.T) {
			w, p, _, now := banterFixture(t)
			a, b := p.members[0], p.members[2]
			w.rememberPartner(bartzPair{a.actor.id, b.actor.id}, bartzOutcome{kills: 1, shared: 1})
			banterKill(w, p, now, func() {
				if topic == "rest" {
					b.health = b.base().hp * .2
				}
			})
			if turn := a.banter.reply; turn == nil || turn.topic != topic {
				t.Fatal("missing topic", turn)
			}
		})
	}
}

func testBartzBanterStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(banterFlag, "1")
	runMeetupDuoStorage(t, g, func(t *testing.T, w *worldTrio) {
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		a, b := w.members[1], w.members[3]
		at := position(a.selected)
		exec := logisticsSQL(t, w)
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('visitor','ordinary')")
		exec(`WITH p AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
   VALUES ('visitor',0,'Visitor',0,0,0,0,0,$1,$2,$3) RETURNING object_id)
   INSERT INTO interlude_bags(character_id) SELECT object_id FROM p`, at.x, at.y, at.z)
		guest := &play{ctx: ctx, game: g, user: "visitor", stream: &stream{Conn: &packetSink{}}}
		must(guest.list(ctx))
		must(guest.process(ctx, packet{13}.ints(0)))
		must(guest.process(ctx, packet{3}))
		defer guest.leave()
		guest.publishPeer()
		now := time.Now().Add(-30 * time.Second)
		p := &huntingParty{members: []*play{a, b}, home: at, origin: at}
		if !p.assemble(now) {
			t.Fatal("regroup")
		}
		joinBanterGuest(t, g, p, guest, now)
		prev := g.mobiles[len(g.mobiles)-1]
		n := &npc{id: prev.id + 1, point: prev.point, hp: prev.maxHP, maxHP: prev.maxHP, respawn: time.Hour, data: prev.data}
		g.mobiles = append(g.mobiles, n)
		g.npcs[cellID(n.point)] = []*npc{n}
		a.visible, b.visible = nil, nil
		var ids []int32
		for range 240 {
			now = now.Add(100 * time.Millisecond)
			w.beginHunts()
			must(w.hunt(p, now))
			ids = append(ids, banterLines(t, guest)...)
			if len(ids) >= 2 {
				break
			}
		}
		var xp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", guest.actor.id).Scan(&xp))
		if n.hp != 0 || xp <= 0 || len(ids) != 2 || ids[0] != a.actor.id || ids[1] != b.actor.id {
			t.Fatal("missing party dialogue", ids, xp, n.hp)
		}
		t.Log("guest earned XP and received two CT0 party frames from distinct hunters")
	})
}
