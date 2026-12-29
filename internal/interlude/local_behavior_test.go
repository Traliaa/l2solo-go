//go:build localdev && botworldtest

package interlude

import (
	"bytes"
	"testing"
	"time"

	"l2solo/internal/botconfig"
	pop "l2solo/internal/bots/population"
)

func TestManagedBehavior(t *testing.T) {
	v := botconfig.Defaults()
	b := new(managedBehavior)
	now := time.Unix(1_000_000, 0)
	b.apply(v)
	if b.say(4) != "Привет!" || b.say(14) != "Передохнём?" || !b.diagnostics {
		t.Fatal("default speech")
	}
	pair := [2]int32{10, 11}
	b.last[10] = now
	b.pairs[pair] = now
	b.scenes[pair] = conversation{start: now}
	v["BotPopulation.speechLanguage"] = "pt"
	v["BotPopulation.devLogPlayerChat"] = "false"
	v["BotPopulation.ambientSceneCooldownMs"] = "1000"
	v["BotPopulation.ambientPairCooldownMs"] = "120000"
	v["BotPopulation.ambientSceneTtlMs"] = "500"
	b.apply(v)
	if b.diagnostics || b.say(4) != "Olá!" || b.ttl != 2500*time.Millisecond || b.ready(pair, now.Add(119*time.Second)) || !b.ready(pair, now.Add(120*time.Second)) {
		t.Fatal("profile changed incorrectly")
	}
	if b.ready([2]int32{10, 12}, now.Add(89*time.Second)) || !b.ready([2]int32{10, 12}, now.Add(90*time.Second)) {
		t.Fatal("conversation cooldown")
	}
	v["BotPopulation.ambientScenesEnabled"] = "false"
	b.apply(v)
	if len(b.scenes) != 0 || b.ready(pair, now.Add(time.Hour)) {
		t.Fatal("disabled conversation retained")
	}
	for _, lines := range managedSpeech {
		for _, line := range lines {
			if line == "" {
				t.Fatal("missing translation")
			}
		}
	}
}

func TestManagedReserve(t *testing.T) {
	v := botconfig.Defaults()
	now := time.Unix(1_000_000, 0)
	v["BotPopulation.generatedColdSeedDelayMs"] = "1200"
	v["BotPopulation.generatedColdBatchSize"] = "1"
	v["BotPopulation.starterBotsPerRace"] = "1"
	v["BotPopulation.activationRadius"] = "5"
	b := new(managedBehavior)
	b.apply(v)
	b.reserve = managedReserve{since: now, admitted: map[int64]pop.Member{}, players: []point{{x: 3, y: 4, z: 900}}}
	var pool []localCandidate
	for i, class := range []int{0, 18, 31, 44, 53, 0, 18, 31, 44, 53, 0, 18, 31, 44, 53} {
		pool = append(pool, localCandidate{Hunter: pop.Hunter{ID: int64(i + 1), Level: 1, ClassID: class}})
	}
	b.stage(pool, now.Add(time.Second))
	if b.eligible(&pool[0]) {
		t.Fatal("admitted before wave")
	}
	b.stage(pool, now.Add(1200*time.Millisecond))
	if len(b.reserve.admitted) != 5 || !b.eligible(&pool[0]) {
		t.Fatal("partial wave", b.reserve.admitted)
	}
	v["BotPopulation.activationRadius"] = "4"
	v["BotPopulation.starterBotsPerRace"] = "2"
	b.apply(v)
	b.stage(pool, now.Add(2400*time.Millisecond))
	if len(b.reserve.admitted) != 10 || b.eligible(&pool[0]) {
		t.Fatal("reload ignored", b.reserve.admitted)
	}
}
func TestManagedRisk(t *testing.T) {
	v := botconfig.Defaults()
	b := new(managedBehavior)
	b.apply(v)
	b.half[10] = 5
	first := b.bias(1, 10, 2)
	b.kills = map[int32]int{1: 5}
	second := b.bias(1, 10, 2)
	if first == 1 || (second-1)/(first-1) >= 1 {
		t.Fatal("not learning")
	}
	var d managedDuel
	rolls := 0
	draw := func() float64 { rolls++; return .6 }
	if d.retreat(.2, b.aggression, draw) || rolls != 0 {
		t.Fatal("early check")
	}
	v["BotPopulation.knowledgeErrorsEnabled"] = "false"
	v["BotPopulation.pvpAggression"] = "0"
	b.apply(v)
	if b.bias(1, 10, 2) != 1 || !d.retreat(.2, b.aggression, draw) || !d.retreat(.2, b.aggression, draw) || rolls != 1 {
		t.Fatal("retreat should roll once")
	}
	var pool []localCandidate
	for i, role := range []string{"tank", "healer", "healer", "dps", "dps", "dps", "dps", "dps", "dps"} {
		pool = append(pool, localCandidate{Hunter: pop.Hunter{ID: int64(i + 1), Level: 27, Role: role, ClassID: 4}})
	}
	if b.raidShortlist(pool[:8], 20) != nil || len(b.raidShortlist(pool, 20)) != 9 {
		t.Fatal("raid composition")
	}
	pool[0].Level = 28
	if b.raidShortlist(pool, 20) != nil {
		t.Fatal("curse boundary")
	}
	pool[0].Level = 27
	v["BotPopulation.opportunisticRaidsEnabled"] = "false"
	b.apply(v)
	if b.raidShortlist(pool, 20) != nil {
		t.Fatal("disabled raid")
	}
}

func TestManagedSpeechPacket(t *testing.T) {
	player, bot := peerPair(t)
	player.publishPeer()
	bot.publishPeer()
	p := testPartner(bot)
	b := new(managedBehavior)
	p.behavior = b
	v := botconfig.Defaults()
	for _, tc := range []struct{ lang, text string }{{"fr", "De rien !"}, {"ru", "Всегда пожалуйста!"}, {"es", "¡De nada!"}} {
		v["BotPopulation.speechLanguage"] = tc.lang
		b.apply(v)
		if err := p.chat(bot, packet{0x4a}.ints(player.actor.id, 0).text(player.actor.name).text("Two, спасибо!")); err != nil {
			t.Fatal(err)
		}
		select {
		case msg := <-player.game.chat[player.actor]:
			if !bytes.Equal(msg, packet{0x4a}.ints(bot.actor.id, 0).text(bot.actor.name).text(tc.text)) {
				t.Fatal("wrong language", msg)
			}
		default:
			t.Fatal("no reply")
		}
	}
}
