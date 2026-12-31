package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func (g *Game) qaEnabled() bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_WORLD_ONE_QA") == "1"
}

// A missing relation on the pre-082 release is distinct from a failed read.
// Use the lock-owning connection so a lost backend stops the pilot.
func qaControl(ctx context.Context, c *sql.Conn) error {
	q, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var installed, paused bool
	if err := c.QueryRowContext(q, "SELECT to_regclass('public.world_session_control') IS NOT NULL").Scan(&installed); err != nil {
		return err
	}
	if installed {
		err := c.QueryRowContext(q, "SELECT paused FROM public.world_session_control WHERE server_id=1").Scan(&paused)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if paused {
			return errors.New("world 1 paused")
		}
	}
	return nil
}

type qaActor struct {
	hunt       qaHunt
	diagnostic []any
	gaps       qaGaps
	path       qaPath
	id         trioID
	session    worldTrio
	party      huntingParty
	watch      qaWatch
	current    qaProgress
	pos        point
	npc        int32
}

func (g *Game) qaRoster(ctx context.Context, c *sql.Conn) (actors []*qaActor, err error) {
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := c.QueryContext(q, "SELECT slot,username,actor,name,starter,class_id,xp FROM public.world_one_qa_ready ORDER BY slot")
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			actors = nil
			err = errors.Join(err, closeErr)
		}
	}()
	actors = make([]*qaActor, 0, len(qaPaths))
	for rows.Next() {
		var slot int
		var starter int32
		a := &qaActor{}
		if err := rows.Scan(&slot, &a.id.user, &a.id.id, &a.id.name, &starter, &a.id.class, &a.current.xp); err != nil {
			return nil, err
		}
		if slot != len(actors)+1 || slot > len(qaPaths) {
			return nil, fmt.Errorf("missing or unexpected QA slot %d", len(actors)+1)
		}
		r := qaPaths[slot-1]
		if a.id.user != r.login || a.id.id <= 0 || a.id.name != r.name || starter != r.starter {
			return nil, fmt.Errorf("invalid QA identity for %s", r.name)
		}
		a.path = r
		a.current.class = a.id.class
		actors = append(actors, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(actors) != len(qaPaths) {
		return nil, fmt.Errorf("missing QA character %s", qaPaths[len(actors)].name)
	}
	return actors, nil
}

// A killing blow can commit after updateLife in the same tick. Observe
// the published award without applying it to the session a second time.
func (s *play) qaLevelXP() (int32, int64) {
	xp := s.selected.Xp
	if s.actor != nil && s.actor.id == s.selected.ObjectID && s.actor.owner == s.user {
		if award := s.actor.progress.Load(); award != nil {
			xp = max(xp, award.Xp)
		}
	}
	return s.game.classes[s.selected.ClassID].atXP(xp).level, xp
}

func (a *qaActor) snapshot() {
	s := a.session.members[0]
	if s.selected == nil {
		return
	}
	a.pos = position(s.selected)
	level, xp := s.qaLevelXP()
	p := qaProgress{class: s.selected.ClassID, level: level, xp: xp}
	if p.class == a.path.starter && p.level >= 19 {
		p.quest = a.path.quest
	}
	if p.class == 56 && p.level >= 35 {
		for i, id := range [...]int32{216, 221, 231} {
			if p.level < int32(35+2*i) {
				break
			}
			if s.count(warsmithPath.proofs[i]) == 0 {
				p.quest = id
				break
			}
		}
	} else if p.class == a.path.first && p.level >= 35 {
		for _, route := range pr.Routes(int(p.class)) {
			if route.Class != int(a.path.second) {
				continue
			}
			for i, id := range route.Quests {
				if p.level < int32(35+2*i) {
					break
				}
				if s.count(int32(route.Proofs()[i])) == 0 {
					p.quest = int32(id)
					break
				}
			}
		}
	}
	target := a.party.focus
	if trip := a.party.trip; trip != nil {
		target = trip.target
	}
	if target != nil && target.data != nil {
		a.npc = target.data.ID
	}
	if p.quest > 0 && int(p.quest) < len(s.journal) {
		p.stage = s.journal[p.quest]
		if p.quest == 402 && s.knight != nil {
			p.goal = qaObjective(p.quest, p.stage, func(id int32) int32 { return int32(s.knight.saved.Count(id)) })
		} else if p.quest == 229 && p.stage == 6 {
			// The Witchcraft sword can already be in the right hand.
			p.goal = qaObjective(p.quest, p.stage, func(id int32) int32 {
				if id == 3029 && s.dutyHand() == id {
					return 1
				}
				return s.count(id)
			})
		} else if p.quest != 402 {
			p.goal = qaObjective(p.quest, p.stage, s.count)
			if p.quest == a.path.quest && p.class == a.path.starter {
				items := elvenItems[p.quest]
				p.goal.proof = len(items) > 0 && s.count(items[len(items)-1]) > 0
			}
		}
	}
	a.current = p
}

func (a *qaActor) record(reason string, stop bool, err error, missing ...qaCommand) {
	p := a.current
	key := p.key(a.id.id, reason)
	args := []any{"actor", a.id.id, "name", a.path.name, "starter", a.path.starter, "reason", reason, "level", p.level, "xp", p.xp, "class", p.class, "quest", p.quest, "stage", p.stage, "target_item", p.goal.target, "completed", p.goal.completed, "accepted", p.goal.accepted, "proof", p.goal.proof, "collected", p.goal.collected, "last_npc", a.npc, "x", a.pos.x, "y", a.pos.y, "z", a.pos.z, "attempt", a.watch.attempts, "limit", qaLimit, "stop", stop}
	if len(missing) > 0 {
		c := missing[0]
		key = fmt.Sprintf("%s/%d/%d/%x", key, c.npc, c.ordinal, c.fingerprint)
		args = append(args, "npc", c.npc, "command", c.kind, "index", c.ordinal, "command_id", fmt.Sprintf("%x", c.fingerprint), "misses", a.watch.misses[c])
	}
	if err != nil {
		args = append(args, "error", err)
	}
	args = append(args, "key", key)
	args = append(args, a.diagnostic...)
	a.diagnostic = nil
	if reason == "progress" || reason == "complete" || reason == "shutdown" {
		slog.Info("qa_pilot", args...)
	} else {
		slog.Warn("qa_pilot", args...)
	}
}

func (a *qaActor) close() {
	if len(a.session.members) == 0 {
		return
	}
	if err := a.session.close(); err != nil {
		a.record("save_failed", true, err)
	}
}

func (g *Game) runQA(ctx context.Context) {
	if err := g.qaLoop(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("qa_pilot", "key", "w1/qa/control", "reason", err, "stop", true)
	}
}

func (g *Game) qaLoop(ctx context.Context) error {
	if g.db == nil || g.geo == nil {
		return errors.New("QA requires database and geodata")
	}
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := g.db.Conn(q)
	if err != nil {
		return err
	}
	defer func() { _ = c.Raw(func(any) error { return driver.ErrBadConn }); _ = c.Close() }()
	var ok bool
	if err = c.QueryRowContext(q, "SELECT current_schema()='public' AND NOT pg_is_in_recovery() AND pg_try_advisory_lock(127837,1)").Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("QA requires exclusive ownership in public")
	}
	cancel()
	if err = qaControl(ctx, c); err != nil {
		return err
	}
	actors, err := g.qaRoster(ctx, c)
	if err != nil {
		return err
	}
	campus := courseMap{qaEquipment: true, racial: true, knight: true, populationSecond: true}
	probe, done := context.WithTimeout(ctx, 2*time.Second)
	err = c.QueryRowContext(probe, "SELECT to_regclass('public.bot_errands') IS NOT NULL").Scan(&campus.errands)
	done()
	if err != nil {
		return err
	}
	campus.index(g)
	for _, a := range actors {
		if err := a.prepare(g, &campus); err != nil {
			a.record("route_unavailable", true, err)
			continue
		}
		if a.current.level >= 50 {
			reason, _ := a.watch.observe(time.Now(), a.path, a.current)
			a.record(reason, true, nil)
			continue
		}
		if err = qaControl(ctx, c); err != nil {
			return err
		}
		a.session = worldTrio{g: g, qa: true, campus: campus}
		defer func() {
			if len(a.session.members) > 0 {
				a.record("shutdown", true, nil)
				a.close()
			}
		}()
		if err = a.session.open(ctx, []trioID{a.id}); err != nil {
			a.record("admission_failed", true, err)
			a.close()
			continue
		}
		a.party.members = a.session.members
		a.party.campus = &campus
		a.party.qaAnchor(a.session.members[0])
		a.session.members[0].qaResumeIvory()
		a.snapshot()
		reason, stop := a.watch.observe(time.Now(), a.path, a.current)
		a.record(reason, stop, nil)
		if stop {
			a.close()
		}
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	var poll time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-tick.C:
			if !now.Before(poll) {
				if err = qaControl(ctx, c); err != nil {
					return err
				}
				current, readErr := g.qaRoster(ctx, c)
				if readErr != nil {
					return readErr
				}
				for i, live := range current {
					if live.id.id != actors[i].id.id {
						return fmt.Errorf("changed QA binding for %s", live.path.name)
					}
					if !live.path.accepts(live.id.class) && len(actors[i].session.members) > 0 {
						actors[i].record("unexpected_class", true, fmt.Errorf("stored class %d", live.id.class))
						actors[i].close()
					}
				}
				poll = now.Add(2 * time.Second)
			}
			active := false
			for _, a := range actors {
				if len(a.session.members) == 0 {
					continue
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				cursor, previous := a.party.response.cursor, a.party.trip
				err = a.party.pulse(now)
				// An interrupted quest reload may expose a partial snapshot. Keep the
				// last confirmed journal entry until admission reloads committed data.
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil {
					a.diagnostic = a.huntDetails(now)
					a.record("command_failed", true, err)
					a.close()
					continue
				}
				a.snapshot()
				a.observeHunt(now, cursor, previous)
				if gap := a.gaps.required(a.path, a.current); gap != nil {
					a.record("route_unavailable", true, gap)
					a.close()
					continue
				}
				reason, stop := a.watch.observe(now, a.path, a.current)
				s := a.session.members[0]
				if c := s.qaMiss; c != nil {
					s.qaMiss = nil
					if reason != "progress" && !stop {
						n, blocked := a.watch.miss(*c)
						if n == 1 || blocked {
							a.diagnostic = a.huntDetails(now)
							a.record("missing_bypass", blocked, nil, *c)
						}
						if blocked {
							a.close()
							continue
						}
					}
				}
				if reason != "" {
					var recoveryErr error
					if reason == "no_progress" || reason == "transfer_stalled" {
						a.diagnostic = a.huntDetails(now)
						if reason == "no_progress" && !stop {
							var action string
							action, recoveryErr = a.reselectHunt(now)
							a.diagnostic = append(a.diagnostic, "recovery", action)
							if recoveryErr != nil {
								stop = true
							}
						}
					}
					a.record(reason, stop, recoveryErr)
					a.hunt = qaHunt{}
				}
				if stop {
					a.close()
					continue
				}
				active = true
			}
			if !active {
				return nil
			}
		}
	}
}
