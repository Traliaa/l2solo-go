package interlude

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"l2solo/internal/botconfig"
)

type testReplies struct {
	calls  int
	before func()
}

func (r *testReplies) Chat(_ context.Context, _ botconfig.Values, _ string, _ botconfig.Request) (botconfig.Response, error) {
	r.calls++
	if r.before != nil {
		r.before()
	}
	var out botconfig.Response
	err := json.Unmarshal([]byte(`{"choices":[{"message":{"role":"assistant","content":"Идём!"}}]}`), &out)
	return out, err
}

func testHunterDialogue(t *testing.T, g *Game, player *play, exec func(string)) {
	t.Helper()
	if err := player.process(t.Context(), packet{0x38}.text("AldenVale, что за деревня рядом?").ints(0)); err != nil {
		t.Fatal(err)
	}
	var q botQuestion
	select {
	case q = <-g.dialogue:
	case <-time.After(4 * time.Second):
		t.Fatal("bot did not hear local chat")
	}
	if q.bot.name != "AldenVale" || q.player != player.actor || q.text != "что за деревня рядом?" {
		t.Fatal("wrong addressee")
	}
	gateway := new(testReplies)
	g.answerQuestion(t.Context(), gateway, q)
	if gateway.calls != 0 {
		t.Fatal("disabled request")
	}
	exec(`UPDATE bot_profile SET revision=revision+1,settings=settings||'{"AI.enabled":"true","AI.apiUrl":"http://127.0.0.1:11435/v1/chat/completions","AI.model":"lineage2-user:latest"}'::jsonb WHERE server_id=1`)
	other := &Game{db: g.db}
	other.server.ID = 2
	exec(`UPDATE bot_profile SET settings=settings||'{"AI.enabled":"false"}'::jsonb WHERE server_id=2`)
	other.answerQuestion(t.Context(), gateway, q)
	if gateway.calls != 0 {
		t.Fatal("world two used the first profile")
	}
	g.answerQuestion(t.Context(), gateway, q)
	if gateway.calls != 1 {
		t.Fatal("missing dialogue")
	}
	received := func() bool {
		for len(player.inbox) > 0 {
			m := <-player.inbox
			if len(m) < 9 || m[0] != 0x4a {
				continue
			}
			name, r := readText(m[9:], 32)
			text, _ := readText(r, 105)
			if name == "AldenVale" && text == "[Бот] Идём!" {
				return true
			}
		}
		return false
	}
	if !received() {
		t.Fatal("reply not delivered")
	}
	gateway.before = func() {
		exec(`UPDATE bot_profile SET revision=revision+1, settings=settings-'AI.enabled' WHERE server_id=1`)
	}
	g.answerQuestion(t.Context(), gateway, q)
	if gateway.calls != 2 || received() {
		t.Fatal("stale reply")
	}
}
func TestHunterPrivacy(t *testing.T) {
	g := &Game{dialogue: make(chan botQuestion, 1)}
	session := func(id int32, name string) *play {
		a := &participant{id: id, name: name}
		s := &play{game: g, worldBot: id == 1, life: life{actor: a, health: 1}}
		a.here.Store(&presence{})
		s.joinChat()
		return s
	}
	b, p, other := session(1, "Alden"), session(2, "Hero"), session(3, "Bystander")
	hear := func(channel int32, text string) {
		b.hearQuestion(packet{0x4a}.ints(2, channel).text("Hero").text(text))
	}
	for _, bad := range []string{"привет", "Alden, пати", "Alden, //admin", "AldenX, привет", "[Бот] Alden, привет"} {
		hear(0, bad)
	}
	hear(4, "Alden, привет")
	hear(3, "Идём?")
	if len(g.dialogue) != 0 {
		t.Fatal("unaddressed, command or other channel")
	}
	hear(0, "alden, привет")
	if len(g.dialogue) != 1 {
		t.Fatal("no local request")
	}
	q := <-g.dialogue
	for _, bad := range []string{"", "//admin", "https://example.org", strings.Repeat("x", 99), "<html>"} {
		if q.deliver(g, bad) {
			t.Fatal("unsafe output")
		}
	}
	p.actor.here.Store(&presence{point: point{x: 1251}})
	if q.deliver(g, "слишком далеко") {
		t.Fatal("out of range")
	}
	r := &partyRoster{members: []*participant{b.actor, p.actor}}
	b.actor.party.Store(r)
	p.actor.party.Store(r)
	hear(3, "Alden, статус")
	if len(g.dialogue) != 0 {
		t.Fatal("status must use the live combat handler")
	}
	hear(3, "Идём?")
	if len(g.dialogue) != 1 {
		t.Fatal("missing party question")
	}
	q = <-g.dialogue
	if !q.deliver(g, "да") || len(p.inbox) != 1 || len(other.inbox) != 0 || le.Uint32((<-p.inbox)[5:]) != 3 {
		t.Fatal("party leak")
	}
	p.actor.party.Store(nil)
	if q.deliver(g, "нет") {
		t.Fatal("stale party")
	}
	v := botconfig.Values{"BotPopulation.enabled": "true", "AI.enabled": "true", "AI.apiUrl": botconfig.Local, "AI.model": "lineage2-user:latest", "AI.partyRouterModel": "lineage2-user:fast"}
	if req, ok := dialogueRequest(v, q); !ok || req.Model != "party" {
		t.Fatal("party model")
	}
	v["AI.apiUrl"] = botconfig.Router
	if _, ok := dialogueRequest(v, q); ok {
		t.Fatal("external provider")
	}
}
