// Package bots proposes decisions without modifying the world.
// Adapted from pmbstyle/L2Solo a09aef1 PartyLLMRouter.js (Apache-2.0).
// Go version handles party routing only, with a typed candidate list.
package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	bc "l2solo/internal/botconfig"
)

type Decision struct {
	OK         bool
	Route      string
	BotID      int64
	Intent     string
	Confidence float64
	Reason     string
}

type Candidate struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Companion bool   `json:"companion"`
}

var ambiguous = regexp.MustCompile(`(?i)\b(?:ambiguous|ambiguity|clarif(?:y|ication)|specify|which (?:bot|party member|clan member)|addressee)\b`)
var unambiguous = regexp.MustCompile(`(?i)\bnot ambiguous\b`)

func none(reason string) Decision { return Decision{Route: "none", Reason: reason} }

func clipped(s string, n int) string {
	r := []rune(s)
	return string(r[:min(len(r), n)])
}

func normalize(data []byte, candidates []Candidate) Decision {
	var d struct {
		Route      string
		BotID      json.RawMessage
		Intent     string
		Confidence *float64
		Reason     string
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&d) != nil || d.Confidence == nil || d.Route == "" || len(d.BotID) == 0 {
		return none("router_provider_error")
	}
	var requested *int64
	if json.Unmarshal(d.BotID, &requested) != nil {
		return none("router_provider_error")
	}
	switch d.Route {
	case "party", "bot", "clarify", "none":
	default:
		d.Route = "none"
	}
	reason := clipped(d.Reason, 240)
	if reason == "" {
		reason = "router_decision"
	}
	if d.Route == "none" && !unambiguous.MatchString(reason) && ambiguous.MatchString(reason) {
		d.Route = "clarify"
	}
	var id int64
	if d.Route == "bot" {
		if requested == nil || *requested <= 0 || !slices.ContainsFunc(candidates, func(c Candidate) bool { return c.ID == *requested }) {
			return Decision{Route: "clarify", Intent: "unknown", Reason: "invalid_bot_id"}
		}
		id = *requested
	}
	if d.Intent == "" {
		d.Intent = "conversation"
	}
	return Decision{true, d.Route, id, clipped(d.Intent, 80), max(0, min(1, *d.Confidence)), reason}
}

const format = `{"type":"json_schema","json_schema":{"name":"party_chat_route","schema":{
"type":"object","additionalProperties":false,
"required":["route","botId","intent","confidence","reason"],
"properties":{"route":{"enum":["bot","party","clarify","none"],"type":"string"},
"botId":{"type":["integer","null"]},"intent":{"type":"string"},
"confidence":{"type":"number","minimum":0,"maximum":1},"reason":{"type":"string"}}}}}`

// RouteParty is for a worker with an immutable profile and a fresh party
// snapshot. The caller owns the shared gateway and must recheck membership
// before delivery. This function does not run in the simulation loop.
func RouteParty(ctx context.Context, g *bc.Gateway, v bc.Values, key, text string, candidates []Candidate) Decision {
	if !v.On("AI.enabled") || !v.On("BotPopulation.enabled") || strings.TrimSpace(v["AI.partyRouterModel"]) == "" {
		return none("disabled")
	}
	if v["AI.apiUrl"] == bc.Router && strings.TrimSpace(key) == "" {
		return none("disabled")
	}
	if len(candidates) == 0 {
		return none("no_candidates")
	}
	cards := slices.Clone(candidates)
	for i := range cards {
		c := &cards[i]
		c.Name = clipped(c.Name, 48)
		c.Role = clipped(c.Role, 24)
		if c.Role == "" {
			c.Role = "dps"
		}
	}
	payload, err := json.Marshal(map[string]any{"channel": "party_chat", "message": clipped(text, 500), "candidates": cards})
	if err != nil {
		return none("router_provider_error")
	}
	resp, err := g.Chat(ctx, v, key, bc.Request{Model: "party", Tokens: 512, Format: json.RawMessage(format), Messages: []bc.Message{
		{Role: "system", Content: "Route party chat to one listed bot by ID, party for everyone, clarify for an ambiguous recipient, or none if no answer is needed. Return only JSON."},
		{Role: "user", Content: string(payload)},
	}})
	if err != nil {
		return none("router_provider_error")
	}
	return normalize([]byte(resp.Choices[0].Message.Content), cards)
}
