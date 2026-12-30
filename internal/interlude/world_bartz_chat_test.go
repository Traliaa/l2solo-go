package interlude

import (
	"strings"
	"testing"
	"time"
)

func bartzChatFixture() (*play, *play, *play) {
	g := &Game{}
	g.server.ID = 1
	join := func(id int32, name string, hunter bool) *play {
		a := &participant{id: id, name: name, mapBot: hunter}
		a.here.Store(&presence{})
		s := &play{game: g, worldBot: hunter, life: life{actor: a, health: 1},
			selected: &character{ObjectID: id, Name: name, ClassID: 97}, stream: &stream{Conn: &packetSink{}}}
		s.joinChat()
		return s
	}
	return join(1, "Alden", true), join(2, "Hero", false), join(3, "Other", false)
}

func expectBartzChat(t *testing.T, s *play, channel uint32, phrase string) {
	t.Helper()
	select {
	case msg := <-s.inbox:
		name, rest := readText(msg[9:], 32)
		text, tail := readText(rest, 105)
		if name != "Alden" || le.Uint32(msg[5:]) != channel || tail == nil || !strings.HasPrefix(text, "[Бот] ") || !strings.Contains(text, phrase) {
			t.Fatalf("unexpected chat %s %s", name, text)
		}
	default:
		t.Fatal("no reply")
	}
}

func TestBartzChatLocal(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	b, p, other := bartzChatFixture()
	hear := func(channel int32, text string) {
		b.hearQuestion(packet{0x4a}.ints(2, channel).text("Hero").text(text))
	}
	other.actor.here.Store(&presence{point: point{x: 1251}})
	for _, line := range []string{"ку", "Alden, пати", "Alden, //admin", "Alden, статус", "[Бот] Alden, ку", "Alden2, лвл"} {
		hear(0, line)
	}
	hear(4, "Alden, команды")
	hear(0, "alden, КОМАНДЫ!")
	expectBartzChat(t, p, 0, "пати")
	hear(0, "Alden, ку")
	if len(p.inbox) != 0 || len(other.inbox) != 0 {
		t.Fatal("cooldown or distance bypass")
	}
	b.bartzReplyAfter = time.Time{}
	group := &partyRoster{members: []*participant{b.actor, p.actor}}
	b.actor.party.Store(group)
	p.actor.party.Store(group)
	other.actor.here.Store(&presence{})
	hear(3, "состав?")
	expectBartzChat(t, p, 3, "нас 2")
	if len(other.inbox) != 0 {
		t.Fatal("party leak")
	}
}

func TestBartzChatWhisper(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	b, p, other := bartzChatFixture()
	b.game.dialogue = make(chan botQuestion, 3)
	p.actor.here.Store(&presence{point: point{x: 5000}})
	tell := func(text string) {
		t.Helper()
		if err := p.say(packet{}.text(text).ints(2).text("Alden")); err != nil {
			t.Fatal(err)
		}
		if err := b.socialTick(); err != nil {
			t.Fatal(err)
		}
	}
	tell("лвл?")
	expectBartzChat(t, p, 2, "1 лвл, биш")
	b.bartzReplyAfter = time.Time{}
	tell("личное сообщение")
	tell("привет")
	expectBartzChat(t, p, 2, "Ку")
	if len(other.inbox) != 0 || len(b.game.dialogue) != 0 {
		t.Fatal("private message left whisper channel")
	}
}

func TestBartzChatIsolation(t *testing.T) {
	b, p, _ := bartzChatFixture()
	b.game.dialogue = make(chan botQuestion, 1)
	t.Setenv("L2SOLO_BARTZ_CHAT", "0")
	b.hearQuestion(packet{0x4a}.ints(2, 0).text("Hero").text("Alden, команды"))
	if len(b.game.dialogue) != 1 || len(p.inbox) != 0 {
		t.Fatal("changed default gateway")
	}
	whisper := func() {
		t.Helper()
		if err := p.say(packet{}.text("ку").ints(2).text("Alden")); err != nil || len(b.inbox) != 0 {
			t.Fatal("unexpected whisper admission", err)
		}
	}
	whisper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	b.game.server.ID = 2
	whisper()
	b.game.server.ID = 1
	b.worldBot = false
	b.joinChat()
	whisper()
}
