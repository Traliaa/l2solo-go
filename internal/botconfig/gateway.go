// Adapted from L2Solo OpenRouterGateway.js. The Go adapter accepts only
// text messages and JSON schemas. No provider headers or tool calls pass through.
package botconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/time/rate"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Request struct {
	Model      string          `json:"model"`
	Messages   []Message       `json:"messages"`
	Format     json.RawMessage `json:"response_format,omitempty"`
	Tokens     int             `json:"max_tokens,omitempty"`
	Completion int             `json:"max_completion_tokens,omitempty"`
	Stream     bool            `json:"stream,omitempty"`
}
type Response struct {
	Choices []struct {
		Message Message `json:"message"`
		Finish  string  `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		Prompt     int `json:"prompt_tokens"`
		Completion int `json:"completion_tokens"`
		Total      int `json:"total_tokens"`
	} `json:"usage"`
}
type Gateway struct {
	mu               sync.Mutex
	active, failures int
	until            time.Time
	limit            *rate.Limiter
}

func (g *Gateway) begin(v Values) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	rpm := rate.Limit(v.Int("requestsPerMinute")) / 60
	if g.limit == nil {
		g.limit = rate.NewLimiter(rpm, min(v.Int("requestsPerMinute"), 10))
	} else if g.limit.Limit() != rpm {
		g.limit.SetLimit(rpm)
		g.limit.SetBurst(min(v.Int("requestsPerMinute"), 10))
	}
	if time.Now().Before(g.until) || g.active >= v.Int("maxConcurrentRequests") || !g.limit.Allow() {
		return false
	}
	g.active++
	return true
}
func (g *Gateway) end(failed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active--
	if failed {
		g.failures++
		if g.failures >= 3 {
			g.until = time.Now().Add(30 * time.Second)
			g.failures = 0
		}
	} else {
		g.failures = 0
	}
}

var ErrBusy = errors.New("busy")
var ErrProvider = errors.New("provider")
var ErrInvalid = errors.New("request")

func (v Values) Body(r Request) ([]byte, error) {
	if r.Stream || len(r.Messages) == 0 || len(r.Messages) > 128 {
		return nil, ErrInvalid
	}
	for _, m := range r.Messages {
		if m.Role != "system" && m.Role != "user" && m.Role != "assistant" {
			return nil, ErrInvalid
		}
	}
	model := v["AI.model"]
	if r.Model == "npc" {
		if v["AI.npcModel"] != "" {
			model = v["AI.npcModel"]
		}
	} else if (r.Model == "party" || r.Model != "dialogue" && r.Model == v["AI.partyRouterModel"]) && v["AI.partyRouterModel"] != "" {
		model = v["AI.partyRouterModel"]
	}
	n := v.Int("maxTokens")
	for _, m := range []int{r.Tokens, r.Completion} {
		if m > 0 {
			n = min(n, m)
		}
	}
	b := map[string]any{"model": model, "messages": r.Messages, v["AI.completionLimitParam"]: n, "stream": false}
	if v["AI.temperature"] != "" {
		b["temperature"] = v.num("AI.temperature")
	}
	effort := v["AI.reasoningEffort"]
	if v["AI.apiUrl"] == Router {
		opts := map[string]any{"allow_fallbacks": v.On("AI.allowFallbacks"), "require_parameters": v.On("AI.requireParameters")}
		if s := v["AI.providerSort"]; s != "" {
			opts["sort"] = s
		}
		if s := v["AI.providerOrder"]; s != "" {
			opts["order"] = strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == ' ' })
		}
		b["provider"] = opts
		b["usage"] = map[string]bool{"include": true}
		if effort != "off" {
			b["reasoning"] = map[string]any{"effort": effort, "exclude": true}
		}
	} else {
		if effort == "off" {
			effort = "none"
		}
		b["reasoning_effort"] = effort
	}
	if len(r.Format) > 0 {
		var form struct {
			Type   string         `json:"type"`
			Schema map[string]any `json:"json_schema"`
		}
		if json.Unmarshal(r.Format, &form) != nil || form.Type != "json_schema" && form.Type != "json_object" {
			return nil, ErrInvalid
		}
		if form.Type == "json_schema" {
			if form.Schema["schema"] == nil {
				return nil, ErrInvalid
			}
			form.Schema["strict"] = v.On("AI.strictSchema")
			b["response_format"] = form
		} else {
			b["response_format"] = map[string]string{"type": "json_object"}
		}
	}
	return json.Marshal(b)
}
func (g *Gateway) Chat(ctx context.Context, v Values, key string, r Request) (resp Response, err error) {
	if v.Invalid() != "" {
		return resp, ErrInvalid
	}
	body, err := v.Body(r)
	if err != nil {
		return resp, err
	}
	if !g.begin(v) {
		return resp, ErrBusy
	}
	defer func() { g.end(err != nil && ctx.Err() == nil) }()
	timed, cancel := context.WithTimeout(ctx, time.Duration(v.Int("timeoutMs"))*time.Millisecond)
	defer cancel()
	req, e := http.NewRequestWithContext(timed, http.MethodPost, v["AI.apiUrl"], bytes.NewReader(body))
	if e != nil {
		return resp, ErrInvalid
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return resp, ErrProvider
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 {
		return resp, ErrProvider
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if e != nil || json.Unmarshal(data, &resp) != nil || len(resp.Choices) != 1 {
		return Response{}, ErrProvider
	}
	c := resp.Choices[0]
	if c.Message.Role != "assistant" || strings.TrimSpace(c.Message.Content) == "" || c.Finish == "length" || len(r.Format) > 0 && !json.Valid([]byte(c.Message.Content)) {
		return Response{}, ErrProvider
	}
	return resp, nil
}
