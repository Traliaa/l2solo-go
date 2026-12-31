package interlude

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"time"
)

// SetSessionControl is called once before Host, with the shared login pool.
func (g *Game) SetSessionControl(db *sql.DB) { g.controls = db }

type worldConnection struct {
	conn   net.Conn
	done   chan struct{}
	failed bool // owned by handle until done closes
}

func (g *Game) releaseClient(user string, c *worldConnection) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.active, user)
	delete(g.connections, c)
	close(c.done)
}

// Issue, redeem and this snapshot share one boundary. Later logins are allowed.
// Closing the socket wakes reads without cancelling in-flight persistence.
func (g *Game) disconnectClients() []*worldConnection {
	g.mu.Lock()
	clear(g.pending)
	clients := make([]*worldConnection, 0, len(g.connections))
	for c := range g.connections {
		clients = append(clients, c)
	}
	g.mu.Unlock()
	for _, c := range clients {
		_ = c.conn.Close()
	}
	return clients
}

func savedClients(ctx context.Context, clients []*worldConnection) bool {
	ok := true
	for _, c := range clients {
		select {
		case <-c.done:
			ok = ok && !c.failed
		case <-ctx.Done():
			return false
		}
	}
	return ok
}

type sessionCommand struct {
	paused          bool
	action, request string
}

func (g *Game) nextSessionCommand(ctx context.Context) (sessionCommand, error) {
	q, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var c sessionCommand
	var status, action string
	err := g.controls.QueryRowContext(q, `SELECT paused,CASE WHEN requested_at>now()-interval '15 seconds' THEN status ELSE 'expired' END,request,action FROM public.world_session_control WHERE server_id=$1`, g.server.ID).Scan(&c.paused, &status, &c.request, &action)
	if err == sql.ErrNoRows {
		return sessionCommand{}, nil
	}
	if err != nil || status != "queued" {
		return c, err
	}
	// A command cannot follow a stop/start, or be replayed after an uncertain commit.
	claim := q
	if action == "resume" {
		// 081 may initialize the configured service roster inside this update.
		var end context.CancelFunc
		claim, end = context.WithTimeout(ctx, 10*time.Second)
		defer end()
	}
	err = g.controls.QueryRowContext(claim, `UPDATE public.world_session_control c SET
 status=CASE WHEN c.action='resume' AND NOT $3::boolean THEN 'unavailable' ELSE 'saving' END,
 paused=(c.action='logout' OR NOT $3::boolean)
 FROM (SELECT id,command_revision FROM public.game_servers
  WHERE id=$1 AND wanted AND runtime_state='online' AND chronicle='interlude'
  AND reported_at>now()-interval '15 seconds' FOR SHARE NOWAIT) g
 WHERE c.server_id=$1 AND c.request=$2 AND c.status='queued'
 AND c.requested_at>now()-interval '15 seconds' AND g.id=c.server_id
 AND g.command_revision=c.revision RETURNING c.paused,c.action,c.status`, g.server.ID, c.request, g.populationEnabled()).Scan(&c.paused, &c.action, &status)
	if err == sql.ErrNoRows {
		return c, nil
	}
	if err == nil && status != "saving" {
		slog.Warn("world session command refused", "world", g.server.ID, "action", c.action, "reason", status)
		c.action = ""
	}
	return c, err
}

// A single owner serializes stops and restarts. Additional populations must
// run under the same child context and join before the runner returns.
type populationControl struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *populationControl) stop() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	<-p.done
	p.cancel = nil
}

func (p *populationControl) reconcile(ctx context.Context, paused, enabled bool, run func(context.Context)) {
	if paused || !enabled {
		p.stop()
		return
	}
	if p.cancel != nil || ctx.Err() != nil {
		return
	}
	child, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	done := make(chan struct{})
	p.done = done
	go func() { defer close(done); run(child) }()
}

// The optional QA pilot shares runTrio and its cancellation barrier, but
// has an independent opt-in.
func (g *Game) populationEnabled() bool {
	return g.trioEnabled() || g.qaEnabled()
}

func (g *Game) manageSessions(ctx context.Context) {
	if g.controls == nil {
		g.runTrio(ctx)
		return
	}
	var population populationControl
	defer population.stop()
	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	failed := false
	for ctx.Err() == nil {
		c, err := g.nextSessionCommand(ctx)
		if err != nil {
			if !failed && ctx.Err() == nil {
				slog.Warn("world session control unavailable", "world", g.server.ID)
			}
			failed = true
		} else {
			failed = false
			var clients []*worldConnection
			if c.action == "logout" {
				clients = g.disconnectClients()
			}
			population.reconcile(ctx, c.paused, g.populationEnabled(), g.runTrio)
			if c.action != "" {
				status := "done"
				wait, cancel := context.WithTimeout(ctx, 45*time.Second)
				botError := c.action == "logout" && g.botSaveFailed.Swap(false)
				if !savedClients(wait, clients) || botError {
					status = "failed"
				}
				cancel()
				q, end := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
				result, e := g.controls.ExecContext(q, `UPDATE public.world_session_control SET status=$1,disconnected=$2 WHERE server_id=$3 AND request=$4 AND status='saving'
 AND revision=(SELECT command_revision FROM public.game_servers WHERE id=$3)`, status, len(clients), g.server.ID, c.request)
				end()
				if e != nil {
					status = "unknown"
				} else if n, e := result.RowsAffected(); e != nil || n != 1 {
					status = "unknown"
				}
				slog.Info("world sessions", "world", g.server.ID, "action", c.action, "result", status, "clients", len(clients))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}
