package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type result struct {
	HTTP  int    `json:"http_status"`
	State string `json:"state"`
}

type target struct {
	name, description, url string
	game                   bool
}

var checks = []target{
	{"l2_game_status", "Check the L2Solo login service, database ping and configured game listener. Does not report player counts.", "https://l2.etk3.xyz/status", true},
	{"l2_panel_health", "Check whether the L2Solo web panel is alive.", "https://l2-admin.etk3.xyz/healthz", false},
	{"l2_panel_ready", "Check L2Solo panel readiness including its database query.", "https://l2-admin.etk3.xyz/readyz", false},
}

func probe(ctx context.Context, c *http.Client, t target) (result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.url, nil)
	if err != nil {
		return result{}, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return result{}, fmt.Errorf("L2Solo HTTPS: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	r := result{resp.StatusCode, "unavailable"}
	if !t.game {
		if resp.StatusCode == 204 {
			r.State = "ok"
		}
		return r, nil
	}
	if resp.StatusCode != 200 {
		return r, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 513))
	if err != nil {
		return result{}, err
	}
	const prefix = "Solo · Interlude\nLogin Server · TCP 2106\nGame Server · "
	switch string(body) {
	case prefix + "ONLINE · character preview\n":
		r.State = "online"
	case prefix + "OFFLINE\n":
		r.State = "offline"
	default:
		return result{}, errors.New("unexpected L2Solo status format")
	}
	return r, nil
}

func client() *http.Client {
	return &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func server() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "l2solo", Version: "0.1.0"}, nil)
	c := client()
	for _, t := range checks {
		mcp.AddTool(s, &mcp.Tool{Name: t.name, Description: t.description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, result, error) {
			r, err := probe(ctx, c, t)
			return nil, r, err
		})
	}
	return s
}

func main() {
	if err := server().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
