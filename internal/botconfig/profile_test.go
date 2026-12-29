package botconfig

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProfile(t *testing.T) {
	v := Defaults()
	if k := v.Invalid(); k != "" {
		t.Fatal(k, v[k])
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
	v["AI.apiUrl"] = Router
	v["AI.reasoningEffort"] = "low"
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

func TestLocalModelRoles(t *testing.T) {
	v, err := Decode([]byte(`{"AI.model":"lineage2-user:latest","AI.partyRouterModel":"lineage2-user:fast"}`))
	if err != nil {
		t.Fatal(err)
	}
	probe := func(role, want string) {
		t.Helper()
		b, err := v.Body(Request{Model: role, Messages: []Message{{"user", "test"}}})
		if err != nil || !strings.Contains(string(b), `"model":"`+want+`"`) {
			t.Fatal(role, err)
		}
	}
	if v["AI.apiUrl"] != Local || v["AI.npcModel"] != "lineage2-npc:latest" {
		t.Fatal("wrong local defaults")
	}
	v["AI.npcModel"] = ""
	probe("npc", "lineage2-user:latest")
	v["AI.npcModel"] = "lineage2-npc:latest"
	probe("dialogue", "lineage2-user:latest")
	probe("party", "lineage2-user:fast")
	probe("npc", "lineage2-npc:latest")
	if v.Invalid() != "" {
		t.Fatal("invalid profile")
	}
}

func TestCatalogHelp(t *testing.T) {
	var entries []struct{ ID, Ru, Description string }
	if err := json.Unmarshal(Catalog, &entries); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range entries {
		if seen[f.ID] || strings.TrimSpace(f.Ru) == "" || strings.TrimSpace(f.Description) == "" {
			t.Fatal(f.ID)
		}
		seen[f.ID] = true
	}
}

func TestRetireDatabasePath(t *testing.T) {
	v, err := Decode([]byte(`{"Database.path":"old.sqlite","General.expRate":"2","AI.model":"my-local"}`))
	if err != nil || v["General.expRate"] != "2" || v["AI.model"] != "my-local" {
		t.Fatal("old profile", err)
	}
	if _, ok := v["Database.path"]; ok || strings.Contains(string(Catalog), "Database.path") {
		t.Fatal("retired field")
	}
	v["Database.path"] = "other"
	if v.Invalid() == "" {
		t.Fatal("unexpected file path accepted")
	}
	if _, err = Decode([]byte(`{"Database.other":"unknown"}`)); err == nil {
		t.Fatal("unexpected key silently discarded")
	}
}

func TestRussianSpeechProfile(t *testing.T) {
	const key = "BotPopulation.speechLanguage"
	for raw, want := range map[string]string{`{}`: "ru", `{"BotPopulation.speechLanguage":"en"}`: "en"} {
		v, err := Decode([]byte(raw))
		if err != nil || v[key] != want {
			t.Fatalf("profile %s: got %q, want %q, error %v", raw, v[key], want, err)
		}
	}
	v, err := Decode([]byte(`{"BotPopulation.speechLanguage":"ru"}`))
	if err != nil || v[key] != "ru" {
		t.Fatal("Russian unavailable", err)
	}
	v[key] = "unknown"
	if v.Invalid() != key {
		t.Fatal("accepted unknown language")
	}
}
