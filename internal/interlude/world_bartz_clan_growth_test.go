package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func clanGrowthFixture(t *testing.T) (*play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CLAN_GROWTH", "1")
	t.Setenv("L2SOLO_BARTZ_CLAN", "")
	s, _, _ := bartzClanFixture(t)
	t.Setenv("L2SOLO_BARTZ_CLAN", "")
	s.user = "w1_starter_4"
	s.actor.owner = s.user
	s.selected.OwnerName = s.user
	s.selected.ClassID = 5
	s.game.classes = bartzPartyWorld().g.classes
	s.game.dwarves = &dwarfPack{destiny: true}
	s.game.nobleSkills = []skillDefinition{{ID: 1323}}
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = geo
	s.inside = true
	s.selected.Xp = 2000
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	s.health = s.base().hp
	s.selected.Sp = 20000
	s.actor.clan.rank = 0
	s.ctx = t.Context()
	s.bags = map[int32]bag{s.actor.id: {{InterludeItem: storage.InterludeItem{CharacterID: s.actor.id, ObjectID: 123, ItemID: 57, Quantity: 668000, EquippedSlot: -1}}}}
	n := &npc{id: 71, data: &npcData{Type: "VillageMasterFighter", ID: 30109, pages: map[int]string{0: "<html><body></body></html>"}}, point: position(s.selected)}
	n.x += 100
	s.visible = map[int32]*npc{n.id: n}
	return s, n
}

func TestBartzClanGrowthFunds(t *testing.T) {
	s, _ := clanGrowthFixture(t)
	if s.bartzClanFunded(-1) || s.bartzClanFunded(4) {
		t.Fatal("unsupported clan rank")
	}
	for rank, cost := range []struct{ sp, item, amount int32 }{{20000, 57, 668000}, {100000, 57, 2518000}, {350000, 1419, 1}, {1000000, 3874, 1}} {
		r := int32(rank)
		s.selected.Sp = cost.sp
		v := &s.bag()[0]
		v.ItemID, v.Quantity = cost.item, cost.amount
		if !s.bartzClanFunded(r) {
			t.Fatal("exact balance", rank)
		}
		s.selected.Sp--
		if s.bartzClanFunded(r) {
			t.Fatal("short SP", rank)
		}
		s.selected.Sp++
		v.Quantity--
		if s.bartzClanFunded(r) {
			t.Fatal("short payment or reserve", rank)
		}
		v.Quantity++
		v.CharacterID++
		if s.bartzClanFunded(r) {
			t.Fatal("another owner's stack")
		}
		v.CharacterID--
		v.EquippedSlot = 0
		if s.bartzClanFunded(r) {
			t.Fatal("equipped item")
		}
		v.EquippedSlot = -1
		v.ItemID++
		if s.bartzClanFunded(r) {
			t.Fatal("wrong payment")
		}
	}
	s.selected.Xp = 4000
	s.bag()[0].ItemID = 57
	s.bag()[0].Quantity = 677999
	if s.bartzClanFunded(0) {
		t.Fatal("ignored level reserve")
	}
	s.bag()[0].Quantity++
	if !s.bartzClanFunded(0) {
		t.Fatal("40 x 700 reserve")
	}
}

func TestBartzClanGrowthSafety(t *testing.T) {
	now := time.Now()
	for _, tc := range []string{"off", "world2", "qa", "human", "local", "other account", "mixed party", "follower", "false founder", "subclass", "moving", "casting", "recent combat", "shop", "injured", "too young", "no menu", "no master", "far", "threatened", "pending invite"} {
		t.Run(tc, func(t *testing.T) {
			s, n := clanGrowthFixture(t)
			if !s.bartzClanReady(now) || s.bartzClanMaster() != n {
				t.Fatal("fixture not ready")
			}
			switch tc {
			case "off":
				t.Setenv("L2SOLO_BARTZ_CLAN_GROWTH", "")
			case "world2":
				s.game.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "human":
				s.worldBot = false
			case "local":
				s.localMapBot = true
			case "other account":
				s.user = "ordinary"
				s.selected.OwnerName = s.user
				s.actor.owner = s.user
			case "mixed party":
				s.actor.party.Store(&partyRoster{members: []*participant{s.actor, {id: 5}}})
			case "follower":
				s.actor.clan.leader = false
			case "false founder":
				s.actor.clan.id++
			case "subclass":
				s.activeSlot = 1
			case "moving":
				s.move.remaining = []point{n.point}
			case "casting":
				s.pending = []impact{{target: n}}
			case "recent combat":
				s.actor.markOffense(now)
			case "shop":
				s.managing = true
			case "injured":
				s.health = s.base().hp * .5
			case "too young":
				s.selected.Xp = 900
			case "no menu":
				s.game.dwarves = nil
			case "no master":
				n.data.Type = "Merchant"
			case "far":
				n.x += 151
			case "threatened":
				mob := &npc{id: 72, data: &npcData{Type: "Monster"}, hp: 1}
				mob.hate = map[*participant]int64{s.actor: 1}
				s.visible[mob.id] = mob
			case "pending invite":
				s.actor.pendingInvite.Store(true)
			}
			if acted, err := s.tryBartzClanGrowth(now); acted || err != nil || s.actor.clan.rank != 0 || s.selected.Sp != 20000 || s.count(57) != 668000 || s.target != 0 {
				t.Fatal("unsafe attempt", acted, err)
			}
		})
	}
}

func TestBartzClanGrowthVisit(t *testing.T) {
	s, n := clanGrowthFixture(t)
	now := time.Now()
	s.actor.party.Store(&partyRoster{members: []*participant{s.actor, {id: 6, worldHunter: true}, {id: 7, worldHunter: true}}})
	if !s.bartzClanReady(now) {
		t.Fatal("idle hunting trio blocked")
	}
	n.data.pages[0] = "No clan actions"
	if acted, err := s.tryBartzClanGrowth(now); acted || err != nil || s.pageSource != n || s.target != n.id {
		t.Fatal("NPC dialogue", acted, err)
	}
	if s.clanGrowth.next != now.Add(15*time.Second) {
		t.Fatal("no retry delay")
	}
	s.target = 0
	if acted, err := s.tryBartzClanGrowth(now.Add(time.Second)); acted || err != nil || s.target != 0 {
		t.Fatal("early retry")
	}
}

func TestBartzClanGrowthNotification(t *testing.T) {
	leader, m, other := bartzClanFixture(t)
	m.actor.mapBot = true
	next := leader.actor.clan
	next.rank++
	leader.publishBartzClanRank(next)
	if m.actor.clan.rank != 1 || other.actor.clanUpdate.Load() != nil {
		t.Fatal("foreign session mutated")
	}
	if err := m.socialTick(); err != nil || m.actor.clan.rank != 2 || m.actor.clan.leader {
		t.Fatal("member failed to refresh", err)
	}
	next.rank++
	leader.publishBartzClanRank(next)
	m.actor.clan = clanRecord{id: 50, name: "New"}
	if err := m.socialTick(); err != nil || m.actor.clan.rank != 0 || m.actor.clanUpdate.Load() != nil {
		t.Fatal("notification crossed clan switch")
	}
}

func TestBartzClanGrowthChat(t *testing.T) {
	_, p, _ := bartzClanFixture(t)
	t.Setenv("L2SOLO_BARTZ_CLAN", "")
	t.Setenv("L2SOLO_BARTZ_CLAN_GROWTH", "1")
	if err := p.say(packet{}.text("уровень клана?").ints(4)); err != nil {
		t.Fatal(err)
	}
	if len(p.inbox) != 2 {
		t.Fatal("missing clan update answer")
	}
	<-p.inbox
	expectBartzChat(t, p, 4, "Уровень клана 1. Для уровня 2")
	if p.actor.invite != nil {
		t.Fatal("unexpected invitation")
	}
}
