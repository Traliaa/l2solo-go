package bots

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	bc "l2solo/internal/botconfig"
)

func TestL2SoloParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/party.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		IDs  []int64
		Data json.RawMessage
		Want Decision
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil || len(fixtures) != 7 {
		t.Fatal("reference fixtures", err)
	}
	for i, f := range fixtures {
		var cards []Candidate
		for _, id := range f.IDs {
			cards = append(cards, Candidate{ID: id})
		}
		if got := normalize(f.Data, cards); got != f.Want {
			t.Errorf("case %d: %+v want %+v", i, got, f.Want)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Serial test: intercept net/http before it can open a socket.
func TestPartyProvider(t *testing.T) {
	const good = `{"route":"bot","botId":7,"reason":"named","intent":"help","confidence":0.9}`
	for _, tc := range []struct {
		name, content string
		calls         int
		want          Decision
	}{
		{"success", good, 1, Decision{true, "bot", 7, "help", 0.9, "named"}},
		{"timeout", "", 1, none("router_provider_error")},
		{"broken", "{", 1, none("router_provider_error")},
		{"empty", "{}", 1, none("router_provider_error")},
		{"disabled", good, 0, none("disabled")},
		{"population-off", good, 0, none("disabled")},
		{"missing-key", good, 0, none("disabled")},
		{"extra", strings.Replace(good, "{", `{"action":"attack",`, 1), 1, none("router_provider_error")},
		{"no-model", good, 0, none("disabled")},
		{"no-candidates", good, 0, none("no_candidates")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				v, err := bc.Decode([]byte(`{"AI.enabled":"true","BotPopulation.enabled":"true","AI.apiUrl":"http://127.0.0.1:11434/v1/chat/completions","AI.partyRouterModel":"mock-party","AI.timeoutMs":"150","AI.maxTokens":"800","AI.completionLimitParam":"max_tokens"}`))
				if err != nil {
					t.Fatal(err)
				}
				cards := []Candidate{{ID: 7, Name: "Test"}}
				switch tc.name {
				case "disabled":
					v["AI.enabled"] = "false"
				case "population-off":
					v["BotPopulation.enabled"] = "false"
				case "missing-key":
					v["AI.apiUrl"] = bc.Router
				case "no-model":
					v["AI.partyRouterModel"] = ""
				case "no-candidates":
					cards = nil
				}
				calls := 0
				old := http.DefaultTransport
				defer func() { http.DefaultTransport = old }()
				http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
					calls++
					defer func() { _ = r.Body.Close() }()
					var req bc.Request
					if r.Method != "POST" || r.URL.String() != v["AI.apiUrl"] || r.Header.Get("Authorization") != "" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "mock-party" || req.Tokens != 512 || len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, `"id":7`) || !strings.Contains(string(req.Format), "party_chat_route") {
						t.Error("unexpected provider request")
					}
					if tc.name == "timeout" {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					content, _ := json.Marshal(tc.content)
					body := `{"choices":[{"message":{"role":"assistant","content":` + string(content) + `},"finish_reason":"stop"}]}`
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				start := time.Now()
				got := RouteParty(t.Context(), new(bc.Gateway), v, "", "test", cards)
				if got != tc.want || calls != tc.calls {
					t.Fatalf("got %+v calls %d", got, calls)
				}
				if tc.name == "timeout" && time.Since(start) != 150*time.Millisecond {
					t.Fatal("profile timeout ignored")
				}
			})
		})
	}
}
