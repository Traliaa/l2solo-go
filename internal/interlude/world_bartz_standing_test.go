package interlude

import (
	"strings"
	"testing"
	"time"
	"weak"
)

func standingSettings(t *testing.T) {
	t.Helper()
	t.Setenv(standingFlag, "1")
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv(witnessFlag, "1")
}

func standingPacket(t *testing.T, a, b *play, want string) {
	t.Helper()
	count := 0
	for len(a.inbox) > 0 {
		msg := <-a.inbox
		if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(b.actor.id) {
			continue
		}
		name, rest := readText(msg[9:], 32)
		text, tail := readText(rest, 105)
		if le.Uint32(msg[5:]) != 2 || tail == nil || name != b.actor.name || !strings.Contains(text, want) || want == "" {
			t.Fatal("unexpected reply", text)
		}
		count++
	}
	if want != "" && count != 1 {
		t.Fatal("missing or duplicate", want, count)
	}
}

func TestBartzStandingPrivate(t *testing.T) {
	standingSettings(t)
	a, b := witnessPair(t, aidRank(1011))
	for _, s := range []*play{a, b} {
		s.user = s.actor.name
		s.actor.owner = s.user
		s.selected.OwnerName = s.user
	}
	now := time.Now()
	b.actor.markOffense(now)
	castShield(t, a, now)
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	standingPacket(t, a, b, "Спасибо")
	a.actor.party.Store(nil)
	b.actor.party.Store(nil)
	q := botQuestion{bot: b.actor, at: a.ready.Add(2 * time.Second), text: "Помнишь меня?"}
	ask := func(private bool, sender, want string) {
		t.Helper()
		if !b.bartzReply(q, a.actor.id, sender, private) {
			t.Fatal("unhandled")
		}
		standingPacket(t, a, b, want)
	}
	ask(false, a.actor.name, "")
	ask(true, "Wrong", "")
	q.player = &participant{id: a.actor.id}
	ask(true, a.actor.name, "")
	q.player = a.actor
	ask(true, a.actor.name, "Норм сыгрались (5)")
	q.text = "Моя репутация"
	q.at = q.at.Add(2 * time.Second)
	ask(true, a.actor.name, "")
	q.at = q.at.Add(time.Second)
	ask(true, a.actor.name, "Помнят: "+b.actor.name)
	q.at = q.at.Add(3 * time.Second)
	q.text = "Доверие"
	ask(true, a.actor.name, "Случаев помощи: 1")
	q.at = q.at.Add(3 * time.Second)
	for _, key := range []string{standingFlag, witnessFlag, "L2SOLO_BARTZ_CHAT"} {
		t.Setenv(key, "")
		if b.bartzReply(q, a.actor.id, a.actor.name, true) {
			t.Fatal(key)
		}
		t.Setenv(key, "1")
	}
	b.game.server.ID = 2
	if b.bartzReply(q, a.actor.id, a.actor.name, true) {
		t.Fatal("world")
	}
	b.game.server.ID = 1
	a.actor.here.Store(nil)
	ask(true, a.actor.name, "")
}

func TestBartzStandingScores(t *testing.T) {
	for _, c := range []struct {
		n    int
		line string
	}{{-1, "Пока осторожничаю"}, {0, "Пока присматриваюсь"}, {4, "Пока присматриваюсь"}, {5, "Норм сыгрались"}, {13, "Норм сыгрались"}, {14, "Доверяю тебе"}, {31, "Доверяю тебе"}, {32, "За тебя поручусь"}} {
		if standingAttitude(c.n) != c.line {
			t.Fatal(c)
		}
	}
	now := time.Now()
	var l officerLink
	l.add(now, -100)
	if l.trust != -60 || l.value(now.Add(15*24*time.Hour)) != -59 {
		t.Fatal(l)
	}
	l.add(now, 200)
	if l.trust != 100 || l.value(now.Add(15*24*time.Hour-time.Second)) != 100 || l.value(now.Add(15*24*time.Hour)) != 99 || l.trust != 100 {
		t.Fatal(l)
	}
}

func TestBartzStandingOnline(t *testing.T) {
	now := time.Now()
	g := &Game{chat: make(map[*participant]chan packet)}
	h := &participant{id: 1, owner: "same"}
	for i, name := range []string{"A", "B", "C", "D", "E", "F", "Gone", "Player", "NoAid", "Offline", "Faded"} {
		l := officerLink{trust: []int{1, 5, 4, 4, 3, 2, 100, 100, 100, 100, 100}[i], help: now, last: now, aids: 1}
		if name == "NoAid" {
			l.aids = 0
		}
		if name == "Faded" {
			l.last = now.Add(-115 * 24 * time.Hour)
			l.help = l.last
		}
		b := &participant{id: int32(10 + i), name: name, mapBot: name != "Player", worldHunter: true, standing: &bartzStanding{links: map[weak.Pointer[participant]]officerLink{weak.Make(h): l}}}
		if name != "Gone" {
			b.here.Store(&presence{})
		}
		if name != "Offline" {
			g.chat[b] = make(chan packet, 1)
		}
	}
	for range 20 {
		if got := g.standingFriendsLocked(h, now); got != "Помнят: B, C, D, E, F" {
			t.Fatal(got)
		}
	}
	for _, id := range []int32{1, 2} {
		if got := g.standingFriendsLocked(&participant{id: id, owner: "same"}, now); !strings.Contains(got, "Пока никто") {
			t.Fatal(got)
		}
	}
}

func TestBartzStandingLength(t *testing.T) {
	now := time.Now()
	h := &participant{id: 1}
	g := &Game{chat: make(map[*participant]chan packet)}
	for i := range 5 {
		name := strings.Repeat("x", 15) + string(rune('a'+i))
		b := &participant{id: int32(i + 2), name: name, mapBot: true, worldHunter: true, standing: &bartzStanding{links: map[weak.Pointer[participant]]officerLink{weak.Make(h): {trust: 5, aids: 1, last: now, help: now}}}}
		b.here.Store(&presence{})
		g.chat[b] = make(chan packet, 1)
	}
	for _, count := range []int{5, 2} {
		line := "[Бот] " + g.standingFriendsLocked(h, now)
		if got, tail := readText(packet{}.text(line), 105); got != line || tail == nil || strings.Count(line, ", ") != count-1 {
			t.Fatal(line)
		}
		for b := range g.chat {
			b.name = strings.Repeat("🌿", 15) + b.name[15:]
		}
	}
}

func testBartzStandingStorage(t *testing.T, g *Game) {
	t.Helper()
	standingSettings(t)
	runWitnessStorage(t, g, func(a, b *play) {
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		ask := func(h *play, question, want string) {
			t.Helper()
			must(h.process(ctx, packet{0x38}.text(question).ints(2).text(b.actor.name)))
			must(b.socialTick())
			standingPacket(t, h, b, want)
		}
		time.Sleep(time.Until(b.bartzReplyAfter))
		ask(a, "Помнишь меня?", "Норм сыгрались (5)")
		ask(a, "Мои друзья?", "")
		owner := a.user
		a.leave()
		at := position(b.selected)
		_, err := g.db.ExecContext(ctx, `WITH c AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
   VALUES ($1,1,'Another',15,0,0,0,0,$2,$3,$4) RETURNING object_id)
   INSERT INTO interlude_bags(character_id) SELECT object_id FROM c`, owner, at.x+30, at.y, at.z)
		must(err)
		alt := &play{ctx: ctx, game: g, user: owner, stream: &stream{Conn: &packetSink{}}}
		must(alt.list(ctx))
		must(alt.process(ctx, packet{13}.ints(1)))
		must(alt.process(ctx, packet{3}))
		defer alt.leave()
		alt.publishPeer()
		if alt.actor.name != "Another" {
			t.Fatal("wrong character")
		}
		time.Sleep(time.Until(b.bartzReplyAfter))
		ask(alt, "Моя репутация?", "Пока никто")
		t.Log("CT0 private Standing from real healing, repeated query suppressed, second character has no aid history")
	})
}
