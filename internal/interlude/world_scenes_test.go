package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestFieldScenes(t *testing.T) {
	policy := readScenePolicy([]byte(`{"ambientScenesEnabled":"true","ambientSceneCooldownMs":"300","ambientPairCooldownMs":"120000"}`))
	if policy.language != "ru" || policy.interval != 2*time.Minute || policy.ttl != 8*time.Second {
		t.Fatal(policy)
	}
	if readScenePolicy([]byte(`{}`)).language != "" || readScenePolicy([]byte(`{"ambientScenesEnabled":"true","speechLanguage":"invalid"}`)).language != "" {
		t.Fatal("unexpected enable")
	}
	a, b := peerPair(t)
	a.worldBot, b.worldBot = true, true
	a.actor.mapBot, b.actor.mapBot = true, true
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	player := &play{game: a.game, life: life{actor: &participant{id: 3, name: "Hero"}}}
	player.joinChat()
	player.actor.here.Store(&presence{})
	for _, s := range []*play{a, b} {
		s.peers = map[int32]knownPeer{3: {actor: player.actor}, 1: {actor: a.actor}}
	}
	p := huntingParty{members: []*play{a, b}}
	quiet := make(map[int32]time.Time)
	now := time.Now()
	line := func(d time.Duration, want *participant) {
		t.Helper()
		p.converse(now.Add(d), policy, quiet)
		if len(a.inbox)+len(b.inbox) != 0 {
			t.Fatal("sent to bot")
		}
		if want == nil {
			if len(player.inbox) != 0 {
				t.Fatal("unexpected line", d)
			}
			return
		}
		select {
		case msg := <-player.inbox:
			name, rest := readText(msg[9:], 32)
			text, _ := readText(rest, 105)
			if msg[0] != 0x4a || int32(le.Uint32(msg[1:])) != want.id || le.Uint32(msg[5:]) != 0 || name != want.name || !strings.HasPrefix(text, "[Бот] ") {
				t.Fatal(name, text)
			}
		default:
			t.Fatal("missing line", d)
		}
	}
	line(0, a.actor)
	nearby := huntingParty{members: p.members}
	nearby.converse(now, policy, quiet)
	if len(player.inbox) != 0 {
		t.Fatal("overlapping scene")
	}

	line(time.Second, nil)
	line(1500*time.Millisecond, b.actor)
	line(3*time.Second, a.actor)
	line(time.Minute, nil)
	line(2*time.Minute, a.actor)
	player.actor.here.Store(&presence{point: point{x: 1300}})
	line(122*time.Second, nil)
	player.actor.here.Store(&presence{})
	line(124*time.Second, nil)
	line(4*time.Minute, a.actor)
	policy.language = ""
	line(242*time.Second, nil)
	policy.language = "ru"
	line(244*time.Second, nil)
	line(6*time.Minute, a.actor)
	line(369*time.Second, nil)
}

func checkAmbientChat(t *testing.T, player *play) {
	t.Helper()
	timeout := time.After(9 * time.Second)
	var speakers []string
	for len(speakers) < 3 {
		select {
		case msg := <-player.inbox:
			if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[5:]) != 0 {
				continue
			}
			name, rest := readText(msg[9:], 32)
			text, _ := readText(rest, 105)
			if !strings.HasPrefix(text, "[Бот] ") {
				continue
			}
			speakers = append(speakers, name)
			t.Log(name, text)
		case <-timeout:
			t.Fatal("incomplete ambient dialogue", speakers)
		}
	}
	if speakers[0] != speakers[2] || speakers[0] == speakers[1] {
		t.Fatal(speakers)
	}
}
