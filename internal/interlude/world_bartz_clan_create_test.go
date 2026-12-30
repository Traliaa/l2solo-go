package interlude

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func clanCreateFixture(t *testing.T) (*worldTrio, *huntingParty, *play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CLAN_CREATE", "1")
	s, n := clanGrowthFixture(t)
	s.actor.clan = clanRecord{}
	s.actor.here.Store(&presence{point: position(s.selected), level: s.base().level})
	s.bags = nil
	s.selected.Sp = 0
	p := &huntingParty{members: []*play{s}}
	w := &worldTrio{g: s.game, parties: []*huntingParty{p}}
	for i := range 2 {
		id := int32(i + 11)
		user := fmt.Sprintf("w1_starter_%d", i+5)
		a := &participant{id: id, name: user, owner: user, mapBot: true}
		a.here.Store(&presence{point: position(s.selected), level: 20})
		other := &play{ctx: t.Context(), user: user, game: s.game, worldBot: true, inside: true, life: life{actor: a, health: s.health},
			selected: &character{ObjectID: id, OwnerName: user, Name: user, ClassID: 5, Xp: 2000, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}}
		other.joinChat()
		p.members = append(p.members, other)
	}
	if !p.assemble(time.Now()) {
		t.Fatal("failed to form bot party")
	}
	w.members = p.members
	return w, p, s, n
}

func TestBartzClanCreateEligibility(t *testing.T) {
	now := time.Now()
	for _, tc := range []string{"off", "world2", "qa", "pilot", "local", "human", "ordinary account", "not owner", "subclass", "low", "already member", "member joined", "invited", "combat", "movement", "market", "travel", "mass", "boss", "trip", "focus", "incomplete", "outsider", "duplicates", "room", "scattered", "no menu", "no teacher", "too far", "cooldown"} {
		t.Run(tc, func(t *testing.T) {
			w, p, s, n := clanCreateFixture(t)
			s.selected.Xp = 1000
			if w.bartzClanFounder(p, now) != s || s.bartzClanMaster() != n {
				t.Fatal("eligible team rejected")
			}
			mate := p.members[1]
			switch tc {
			case "off":
				t.Setenv("L2SOLO_BARTZ_CLAN_CREATE", "")
			case "world2":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "pilot":
				mate.qaPilot = true
			case "local":
				s.localMapBot = true
			case "human":
				mate.worldBot = false
			case "ordinary account":
				s.user = "ordinary"
				s.selected.OwnerName = s.user
				s.actor.owner = s.user
			case "not owner":
				s.selected.OwnerName = "other"
			case "subclass":
				s.activeSlot = 1
			case "low":
				s.selected.Xp = 900
			case "already member":
				s.actor.clan = clanRecord{id: s.actor.id, name: "Old", leader: true}
			case "member joined":
				mate.actor.clan = clanRecord{id: 50, name: "Other"}
			case "invited":
				mate.actor.clanInvite = clanInvitation{clan: true, until: now.Add(time.Minute)}
			case "combat":
				mate.actor.markOffense(now)
			case "movement":
				s.move.remaining = []point{n.point}
			case "market":
				s.managing = true
			case "travel":
				p.raid.travel = &bartzTransit{}
			case "mass":
				p.raid.mass = &bartzMass{}
			case "boss":
				p.raid.boss = n
			case "trip":
				p.trip = &courseTrip{}
			case "focus":
				p.focus = n
			case "incomplete":
				p.members = p.members[:2]
			case "outsider":
				s.actor.roster().members[1] = &participant{id: 123}
			case "duplicates":
				p.members[2] = mate
			case "room":
				mate.actor.inRoom.Store(true)
			case "scattered":
				mate.selected.PosX += 1300
			case "no menu":
				w.g.dwarves.destiny = false
			case "no teacher":
				n.data.Type = "Merchant"
			case "too far":
				n.x += 151
			case "cooldown":
				w.clanCreate.next = now.Add(time.Minute)
			}
			if got, err := w.tryBartzClanCreate(now); got != nil || err != nil || s.target != 0 || w.clanCreate.name != 0 {
				t.Fatal("unsafe attempt", got, err)
			}
		})
	}
}

func TestBartzClanCreateLeaderAndForm(t *testing.T) {
	w, p, s, n := clanCreateFixture(t)
	now := time.Now()
	r := s.actor.roster()
	r.members[0], r.members[1] = r.members[1], r.members[0]
	if leader := w.bartzClanFounder(p, now); leader != p.members[1] {
		t.Fatal("ignored actual party leader")
	}
	r.members[0], r.members[1] = r.members[1], r.members[0]
	if sent, err := s.bartzSubmitClan(n, "bad name", now); sent || err != nil || s.target != 0 {
		t.Fatal("unsafe name submitted")
	}
	n.data.pages[0] = "No clan form"
	if got, err := w.tryBartzClanCreate(now); got != nil || err != nil || s.pageSource != n || w.clanCreate.name != 0 || s.actor.clan.id != 0 {
		t.Fatal("missing menu bypassed", got, err)
	}
	s.target = 0
	if got, err := w.tryBartzClanCreate(now.Add(time.Second)); got != nil || err != nil || s.target != 0 {
		t.Fatal("repeated empty scan")
	}
	if !hasBypass(s.clanMenu("<html><body></body></html>"), "ClanCreate $cl") {
		t.Fatal("missing create action")
	}
	s.actor.clan = clanRecord{id: s.actor.id, name: bartzClanNames[0], leader: true}
	if hasBypass(s.clanMenu("<html><body></body></html>"), "ClanCreate $cl") || w.bartzClanFounder(p, now) != nil {
		t.Fatal("existing founder selected again")
	}
}

func TestBartzClanCreateNamesAndCadence(t *testing.T) {
	now := time.Now()
	var c bartzClanCreate
	seen := map[string]bool{}
	for i, name := range bartzClanNames {
		if !clanName.MatchString(name) || seen[strings.ToLower(name)] || c.name != i {
			t.Fatal("invalid or duplicate name", name)
		}
		seen[strings.ToLower(name)] = true
		c.advance(now, false)
		if i < len(bartzClanNames)-1 && c.next.Sub(now) != 15*time.Second {
			t.Fatal("collision cooldown")
		}
		now = c.next
	}
	if c.name != 0 || len(seen) != 16 || bartzClanNames[0] != "IronOath" || bartzClanNames[1] != "Moonfall" {
		t.Fatal("unexpected list")
	}
	c.name = len(bartzClanNames) - 1
	c.advance(now, false)
	if c.next.Sub(now) != 30*time.Minute {
		t.Fatal("pool exhausted without backoff")
	}
	c.advance(now, true)
	if c.next.Sub(now) != time.Minute || c.name != 1 {
		t.Fatal("missing world cooldown after creation")
	}
}
