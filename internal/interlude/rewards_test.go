package interlude

import (
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"l2solo/internal/storage"
)

func TestRewardShare(t *testing.T) {
	d := &npcData{Level: 1}
	d.Reward.XP = 29
	d.Reward.SP = 2
	n := &npc{data: d}
	n.damage = map[*participant]int64{}
	for i, v := range []int64{30, 10, 1, 100, 100} {
		a := &participant{id: int32(i + 1)}
		p := &presence{level: 1}
		if i == 1 {
			p.level = 7
		}
		if i == 3 {
			p.x = 1501
		}
		if i != 4 {
			a.here.Store(p)
		}
		n.damage[a] = v
	}
	r, id := n.split()
	if id != 1 || len(r) != 2 || r[0].xp != 21 || r[0].sp != 1 || r[1].xp != 6 || r[1].sp != 0 {
		t.Fatal(id, r)
	}
}
func testFighter(p gamePack, id int32, n *npc) *play {
	c := &character{ObjectID: 1, ClassID: id, PosX: n.x, PosY: n.y, PosZ: n.z}
	s := &play{stream: &stream{Conn: &packetSink{}}, selected: c, game: &Game{gamePack: p, reference: midnight(time.Now())}, inside: true, bags: map[int32]bag{}, visible: map[int32]*npc{n.id: n}, cell: cellID(n.point)}
	s.enter()
	return s
}
func checkResponse(t *testing.T, p gamePack, n *npc) {
	t.Helper()
	now := time.Now()
	s := testFighter(p, 10, n)
	if len(p.restart.zones) != 145 || len(p.restart.towns) == 0 {
		t.Fatal("restart data")
	}
	if s.base().atXP(67).level != 1 || s.base().atXP(68).level != 2 {
		t.Fatal("level bounds")
	}
	if le.Uint32(s.base().atXP(2884).skillList()[1:]) != uint32(len(s.base().skills)+1) {
		t.Fatal("level five auto skill")
	}
	robe := p.defs[425]
	if !robe.robe {
		t.Fatal("magic armor")
	}
	naked, _, _ := s.attributes()
	s.bags[1] = bag{{storage.InterludeItem{ItemID: 425, EquippedSlot: 10, Quantity: 1}, robe}}
	clothed, _, _ := s.attributes()
	if clothed.mpFactor != 1.2 || naked.mpFactor != 1 || clothed.mSpeed <= naked.mSpeed || clothed.pSpeed <= naked.pSpeed {
		t.Fatal("passive effects", clothed.mpFactor, clothed.mSpeed, naked.mSpeed)
	}
	s.bags[1] = nil
	if err := s.respond(n, now); err != nil || n.victim != nil {
		t.Fatal("passive", err)
	}
	if err := s.land(n, now, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.respond(n, now); err != nil || n.victim != s.actor || !n.hit.After(now) {
		t.Fatal("retaliation", err)
	}
	n.amount = 4
	full := s.health
	if err := s.respond(n, n.hit.Add(-1)); err != nil || s.health != full {
		t.Fatal("early hit", err)
	}
	if err := s.respond(n, n.hit); err != nil || s.health != full-4 {
		t.Fatal("missing hit", err)
	}
	if n.health(now.Add(regenPeriod), 0) != n.maxHP-3 {
		t.Fatal("NPC regeneration")
	}
	s.mp -= 10
	if err := s.updateLife(now); err != nil {
		t.Fatal(err)
	}
	before := s.mp
	if err := s.updateLife(now.Add(regenPeriod)); err != nil || s.mp <= before || s.health <= full-4 {
		t.Fatal("regen", err)
	}
	s.health = 2
	if err := s.action(packet{47}.ints(1216, 0).bytes(0), now.Add(4*time.Second)); err != nil || len(s.pending) != 1 {
		t.Fatal("self heal", err)
	}
	s.visible = nil
	if err := s.tick(s.ready); err != nil || s.health < 44 {
		t.Fatal("heal", s.health, err)
	}
	s.leave()
	s = testFighter(p, 49, n)
	cast := packet{47}.ints(1001, 0).bytes(0)
	initial, _, _ := s.attributes()
	if err := s.action(cast, now); err != nil || s.cry == nil {
		t.Fatal("Soul Cry", err)
	}
	modified, _, _ := s.attributes()
	if modified.attack-initial.attack != 4.5 || s.cryTick.Sub(now) != 3330*time.Millisecond {
		t.Fatal(modified.attack, initial.attack)
	}
	s.setMana(1)
	if err := s.updateLife(s.cryTick); err != nil || s.cry != nil {
		t.Fatal("exhausted", err)
	}
	s.leave()
	s = testFighter(p, 0, n)
	s.health = 0
	s.actor.here.Store(nil)
	if err := s.restartTown(packet{0x6d}.ints(0)); err != nil || s.health <= 0 || !s.move.dirty {
		t.Fatal("restart", err, position(s.selected))
	}
	s.leave()
	n.battle = battle{}
	n.hp = n.maxHP
}
func TestRewardPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_CT0_REWARD_DB")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n *npc
	for _, group := range p.npcs {
		for _, v := range group {
			if v.data.ID == 18342 && v.x>>15 == regionX>>15 && v.y>>15 == regionY>>15 {
				n = v
				break
			}
		}
	}
	if n == nil {
		t.Fatal("gremlin")
	}
	s := testFighter(p, 0, n)
	s.ctx = t.Context()
	s.user = "testreward"
	s.game.db = db
	s.game.q = storage.New(db)
	if _, err = db.ExecContext(s.ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ('testreward','fixture',true)"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, e := db.Exec("DELETE FROM interlude_characters WHERE owner_name='testreward'"); e != nil {
			t.Error(e)
		}
		if _, e := db.Exec("DELETE FROM player_accounts WHERE username='testreward'"); e != nil {
			t.Error(e)
		}
	}()
	checkStarterBars(t, s)
	if _, err = s.game.q.CreateInterludeCharacter(s.ctx, storage.CreateInterludeCharacterParams{OwnerName: s.user, Name: "RewardTest", PosX: n.x, PosY: n.y, PosZ: n.z}); err != nil {
		t.Fatal(err)
	}
	chars, err := s.game.q.InterludeCharacters(s.ctx, s.user)
	if err != nil || len(chars) != 1 {
		t.Fatal(err)
	}
	s.chars = chars
	s.selected = &chars[0]
	s.enter()
	if err = s.loadBags(s.ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.actor.owner = "another"
	if err := s.land(n, now, n.maxHP); err == nil || n.hp != n.maxHP || n.resolving || len(s.game.ground.items) > 0 {
		t.Fatal("failed award committed death", err)
	}
	s.actor.owner = s.user
	total := int32(0)
	for i := range 3 {
		now = now.Add(16 * time.Second)
		if n.health(now, 0) != n.maxHP {
			t.Fatal("respawn")
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if e := s.land(n, now, n.maxHP); e != nil {
					t.Error(e)
				}
			})
		}
		wg.Wait()
		if err = s.tick(now); err != nil || len(s.seen) != 1 || s.selected.Xp != 29*int64(i+1) {
			t.Fatal("reward", err, len(s.seen), s.selected.Xp)
		}
		for id, v := range s.seen {
			if v.count < 7 || v.count > 13 {
				t.Fatal(v.count)
			}
			total += v.count
			outsider := testFighter(p, 0, n)
			outsider.game = s.game
			outsider.selected.ObjectID = 0
			outsider.selected.PosX = v.x
			outsider.selected.PosY = v.y
			outsider.selected.PosZ = v.z
			if e := outsider.pick(id, now.Add(15*time.Second-time.Nanosecond)); e != nil || v.claimed {
				t.Fatal("protected drop", e)
			}
			// Exercise the real Action route, including an out-of-date
			// ValidatePosition and repeated clicks during approach.
			if z, ok := p.geo.nearest(v.point); !ok || z.z != v.z {
				t.Fatal("floating drop", v.point)
			}
			terrain := s.game.geo
			s.game.geo, err = parseRegion(flatMap(int16(v.z)))
			if err != nil {
				t.Fatal(err)
			}
			s.selected.PosX, s.selected.PosY, s.selected.PosZ = v.x-300, v.y, v.z
			sink := s.Conn.(*packetSink)
			sink.buf.Reset()
			click := packet{4}.ints(id, 0, 0, 0).bytes(0)
			if i == 0 {
				s.selected.PosX = v.x
				if err = s.action(click, now); err != nil || !v.claimed {
					t.Fatal("direct pickup", err)
				}
			} else {
				for range 2 {
					if err = s.action(click, now); err != nil || s.picking != id || v.claimed {
						t.Fatal("approach", err)
					}
				}
				s.movement(packet{0x48}.ints(v.x, v.y, v.z, 0, 0), now)
				if len(s.move.path) == 0 {
					t.Fatal("route cancelled by position report")
				}
				s.advance(now.Add(4 * time.Second))
				if err = s.tick(now.Add(4 * time.Second)); err != nil || s.picking != 0 || !v.claimed {
					t.Fatal("pickup", err)
				}
				if d := distance2(position(s.selected), v.point); d < 1 || d > s.pickupRange() {
					t.Fatal("pickup distance", d)
				}
			}
			var received, removed, notified, ack int
			for frames := sink.buf.Bytes(); len(frames) > 0; {
				size := int(le.Uint16(frames))
				msg := frames[2:size]
				frames = frames[size:]
				switch msg[0] {
				case 0x25:
					ack++
				case 13:
					if len(msg) != 21 || int32(le.Uint32(msg[5:])) != id {
						t.Fatal("wrong pickup object")
					}
					received++
				case 18:
					if len(msg) == 9 && int32(le.Uint32(msg[1:])) == id {
						if received != 1 || le.Uint32(msg[5:]) != 0 {
							t.Fatal("invalid removal")
						}
						removed++
					}
				case 0x64:
					notified++
					if int32(le.Uint32(msg[len(msg)-4:])) != v.count {
						t.Fatal("wrong amount")
					}
				}
			}
			if removed != 1 || s.seen[id] != nil || s.game.ground.items[id] != nil {
				t.Fatal("pickup left visible object", id, removed)
			}
			if received != 1 || notified != 1 {
				t.Fatal("pickup messages", received, notified)
			}
			if ack < 1 || i != 0 && ack < 2 {
				t.Fatal("unacknowledged pickup", i, ack)
			}
			from := position(s.selected)
			step := packet{1}.ints(from.x-100, from.y, from.z, from.x, from.y, from.z, 1)
			if e := s.process(s.ctx, step); e != nil || len(s.move.path) == 0 {
				t.Fatal("movement after pickup", e)
			}
			s.advance(now.Add(8 * time.Second))
			if position(s.selected) == from {
				t.Fatal("stationary after pickup")
			}
			s.game.geo = terrain
			if err = s.pick(id, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	rows, err := s.game.q.InterludeCharacters(s.ctx, s.user)
	if err != nil || len(rows) != 1 || rows[0].Xp != 87 || rows[0].Sp != 6 || s.base().level != 2 {
		t.Fatal(err, rows)
	}
	if err = s.loadBags(s.ctx); err != nil {
		t.Fatal(err)
	}
	stacks := 0
	for _, i := range s.bag() {
		if i.ItemID == 57 {
			stacks++
			if i.Quantity != total {
				t.Fatal(i.Quantity, total)
			}
		}
	}
	if stacks != 1 {
		t.Fatal(stacks)
	}
	checkShortcuts(t, s)
	checkLootDB(t, s, now)
	checkAutoLoot(t, s, n, now.Add(time.Minute))
}

func TestAdenaRemovalForObserver(t *testing.T) {
	for _, visible := range []bool{false, true} {
		viewer, picker := peerPair(t)
		picker.publishPeer()
		syncPlayers(t, viewer)
		peerPackets(t, viewer, 3)
		v := &pile{id: 100, item: 57, count: 7, picker: picker.actor}
		viewer.seen = map[int32]*pile{v.id: v}
		if !visible {
			viewer.peers = nil
		}
		now := time.Now()
		if err := viewer.syncLoot(now); err != nil {
			t.Fatal(err)
		}
		want := []byte{18}
		if visible {
			want = []byte{13, 18}
		}
		frames := peerPackets(t, viewer, want...)
		last := frames[len(frames)-1]
		if len(last) != 9 || int32(le.Uint32(last[1:])) != v.id || le.Uint32(last[5:]) != 0 {
			t.Fatal("wrong deletion", last)
		}
		if err := viewer.syncLoot(now); err != nil {
			t.Fatal(err)
		}
		peerPackets(t, viewer)
	}
}
