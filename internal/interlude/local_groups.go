//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"

	pop "l2solo/internal/bots/population"
)

// Only the local world loop accesses these sessions. Discard outbound
// packets immediately; never retain an unbounded client transcript.
type botSink struct{ net.Conn }

func (botSink) Write(b []byte) (int, error) { return len(b), nil }

type localWorld struct {
	sight        localSight
	game         *Game
	parties      []botParty
	owned        []*play
	owners       map[int32]*play
	looters      []*play
	expiredAdena int64
	writeTimeout time.Duration
	writes       pulseWrites
	claims       map[*npc]*botParty
	first        int
	aid          map[*botParty]relief
	exits        map[*botParty]*exitPlan
}

func (g *Game) localGroups(login net.Addr) (func(context.Context) error, error) {
	value := os.Getenv("L2SOLO_LOCAL_BOT_GROUPS")
	if value == "" || value == "0" {
		return nil, nil
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 1 || count > 4 || g.db == nil || g.geo == nil {
		return nil, errors.New("invalid local group configuration")
	}
	for _, endpoint := range []net.Addr{login, g.ln.Addr()} {
		addr, ok := endpoint.(*net.TCPAddr)
		if !ok || !addr.IP.IsLoopback() {
			return nil, errors.New("local groups require loopback listeners")
		}
	}
	w := &localWorld{game: g, parties: make([]botParty, count)}
	return w.run, nil
}

func (w *localWorld) enter(ctx context.Context) error {
	for i := range w.parties {
		p := &w.parties[i]
		p.members = map[int64]*play{}
		p.assembling = make(map[int64]bool)
		for _, role := range []string{"dps", "tank", "healer"} {
			user := fmt.Sprintf("localbot%d%s", i+1, role)
			if err := w.enterMember(ctx, p, user, role); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *localWorld) enterMember(ctx context.Context, p *botParty, user, role string) error {
	g := w.game
	var allowed bool
	err := g.db.QueryRowContext(ctx, `SELECT disabled AND password_hash='fixture' AND inet_server_addr() = '127.0.0.1'::inet AND inet_server_port() <> 5432 FROM public.player_accounts WHERE username=$1`, user).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("local groups require dedicated offline fixtures")
	}
	g.mu.Lock()
	_, ticket := g.pending[user]
	if g.active[user] || ticket {
		g.mu.Unlock()
		return errors.New("local bot account already reserved")
	}
	g.active[user] = true
	g.mu.Unlock()
	s := &play{ctx: ctx, game: g, user: user, stream: &stream{Conn: botSink{}}}
	w.owned = append(w.owned, s)
	if err := s.list(ctx); err != nil {
		return err
	}
	if len(s.chars) != 1 {
		return errors.New("expected one local bot character")
	}
	if err := s.process(ctx, packet{13}.ints(0)); err != nil {
		return err
	}
	if err := s.process(ctx, packet{3}); err != nil {
		return err
	}
	if w.owners == nil {
		w.owners = make(map[int32]*play)
	}
	w.owners[s.actor.id] = s
	id := int64(s.actor.id)
	p.members[id] = s
	p.assembling[id] = true
	p.roster = append(p.roster, pop.PartyCandidate{Hunter: pop.Hunter{ID: id, Role: role, Level: int(s.base().level)}})
	return nil
}

func (w *localWorld) close(ctx context.Context) error {
	var result error
	for _, s := range w.owned {
		s.pending = nil
		s.auto = nil
		// Persist the final pulse position without wall-clock catch-up.
		s.move.path = nil
		s.leave()
		if s.selected != nil {
			result = errors.Join(result, s.savePosition(ctx))
		}
		s.inside = false
		w.game.mu.Lock()
		delete(w.game.active, s.user)
		w.game.mu.Unlock()
	}
	w.owned = nil
	w.owners = nil
	w.looters = nil
	w.parties = nil
	w.writes = pulseWrites{}
	w.sight = localSight{}
	w.claims = nil
	w.first = 0
	w.aid = nil
	return result
}

func (w *localWorld) pulse(now time.Time) error {
	indexed := len(w.game.npcs) > 0
	var observe func(*play, time.Time) error
	if indexed {
		w.sight.begin(w.game)
		observe = w.sight.respond
	}
	for _, s := range w.owned {
		// A completed Restart returns to the character list. Re-enter only
		// the reserved single-character slot, never a replacement object.
		if !s.inside && s.selected == nil && len(s.chars) == 1 {
			id := int64(s.chars[0].ObjectID)
			owned := false
			for i := range w.parties {
				if w.parties[i].members[id] == s {
					w.parties[i].assembling[id] = true
					owned = true
					break
				}
			}
			if !owned {
				return errors.New("local bot identity changed")
			}
			if err := s.process(s.ctx, packet{13}.ints(0)); err != nil {
				return err
			}
			if err := s.process(s.ctx, packet{3}); err != nil {
				return err
			}
		}
		if !s.inside || s.actor == nil {
			return errors.New("local session left world")
		}
		s.advance(now)
		if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
			s.nextSegment(now)
		}
		if indexed {
			w.sight.attach(s)
		}
	}
	if len(w.owned) == 0 {
		return nil
	}
	if indexed {
		w.sight.prepare(now)
	}
	ctx := w.owned[0].ctx
	w.writes.at = now
	defer func() {
		for _, s := range w.owned {
			s.writes = nil
		}
		w.writes.finishPickups(w.game, nil)
		w.writes.segment = nil
		w.exits = nil
	}()
	for _, s := range w.owned {
		s.writes = &w.writes
		if err := s.tickWithNPCs(now, observe); err != nil {
			return w.writes.settleKills(err)
		}
	}
	// Keep lethal hits out of target selection until commit. Their
	// loot becomes visible at the next decision, never before settlement.
	clear(w.sight.settling)
	if len(w.writes.kills) > 0 {
		if w.sight.settling == nil {
			w.sight.settling = make(map[*npc]bool)
		}
		for _, k := range w.writes.kills {
			w.sight.settling[k.target] = true
		}
	}
	if indexed {
		w.sight.refreshMoves(w.owned)
		w.sight.snapshot(now)
	}
	// Reserve ongoing fights first, including parties currently casting.
	// The next unserved party gets first choice after a successful pull.
	if w.claims == nil {
		w.claims = make(map[*npc]*botParty)
	}
	clear(w.claims)
	for i := range w.parties {
		p := &w.parties[i]
		if n := p.focus; n != nil {
			// A previous claim must not prevent the new victim's tank from responding.
			enemy := w.sight.states[n].enemy
			if n.health(now, 0) <= 0 || enemy != nil && p.members[int64(enemy.id)] == nil {
				p.focus = nil
				continue
			}
			w.claims[n] = p
		}
	}
	w.indexDrops(now)
	w.reserveCamps(now)
	w.assignRelief()
	start := w.first
	for offset := range w.parties {
		i := (start + offset) % len(w.parties)
		p := &w.parties[i]
		prev := p.focus
		if err := w.decideParty(p, now); err != nil {
			w.writes.clearPotions()
			return w.writes.settleKills(err)
		}
		if p.focus != prev && p.focus != nil {
			w.claims[p.focus] = p
			w.first = (i + 1) % len(w.parties)
		}
	}
	return w.writes.flush(ctx, w.game, w.writeTimeout)
}

func (w *localWorld) run(ctx context.Context) (err error) {
	defer func() {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			err = nil
		}
		err = errors.Join(err, w.close(ctx))
	}()
	if err = w.enter(ctx); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			if ctx.Err() != nil {
				return nil
			}
			if err = w.pulse(now); err != nil {
				return err
			}
		}
	}
}
