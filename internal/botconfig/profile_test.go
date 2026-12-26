package botconfig

import (
	"strings"
	"testing"
)

func TestProfile(t *testing.T) {
	v := Defaults()
	if k := v.Invalid(); k != "" {
		t.Fatal(k, v[k])
	}
	if !strings.Contains(v.INI(), "intervalDays = 7\n") || !strings.Contains(v.INI(), "registrationLeadMinutes = 1440\n") {
		t.Fatal("siege units")
	}
	for k, s := range map[string]string{"AI.apiUrl": "http://localhost:3000", "AI.temperature": "NaN", "General.maxLevel": "79", "AI.model": "x\n[AI]", "AI.enabled": "1", "Sieges.intervalDays": "12", "AI.maxTokens": "0", "GameServer.port": "65536", "BotPopulation.pvpAggression": "1.1"} {
		v := Defaults()
		v[k] = s
		if v.Invalid() == "" {
			t.Error(k)
		}
	}
}

func TestRouting(t *testing.T) {
	v := Defaults()
	v["AI.partyRouterModel"] = "group"
	v["AI.temperature"] = "0.25"
	v["AI.maxTokens"] = "90"
	v["AI.completionLimitParam"] = "max_completion_tokens"
	r := Request{Messages: []Message{{"user", "test"}}, Model: "party", Tokens: 200}
	b, e := v.Body(r)
	for _, s := range []string{`"model":"group"`, `"max_completion_tokens":90`, `"provider":`, `"temperature":0.25`, `"reasoning":`} {
		if e != nil || !strings.Contains(string(b), s) {
			t.Fatal(s, e)
		}
	}
	r.Stream = true
	if _, e = v.Body(r); e != ErrInvalid {
		t.Fatal(e)
	}
	g := new(Gateway)
	v["AI.maxConcurrentRequests"] = "1"
	for range 3 {
		if !g.begin(v) || g.begin(v) {
			t.Fatal("parallel limit")
		}
		g.end(true)
	}
	if g.begin(v) {
		t.Fatal("circuit open")
	}
	v["AI.apiUrl"] = "https://removed.invalid"
	if _, e = g.Chat(t.Context(), v, "", Request{}); e != ErrInvalid {
		t.Fatal(e)
	}
}
