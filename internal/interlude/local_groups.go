//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	pop "l2solo/internal/bots/population"
)

// Only the local world loop accesses these sessions. Discard outbound
// packets immediately; never retain an unbounded client transcript.
type botSink struct{ net.Conn }

func (botSink) Write(b []byte) (int, error) { return len(b), nil }

type localWorld struct {
	behavior     *managedBehavior
	population   *localPopulation
	partner      localPartner
	squad        map[*play]*localPartner
	solo         bool
	sight        localSight
	game         *Game
	parties      []botParty
	owned        []*play
	owners       map[int32]*play
	looters      []*play
	expiredAdena int64
	liveDB       bool
	potionUses   int64
	supply       huntSupply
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
	managed := value == "managed"
	if managed {
		// Fixture accounts, memory and the local loot journal belong to world 1.
		if g.server.ID != 1 {
			return nil, nil
		}
		value = "1"
	}
	pool := strings.HasPrefix(value, "population:")
	value = strings.TrimPrefix(value, "population:")
	if pool && (value == "solo" || value == "party") {
		return nil, errors.New("expected population group count")
	}
	solo, team := value == "solo", value == "party"
	if solo || team {
		value = "1"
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
	if managed {
		return g.runManagedBots, nil
	}
	w := &localWorld{game: g, solo: solo, parties: make([]botParty, count)}
	if pool {
		w.population = &localPopulation{}
	}
	if team || pool {
		w.squad = make(map[*play]*localPartner)
	}
	return w.run, nil
}

func (g *Game) prepareLocalLoot(ctx context.Context) error { return recoverLoot(ctx, g) }

func (w *localWorld) enter(ctx context.Context) error {
	// Recover before any session reads a bag, including offline reserves.
	if err := recoverLoot(ctx, w.game); err != nil {
		return err
	}
	if err := w.game.restoreVisible(ctx); err != nil {
		return err
	}
	return w.joinBots(ctx, false)
}

func (w *localWorld) joinBots(ctx context.Context, allowVacancies bool) error {
	w.liveDB = os.Getenv("L2SOLO_LOCAL_BOT_HA") == "1"
	if w.population != nil {
		if err := w.population.refresh(ctx, w.game, w.owners); err != nil {
			return err
		}
		w.filterReserve(time.Now())
	}
	for i := range w.parties {
		p := &w.parties[i]
		p.members = map[int64]*play{}
		if w.behavior != nil {
			p.incomeBias = w.behavior.bias
		}
		p.assembling = make(map[int64]bool)
		if w.population != nil {
			if err := w.fillParty(ctx, p, time.Now()); err != nil {
				return err
			}
			if !allowVacancies && len(p.roster) != 3 {
				return errors.New("not enough compatible local bot profiles")
			}
			continue
		}
		roles := []string{"dps", "tank", "healer"}
		if w.solo {
			w.writes.solo = &soloControl{chat: w.partner.chat}
			roles = roles[:1]
		}
		for _, role := range roles {
			user := fmt.Sprintf("localbot%d%s", i+1, role)
			if err := w.enterMember(ctx, p, user, role); err != nil {
				return err
			}
		}
	}
	if w.squad != nil {
		w.writes.solo = &soloControl{partyLoot: w.queuePartyLoot, chat: func(s *play, b packet) error { return w.squad[s].chat(s, b) }}
		for i := range w.parties {
			if allowVacancies && len(w.parties[i].roster) == 0 {
				continue
			}
			if err := w.formSquad(&w.parties[i], time.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}
func (w *localWorld) socialFor(s *play) *localPartner {
	if w.solo {
		return &w.partner
	}
	return w.squad[s]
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
	s := &play{ctx: ctx, game: g, user: user, localMapBot: true, stream: &stream{Conn: botSink{}}}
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
	if !s.inside || s.actor == nil {
		return errors.New("bot did not enter world")
	}
	if w.squad != nil {
		w.squad[s] = &localPartner{behavior: w.behavior}
	}
	if partner := w.socialFor(s); partner != nil {
		if err := partner.load(ctx, s); err != nil {
			return err
		}
		s.publishPeer()
	}
	if w.owners == nil {
		w.owners = make(map[int32]*play)
	}
	w.owners[s.actor.id] = s
	id := int64(s.actor.id)
	p.members[id] = s
	p.assembling[id] = true
	p.roster = append(p.roster, pop.PartyCandidate{Hunter: pop.Hunter{ID: id, Role: role, ClassID: int(s.selected.ClassID), Level: int(s.base().level)}})
	return nil
}

func (w *localWorld) closeMember(ctx context.Context, s *play, now time.Time) error {
	var result error
	s.pending = nil
	s.auto = nil
	// Persist the final pulse position without wall-clock catch-up.
	s.move.path = nil
	actor := s.actor
	s.leave()
	if partner := w.socialFor(s); partner != nil && partner.box != nil {
		if actor != nil {
			actor.events.Store(nil)
		}
		partner.drain(now)
		result = errors.Join(result, partner.save(context.WithoutCancel(ctx), w.game))
	}
	if s.selected != nil {
		result = errors.Join(result, s.savePosition(ctx))
	}
	s.inside = false
	w.game.mu.Lock()
	delete(w.game.active, s.user)
	w.game.mu.Unlock()
	return result
}
func (w *localWorld) close(ctx context.Context) error {
	var result error
	for _, s := range w.owned {
		result = errors.Join(result, w.closeMember(ctx, s, time.Now()))
	}
	w.partner = localPartner{}
	clear(w.squad)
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
	if len(w.owned) == 0 {
		return nil
	}
	return w.pulseWithContext(w.owned[0].ctx, now)
}
func (w *localWorld) pulseWithContext(ctx context.Context, now time.Time) error {
	if w.population != nil {
		if err := w.replaceMembers(ctx, now); err != nil {
			return err
		}
	}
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
	if w.squad != nil {
		if err := w.converse(now); err != nil {
			return err
		}
		if err := w.maintainSquad(now); err != nil {
			return err
		}
	}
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
		if w.squad != nil {
			w.writes.solo.target = s.visible[s.target]
		}
		if w.solo {
			if s.actor.events.Load() == nil {
				s.actor.events.Store(w.partner.box)
			}
			if err := w.partner.prepare(s, now); err != nil {
				return err
			}
		}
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
			if n.health(now, 0) <= 0 || enemy != nil && !p.ally(enemy) {
				p.focus = nil
				continue
			}
			w.claims[n] = p
		}
	}
	w.indexDrops(now)
	w.reserveCamps(now)
	if w.population == nil {
		w.assignRelief()
	}
	start := w.first
	for offset := range w.parties {
		i := (start + offset) % len(w.parties)
		p := &w.parties[i]
		if w.population != nil && len(p.roster) != 3 {
			continue
		}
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
	var lessons []int32
	if w.behavior != nil && w.behavior.learn {
		for _, k := range w.writes.kills {
			if ordinaryHuntMob(k.target) {
				for _, m := range k.shares {
					if (m.xp > 0 || m.sp > 0) && w.owners[m.a.id] != nil {
						lessons = append(lessons, m.a.id)
					}
				}
			}
		}
	}
	debits := len(w.writes.potions)
	if err := w.writes.flushMode(ctx, w.game, w.writeTimeout, w.liveDB); err != nil {
		return err
	}
	for _, id := range lessons {
		w.behavior.kills[id]++
	}
	// Publish settled targets. Squad casters also need peer snapshots for spells.
	if w.writes.solo != nil {
		for _, s := range w.owned {
			if !s.inside || s.actor == nil {
				continue
			}
			partner := w.socialFor(s)
			partner.drain(now)
			if err := partner.save(ctx, w.game); err != nil {
				return err
			}
			// Snapshot excludes dead or still settling targets.
			w.writes.solo.target = w.sight.states[s.visible[s.target]].n
			if w.squad != nil {
				if err := s.syncPeers(); err != nil {
					return err
				}
			} else {
				s.publishPeer()
			}
		}
	}
	w.potionUses += int64(debits)
	return w.resupply(ctx)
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
	stopSweep := startLootSweeper(ctx, w.game.db, time.Minute)
	defer stopSweep()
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
			if err = w.pulseWithContext(ctx, now); err != nil {
				return err
			}
		}
	}
}

type pendingPickup struct {
	recipients []*play
	roster     *partyRoster
	shares     map[*play]int32
	s          *play
	drop       *pile
}
