package interlude

import (
	"strings"
	"testing"
	"time"
	"weak"
)

func witnessPair(t *testing.T, skill skillDefinition) (*play, *play) {
	t.Helper()
	t.Setenv(witnessFlag, "1")
	a, b := shieldPair(t, skill, 32)
	a.game.server.ID = 1
	b.worldBot, b.actor.mapBot, b.actor.worldHunter = true, true, true
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	b.health = 20
	b.mp = 1
	b.publishPeer()
	b.regen = time.Now().Add(time.Hour)
	return a, b
}

func TestBartzWitnessLimits(t *testing.T) {
	for _, c := range []struct {
		hp, next float64
		want     int
	}{{34, 39, 5}, {35, 40, 3}, {88, 93, 3}, {89, 100, 0}, {88, 92, 0}, {88, 101, 0}, {-1, 12, 0}, {100, 100, 0}} {
		if got := witnessPoints(c.hp, c.next, 100, false, true); got != c.want {
			t.Fatal(c, got)
		}
	}
	if witnessPoints(20, 50, 100, false, false) != 0 || witnessPoints(0, 5, 100, true, false) != 3 {
		t.Fatal("combat or MP")
	}
	now := time.Now()
	l := officerLink{trust: 99, last: now}
	if !l.aid(now, 5) || l.trust != 100 || l.aid(now.Add(89*time.Second), 5) || !l.aid(now.Add(90*time.Second), 3) || l.aids != 2 {
		t.Fatal(l)
	}
}

func TestBartzWitnessDelivery(t *testing.T) {
	for _, why := range []string{"heal", "mp", "party", "off", "world", "local", "pilot", "no group", "unknown", "interrupted", "regeneration", "changed roster", "leave", "distance", "expired", "full", "no combat", "ambiguous", "dead", "bot"} {
		t.Run(why, func(t *testing.T) {
			d := aidRank(1011)
			if why == "mp" {
				d = aidRank(1013)
				d.Attack.magicLevel = 28
			}
			if why == "party" {
				d = aidRank(1219)
				d.Attack.area = 1000
				d.Attack.hot = 7
			}
			a, b := witnessPair(t, d)
			now := time.Now()
			if why != "no combat" {
				b.actor.markOffense(now)
			}
			switch why {
			case "off":
				t.Setenv(witnessFlag, "")
			case "world":
				a.game.server.ID = 2
			case "local":
				b.localMapBot = true
			case "pilot":
				b.qaPilot = true
			case "no group":
				b.actor.party.Store(nil)
			case "unknown":
				if a.beginWitness(template{}, d.Attack, b.actor, now) != nil {
					t.Fatal("unknown rank")
				}
				return
			case "bot":
				t.Setenv(officerFlag, "1")
				t.Setenv("L2SOLO_BARTZ_MEMORY", "1")
				a.worldBot, a.actor.mapBot, a.actor.worldHunter = true, true, true
				for i, s := range []*play{a, b} {
					s.user = []string{"w1_starter_4", "w1_starter_5"}[i]
					s.selected.OwnerName = s.user
					s.actor.owner = s.user
					s.actor.clan = clanRecord{id: b.actor.id, name: "Alpha", leader: s == b, rank: 3}
				}
			}
			castShield(t, a, now)
			if len(a.pending) != 1 {
				t.Fatal("missing cast")
			}
			if why == "interrupted" || why == "regeneration" {
				a.pending = nil
			}
			tickShield(t, a, a.ready)
			if len(b.witness.links) != 0 {
				t.Fatal("premature credit")
			}
			when := a.ready
			switch why {
			case "changed roster":
				r := &partyRoster{members: []*participant{a.actor, b.actor}}
				a.actor.party.Store(r)
				b.actor.party.Store(r)
			case "leave":
				a.actor.here.Store(nil)
			case "distance":
				a.actor.here.Store(&presence{point: point{x: 999999}})
			case "expired":
				when = now.Add(31 * time.Second)
			case "full":
				b.health = 100
			case "ambiguous":
				b.actor.shields.healing += 10
			case "dead":
				b.health = 0
			case "regeneration":
				b.health += 25
			}
			tickShield(t, b, when)
			tickShield(t, b, when.Add(time.Millisecond))
			got := b.witness.links[weak.Make(a.actor)]
			switch why {
			case "heal", "party", "bot":
				if got.aids != 1 || got.trust != 5 || b.health <= 20 {
					t.Fatal("HP", got, b.health)
				}
			case "mp":
				if got.aids != 1 || got.trust != 3 || b.mp <= 1 {
					t.Fatal("MP", got, b.mp)
				}
			default:
				if got.aids != 0 {
					t.Fatal("unexpected aid", got)
				}
			}
			if why == "bot" {
				w := worldTrio{g: a.game}
				p := &huntingParty{members: []*play{a, b}}
				w.observeBartzPull(p, when)
				w.observeBartzPull(p, when)
				if v := w.clanPlans.officers.links[officerPair(a, b)]; v.aids != 1 || v.trust != 5 {
					t.Fatal("officer credit", v)
				}
			}
		})
	}
}

func testBartzWitnessStorage(t *testing.T, g *Game) {
	t.Helper()
	runWitnessStorage(t, g, nil)
}

func runWitnessStorage(t *testing.T, g *Game, check func(a, b *play)) {
	t.Helper()
	runWitnessForStorage(t, g, 0, func(_ *worldTrio, a, b *play) {
		if check != nil {
			check(a, b)
		}
	})
}

func runWitnessForStorage(t *testing.T, g *Game, index int, check func(*worldTrio, *play, *play)) {
	t.Helper()
	t.Setenv(witnessFlag, "1")
	runMeetupDuoStorage(t, g, func(t *testing.T, w *worldTrio) {
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		b := w.members[index]
		at := position(b.selected)
		exec := logisticsSQL(t, w)
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('witness','ordinary')")
		exec(`WITH p AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
   VALUES ('witness',0,'Visitor',15,0,0,0,0,$1,$2,$3) RETURNING object_id)
   INSERT INTO interlude_bags(character_id) SELECT object_id FROM p`, at.x+30, at.y, at.z)
		exec(`INSERT INTO interlude_training(character_id,skill_id,skill_level) SELECT object_id,1011,1 FROM interlude_characters WHERE owner_name='witness'`)
		a := &play{ctx: ctx, game: g, user: "witness", stream: &stream{Conn: &packetSink{}}}
		must(a.list(ctx))
		must(a.process(ctx, packet{13}.ints(0)))
		must(a.process(ctx, packet{3}))
		defer a.leave()
		a.publishPeer()
		now := time.Now()
		if !g.partyRequest(b.actor, packet{0x29}.text(a.actor.name).ints(3), now) || !g.partyRequest(a.actor, packet{0x2a}.ints(1), now) {
			t.Fatal("party")
		}
		must(b.syncPeers())
		must(a.syncPeers())
		before := b.base().hp * .2
		cast := func(at time.Time) {
			t.Helper()
			b.regen = at.Add(time.Minute)
			b.publishPeer()
			must(a.syncPeers())
			must(a.partySkill(at, b.actor.id, 1011))
			if len(a.pending) != 1 || a.pending[0].witness == nil {
				t.Fatal("missing real targeted cast")
			}
			tickShield(t, a, a.ready)
			tickShield(t, b, a.ready)
		}
		b.health = before
		n := &npc{id: 810450, point: at, hp: 100, maxHP: 100, data: &npcData{Type: "Monster", Level: 1}}
		must(b.land(n, now, 5))
		cast(now)
		key := weak.Make(a.actor)
		if got := b.witness.links[key]; got.trust != 5 || got.aids != 1 || b.health <= before {
			t.Fatal("missing real healing", got, b.health)
		}
		thanked := 0
		for len(a.inbox) > 0 {
			msg := <-a.inbox
			if len(msg) >= 9 && msg[0] == 0x4a && le.Uint32(msg[5:]) == 2 {
				_, rest := readText(msg[9:], 32)
				text, _ := readText(rest, 105)
				if strings.Contains(text, "Спасибо за лечение") {
					thanked++
				}
			}
		}
		if thanked != 1 {
			t.Fatal("private thank-you", thanked)
		}
		now = now.Add(2 * time.Minute)
		must(b.land(n, now, 5))
		b.health = b.base().hp
		cast(now)
		if got := b.witness.links[key]; got.trust != 5 || got.aids != 1 || len(w.clanPlans.officers.links) != 0 {
			t.Fatal("full HP or player recorded as officer", got)
		}
		t.Log("player skill 1011 healed the bot in combat, one private acknowledgement, no credit at full HP")
		check(w, a, b)
	})
}
