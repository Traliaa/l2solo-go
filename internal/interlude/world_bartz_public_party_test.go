package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzPublicPartyRoles(t *testing.T) {
	for role, classes := range map[string][]int32{
		"танк":    {4, 5, 6, 19, 20, 32, 33, 90, 91, 99, 106},
		"хил":     {15, 16, 29, 30, 42, 43, 97, 105, 112},
		"заливка": {30, 43, 105, 112}, "свс": {21, 100}, "бд": {34, 107},
		"бафер": {17, 50, 51, 52, 98, 115, 116}, "спойлер": {54, 55, 117}, "крафтер": {56, 57, 118},
		"маг": {12, 13, 27, 40, 94}, "дд": {0, 8, 13, 55, 57, 88, 117},
	} {
		for _, class := range classes {
			if !publicPartyRole(class, role) {
				t.Errorf("class %d should match %s", class, role)
			}
		}
	}
	for _, id := range []int32{-1, 4, 15, 16, 17, 19, 21, 29, 30, 32, 34, 42, 43, 50, 51, 52, 105, 119} {
		if publicPartyRole(id, "дд") || publicPartyRole(id, "маг") {
			t.Errorf("unexpected damage %d", id)
		}
	}
	if publicPartyRole(16, "заливка") || publicPartyRole(0, "маг") || publicPartyRole(0, "неизвестно") {
		t.Fatal("unmatched role accepted")
	}
}

func enablePublicParty(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_PUBLIC_PARTY", "1")
}

func publicPartyFixture(t *testing.T) (*play, *play) {
	t.Helper()
	enablePublicParty(t)
	b, h := peerPair(t)
	b.game.server.ID = 1
	b.game.geo = &region{}
	b.worldBot = true
	b.actor.mapBot = true
	b.actor.worldHunter = true
	for _, s := range []*play{b, h} {
		s.ctx = t.Context()
		s.publishPeer()
	}
	return b, h
}

func publicPartyAsk(t *testing.T, b, h *play, line string) string {
	t.Helper()
	if err := h.process(t.Context(), packet{0x38}.text(line).ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	var response string
	count := 0
	for len(h.inbox) > 0 {
		p := <-h.inbox
		switch p[0] {
		case 0x39:
			count++
			name, _ := readText(p[1:], 16)
			if name != b.actor.name {
				t.Fatal("wrong inviter", name)
			}
		case 0x4a:
			_, tail := readText(p[9:], 32)
			response, _ = readText(tail, 105)
		}
	}
	if count > 1 || count == 1 && h.actor.invite == nil {
		t.Fatal("unexpected invitation count", count)
	}
	if count == 1 {
		return "invite"
	}
	return response
}

func checkPublicPartyJoin(t *testing.T, b, h *play) {
	t.Helper()
	for _, accept := range []int32{0, 1} {
		if msg := publicPartyAsk(t, b, h, "Инв ДД"); msg != "invite" || h.actor.roster() != nil || h.actor.invite != b.actor.invite {
			t.Fatalf("request %d failed: %q, pending %v", accept, msg, h.actor.invite != nil)
		}
		if err := h.process(t.Context(), packet{0x2a}.ints(accept)); err != nil {
			t.Fatal(err)
		}
		if h.actor.invite != nil || b.actor.invite != nil {
			t.Fatal("pending after reply")
		}
		if accept == 0 {
			if h.actor.roster() != nil || b.actor.roster() != nil {
				t.Fatal("refusal created a party")
			}
			b.bartzReplyAfter = time.Time{} // Skip only the bot's dialogue cooldown.
		}
	}
	r := h.actor.roster()
	if r == nil || b.actor.roster() != r || len(r.members) != 2 || r.members[0] != b.actor || r.members[1] != h.actor || r.mode != 4 {
		t.Fatal("wrong leader, roster or loot")
	}
	b.bartzReplyAfter = time.Time{}
	if msg := publicPartyAsk(t, b, h, "инв ДД"); !strings.Contains(msg, "одной пати") || b.actor.roster() != r || h.actor.invite != nil {
		t.Fatalf("repeated request: %q", msg)
	}
}

func TestBartzPublicPartyJoin(t *testing.T) {
	b, h := publicPartyFixture(t)
	checkPublicPartyJoin(t, b, h)
}

func testBartzPublicPartyStorage(t *testing.T, g *Game) {
	t.Helper()
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	enablePublicParty(t)
	b := player("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	h := player("visitor_test", "Visitor", false, "")
	defer h.leave()
	checkPublicPartyJoin(t, b, h)
	var count int
	if err := g.db.QueryRowContext(t.Context(), "SELECT count(*) FROM interlude_characters WHERE object_id IN ($1,$2) AND xp=0 AND sp=300000", b.actor.id, h.actor.id).Scan(&count); err != nil || count != 2 {
		t.Fatal("character state", count, err)
	}
}

func TestBartzPublicPartyLimits(t *testing.T) {
	b, h := publicPartyFixture(t)
	ask := func(line, want string) {
		t.Helper()
		b.bartzReplyAfter = time.Time{}
		if got := publicPartyAsk(t, b, h, line); !strings.Contains(got, want) || (want != "invite" && h.actor.invite != nil) {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	at := *h.actor.here.Load()
	at.x = b.selected.PosX + 1600
	at.level = b.actor.matchLevel() + 9
	h.actor.here.Store(&at)
	ask("ищу пати ДД?", "Подхожу")
	ask("инв хил", "не подхожу")
	ask("инв дд?", "не подхожу")
	ask("инв рыболов", "не подхожу")
}

func TestBartzPublicPartyBlocks(t *testing.T) {
	for _, what := range []string{"distance", "level", "raid", "trade", "guest", "leader", "old", "stale", "off", "world", "cooldown"} {
		t.Run(what, func(t *testing.T) {
			b, h := publicPartyFixture(t)
			var want string
			switch what {
			case "distance", "level":
				at := *h.actor.here.Load()
				if what == "level" {
					at.level = b.actor.matchLevel() + 10
					want = "уровней"
				} else {
					at.x = b.selected.PosX + 1601
					want = "поближе"
				}
				h.actor.here.Store(&at)
			case "raid":
				b.publicPartyBusy = true
				want = publicPartyBusyLine
			case "trade":
				h.actor.deal = &tradeEnd{}
				defer func() { h.actor.deal = nil }()
				want = publicPartyBusyLine
			case "guest", "leader":
				member := h.actor
				if what == "leader" {
					member = b.actor
				}
				member.party.Store(&partyRoster{members: []*participant{{}, member}})
				defer member.party.Store(nil)
				want = "ПЛ"
			case "old", "stale":
				if err := h.whisper("инв дд", packet{}.text(b.actor.name)); err != nil {
					t.Fatal(err)
				}
				if b.actor.publicParty == nil {
					t.Fatal("request not queued")
				}
				if what == "stale" {
					b.actor.publicParty.until = time.Time{}
				} else {
					delete(b.game.chat, h.actor)
					defer func() { b.game.chat[h.actor] = h.inbox }()
					other := &participant{id: h.actor.id, name: h.actor.name}
					other.here.Store(h.actor.here.Load())
					b.game.chat[other] = h.inbox
					defer delete(b.game.chat, other)
				}
				if err := b.socialTick(); err != nil || b.actor.invite != nil || len(h.inbox) != 0 {
					t.Fatal("stale request reached recipient", err)
				}
				return
			case "off":
				t.Setenv("L2SOLO_BARTZ_PUBLIC_PARTY", "")
			case "world":
				b.game.server.ID = 2
			case "cooldown":
				b.bartzReplyAfter = time.Now().Add(time.Minute)
			}
			if got := publicPartyAsk(t, b, h, "инв дд"); !strings.Contains(got, want) || h.actor.invite != nil || b.actor.invite != nil {
				t.Fatalf("got %q, want %q without invitation", got, want)
			}
		})
	}
}

func TestBartzPublicPartyCapacity(t *testing.T) {
	b, h := publicPartyFixture(t)
	r := &partyRoster{members: []*participant{b.actor}, mode: 2}
	b.actor.party.Store(r)
	defer b.actor.party.Store(nil)
	for i := 2; i <= 9; i++ {
		m := &participant{id: int32(i + 10)}
		m.party.Store(r)
		m.here.Store(b.actor.here.Load())
		m.view.Store(b.actor.view.Load())
		b.game.chat[m] = make(chan packet, 4)
		defer delete(b.game.chat, m)
		r.members = append(r.members, m)
	}
	if got := publicPartyAsk(t, b, h, "инв дд"); !strings.Contains(got, "9/9") || b.actor.invite != nil {
		t.Fatal("full roster", got)
	}
	r.members = r.members[:8]
	b.bartzReplyAfter = time.Time{}
	if got := publicPartyAsk(t, b, h, "инв дд"); got != "invite" || h.actor.invite.mode != 2 {
		t.Fatal("eighth member", got)
	}
	prior := h.actor.invite
	b.bartzReplyAfter = time.Time{}
	if got := publicPartyAsk(t, b, h, "инв дд"); !strings.Contains(got, "активное") || h.actor.invite != prior {
		t.Fatal("repeat invite", got)
	}
}
