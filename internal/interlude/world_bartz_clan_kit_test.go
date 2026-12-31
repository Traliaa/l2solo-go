package interlude

import (
	"testing"
	"time"
)

func clanKitFixture(t *testing.T) (*worldTrio, *huntingParty, bartzClanPledge) {
	t.Helper()
	t.Setenv(clanGearFlag, "1")
	t.Setenv(clanKitFlag, "1")
	w, p, l := clanPlanFixture(t)
	s := p.members[1]
	l.peers = map[int32]knownPeer{s.actor.id: {actor: s.actor}}
	s.peers = map[int32]knownPeer{l.actor.id: {actor: l.actor}}
	helmet := kitArmor(6, 80)
	helmet.mask, helmet.grade = 64, "NONE"
	w.g.defs = itemDefs{6105: helmet}
	s.bags[s.actor.id] = bag{peerPiece(s, 6105, 22, 1)}
	return w, p, bartzClanPledge{leader: l, donor: s, roster: l.actor.roster(), now: time.Now()}
}

func TestBartzClanKitSlot(t *testing.T) {
	for _, why := range []string{"helmet", "gloves", "boots", "chest", "legs", "foreign", "stale", "source id", "enchanted", "stack", "blocked", "pending pair", "dress", "weapon", "shield", "jewelry", "one piece", "wrong mask", "occupied", "full suit", "grade", "wrong class", "low", "temporary", "pvp", "handler", "better", "already worn"} {
		t.Run(why, func(t *testing.T) {
			_, _, guard := clanKitFixture(t)
			s := guard.donor
			item := &s.bag()[0]
			d := &item.def
			add := func(slot, mask int32) {
				h := peerPiece(s, 6105, 25, 1)
				h.ItemID = 6106
				h.def.slot, h.def.mask, h.EquippedSlot = slot, mask, slot
				s.bags[s.actor.id] = append(s.bag(), h)
			}
			want := int32(-1)
			switch why {
			case "helmet":
				want = 6
			case "gloves":
				want = 9
			case "boots":
				want = 12
			case "chest":
				want = 10
			case "legs":
				want = 11
			case "foreign":
				item.CharacterID++
			case "enchanted":
				item.EnchantLevel = 1
			case "stack":
				item.Quantity = 2
			case "blocked":
				s.qaPair.block(item.ObjectID)
			case "pending pair":
				s.qaPair.restore.ObjectID = 1
			case "dress":
				add(10, formalMask)
			case "weapon":
				d.slot, d.mask = 7, 128
			case "shield":
				d.slot, d.mask = 8, 256
			case "jewelry":
				d.slot, d.mask = 3, 8
			case "one piece":
				d.slot, d.mask = 10, 0x8000
			case "wrong mask":
				d.mask = 512
			case "occupied":
				add(6, 64)
			case "full suit":
				d.slot, d.mask = 11, 2048
				add(10, 0x8000)
			case "grade":
				d.grade = "C"
			case "wrong class":
				d.heavy, d.robe = false, true
			case "low":
				s.selected.Xp = 1900
			case "temporary":
				d.temporary = true
			case "pvp":
				d.pvp = &weaponPvP{}
			case "handler":
				d.handler = "other"
			case "better":
				h := peerPiece(s, 6105, 26, 1)
				h.ItemID = 6106
				h.def.stats = map[string]int32{"pDef": 200}
				s.bags[s.actor.id] = append(s.bag(), h)
			case "already worn":
				item.EquippedSlot = 6
			}
			if want >= 0 {
				d.slot, d.mask = want, 1<<want
			}
			gift := item.InterludeItem
			switch why {
			case "stale":
				gift.Quantity++
			case "source id":
				gift.ObjectID = 15
			}
			if got := s.clanKitSlot(gift); got != want {
				t.Fatalf("slot %d, want %d", got, want)
			}
		})
	}
}

func TestBartzClanKitSafety(t *testing.T) {
	for _, why := range []string{"off", "gear", "world", "qa", "local", "guest", "clan", "roster", "moving", "combat", "trade", "invite", "siege", "raid", "trip", "expedition", "threat"} {
		t.Run(why, func(t *testing.T) {
			w, p, g := clanKitFixture(t)
			s := g.donor
			if !w.clanKitReady(p, g) {
				t.Fatal("missing eligible recipient")
			}
			switch why {
			case "off":
				t.Setenv(clanKitFlag, "")
			case "gear":
				t.Setenv(clanGearFlag, "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "local":
				s.localMapBot = true
			case "guest":
				p.members[2].worldBot = false
			case "clan":
				s.actor.clan = clanRecord{}
			case "roster":
				g.roster = &partyRoster{members: g.roster.members}
			case "moving":
				s.approaching = 123
			case "combat":
				s.actor.markOffense(g.now)
			case "trade":
				w.peerTrade.pending = &peerTransfer{buyer: s}
			case "invite":
				s.actor.pendingInvite.Store(true)
			case "siege":
				s.actor.field.Store(&NobleField{})
			case "raid":
				p.raid.travel = &bartzTransit{}
			case "trip":
				p.trip = &courseTrip{}
			case "expedition":
				w.clanPlans.run = &bartzClanRun{party: p}
			case "threat":
				other := &participant{id: 200}
				other.here.Store(&presence{})
				fundGuardMob(p.members[2], other)
			}
			gift := s.bag()[0].InterludeItem
			if err := w.fitClanGift(p, g, gift); err != nil || s.bag()[0].InterludeItem != gift {
				t.Fatal("unsafe fitting", err)
			}
		})
	}
}

func testClanKitStorage(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	p := w.parties[0]
	leader := p.members[0]
	if got, err := w.tryBartzClanGear(now.Add(time.Second)); got != nil || err != nil {
		t.Fatal("repeated gift", err)
	}
	var object, owner int32
	err := w.g.db.QueryRowContext(t.Context(), `SELECT object_id,character_id FROM interlude_items WHERE item_id=6105 AND equipped_slot=6 AND quantity=1 AND character_id<>$1`, leader.actor.id).Scan(&object, &owner)
	if err != nil || object <= 0 || object == leader.findItem(6105).ObjectID {
		t.Fatal("missing equipped helmet", err)
	}
	for _, s := range p.members[1:] {
		if s.actor.id != owner {
			continue
		}
		for _, h := range s.bag() {
			if h.ObjectID == object && h.ItemID == 6105 && h.CharacterID == owner && h.EquippedSlot == 6 && w.peerTrade.bought[[2]int32{owner, 6105}].After(now) {
				t.Log("clan gift equipped immediately", object, owner)
				return
			}
		}
	}
	t.Fatal("missing committed gift in recipient bag")
}
