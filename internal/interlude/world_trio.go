package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"
)

// An operator must provision the service identities separately. A restored
// test profile or an enabled secondary world must never suffice for entry.
func (g *Game) trioEnabled() bool {
	if g.db == nil || g.geo == nil {
		return false
	}
	switch g.server.ID {
	case 1:
		return os.Getenv("L2SOLO_WORLD_ONE_TRIO") == "1"
	case 2:
		return os.Getenv("L2SOLO_WORLD_TWO_BOTS") == "1"
	}
	return false
}

type trioID struct {
	user, name string
	id, class  int32
}
type trioSink struct{ net.Conn }

func (trioSink) Write(b []byte) (int, error) { return len(b), nil }

type worldTrio struct {
	rumors rumorClock

	travelLog   bartzTravelLog
	clanPlans   bartzClanPlans
	clanWork    bartzClanWork
	clanCreate  bartzClanCreate
	giranStalls bartzStallMarket
	peerTrade   bartzPeerMarket
	memory      bartzMemory
	meetups     bartzMeetups
	notebook    *bartzNotebook
	huntTurn    int
	qa          bool
	claims      huntClaims
	huntStats   huntWindow
	league      botLeague
	listeners   map[int32]time.Time
	scenes      scenePolicy
	nextMarket  time.Time
	marketTurn  int
	campus      courseMap
	g           *Game
	conn        *sql.Conn
	ids         []trioID
	parties     []*huntingParty
	recruitDesk bartzRecruitDesk
	members     []*play
	rev         int64
}

func (g *Game) runTrio(ctx context.Context) {
	if g.qaEnabled() {
		done := make(chan struct{})
		go func() { defer close(done); g.runQA(ctx) }()
		defer func() { <-done }()
	}
	if !g.trioEnabled() {
		return
	}
	for ctx.Err() == nil {
		t := worldTrio{g: g}
		err := t.run(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("world bots paused", "server", g.server.ID, "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
	}
}

func (t *worldTrio) run(ctx context.Context) error {
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := t.g.db.Conn(q)
	if err != nil {
		return err
	}
	t.conn = conn
	// Discard the dedicated backend even if acquiring the session lock had
	// an uncertain outcome. A pooled connection must never retain this lock.
	defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }); _ = conn.Close() }()
	schema := "public"
	switch t.g.server.ID {
	case 1:
	case 2:
		schema = "world_2"
	default:
		return errors.New("unsupported bot world")
	}
	var ok bool
	if err = conn.QueryRowContext(q, `SELECT current_schema()=$1 AND NOT pg_is_in_recovery() AND pg_try_advisory_lock(127836,$2)`, schema, 7776+t.g.server.ID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("trio requires exclusive ownership in the correct world")
	}
	cancel()
	defer func() {
		if e := t.close(); e != nil {
			slog.Warn("trio save failed", "error", e)
		}
		_ = t.report(context.WithoutCancel(ctx), "off")
	}()
	if err = t.refresh(ctx); err != nil {
		return err
	}
	poll := time.NewTicker(2 * time.Second)
	tick := time.NewTicker(200 * time.Millisecond)
	defer poll.Stop()
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-poll.C:
			if err = t.refresh(ctx); err != nil {
				return err
			}
		case now := <-tick.C:
			if t.peerTrade.pending == nil {
				if err = t.olympiad(ctx, now); err != nil {
					return err
				}
			}
			if err = t.market(now); err != nil {
				return err
			}
			if err = t.partyTick(now); err != nil {
				return err
			}
			t.huntStats.report(t.g.server.ID, now)
		}
	}
}

func (t *worldTrio) partyTick(now time.Time) error {
	defer t.travelLog.flush()
	t.spreadRumors(now)
	t.beginHunts()
	if err := t.bartzRaidBuy(now); err != nil {
		return err
	}
	if err := t.bartzRaidKit(now); err != nil {
		return err
	}
	t.bartzRaidPlan(now)
	if err := t.bartzRaidTravel(now); err != nil {
		return err
	}
	if err := t.bartzMass(now); err != nil {
		return err
	}
	clanParty, err := t.tryBartzClanCreate(now)
	if err != nil {
		return err
	}
	if clanParty == nil {
		clanParty, err = t.tryBartzClanWork(now)
		if err != nil {
			return err
		}
	}
	t.cancelBartzClanExpedition(now)
	if clanParty == nil {
		clanParty, err = t.tryBartzClanPlans(now)
		if err != nil {
			return err
		}
	}
	t.recruitHunters(now, clanParty)
parties:
	for offset := range t.parties {
		party := t.parties[t.huntIndex(offset)]
		if party == clanParty || t.peerTrade.busy(party) || bartzStallBusy(party) || t.giranTravelBusy(party) {
			continue
		}
		if party.raid.boss == nil && party.raid.travel == nil && party.raid.plan == nil && party.trip == nil && party.focus == nil {
			for _, s := range party.members {
				acted, e := s.tryBartzClanGrowth(now)
				if e != nil {
					return e
				}
				if acted {
					continue parties
				}
			}
		}
		if err := t.hunt(party, now); err != nil {
			return err
		}
		t.huntStats.observe(party, now)
		party.converse(now, t.scenes, t.listeners)
	}
	return nil
}

func (t *worldTrio) report(ctx context.Context, state string) error {
	q, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	result, err := t.conn.ExecContext(q, `UPDATE public.local_bot_runtime SET revision=$1,active=$2,state=$3,seen=now() WHERE world=$4`, t.rev, len(t.members), state, t.g.server.ID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.New("trio heartbeat unavailable")
	}
	return nil
}

func (t *worldTrio) refresh(ctx context.Context) error {
	// Keep the two inventory owners admitted until market settles the sale.
	if t.peerTrade.pending != nil {
		return nil
	}
	q, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var enabled, expanded bool
	var raw string
	var scenes []byte
	schema, view := "public", "public.world_one_population_ready"
	second := t.g.server.ID == 2
	if second {
		schema, view = "world_2", "public.world_two_population_ready"
	}
	if err := t.conn.QueryRowContext(q, `SELECT revision,coalesce(settings->>'BotPopulation.enabled'='true',false),
 coalesce(settings->>'BotPopulation.maxPlayingPopulation','0'),to_regclass($3) IS NOT NULL,
 coalesce(has_table_privilege(to_regclass('public.bot_errands'),'SELECT'),false),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_trio_ready') AND attname='profession' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='first_class' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_trio_ready') AND attname='career_version' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='career_version' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='extended_paths' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='normal_paths' AND atttypid='boolean'::regtype AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_trio_ready') AND attname='third_paths' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='third_paths' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='noble_paths' AND NOT attisdropped),
 EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('public.world_one_population_ready') AND attname='arena_paths' AND NOT attisdropped),
 jsonb_strip_nulls(jsonb_build_object(
 'ambientScenesEnabled',settings->>'BotPopulation.ambientScenesEnabled',
 'speechLanguage',settings->>'BotPopulation.speechLanguage',
 'ambientSceneCooldownMs',settings->>'BotPopulation.ambientSceneCooldownMs',
 'ambientPairCooldownMs',settings->>'BotPopulation.ambientPairCooldownMs',
 'ambientSceneTtlMs',settings->>'BotPopulation.ambientSceneTtlMs'))
 FROM public.bot_profile WHERE server_id=$1 AND current_schema()=$2 AND NOT pg_is_in_recovery()`, t.g.server.ID, schema, view).Scan(&t.rev, &enabled, &raw, &expanded, &t.campus.errands, &t.campus.knight, &t.campus.racial, &t.campus.trioSecond, &t.campus.populationSecond, &t.campus.extended, &t.campus.normalPaths, &t.campus.trioThird, &t.campus.populationThird, &t.campus.noble, &t.campus.arena, &scenes); err != nil {
		return err
	}
	// Only the explicitly installed nine-starter view enables the new planner.
	t.campus.normalPaths = t.campus.normalPaths && t.g.server.ID == 1 && !t.qa && expanded && t.campus.racial && t.campus.extended
	t.scenes = readScenePolicy(scenes)
	if t.listeners == nil {
		t.listeners = make(map[int32]time.Time)
	}
	now := time.Now()
	for id, until := range t.listeners {
		if !now.Before(until) {
			delete(t.listeners, id)
		}
	}
	target, e := strconv.Atoi(raw)
	if !enabled || e != nil || target < 0 || target > 3000 || !expanded && (second || target != 3) {
		target = 0
	}
	if target == 0 {
		if err := t.close(); err != nil {
			return err
		}
		return t.report(ctx, "off")
	}
	t.syncBartzMemory(q, now)
	count := len(t.members)
	next := admissionTarget(count, target, os.Getenv("L2SOLO_BARTZ_ADMISSION") == "1", memoryPressure)
	query := `SELECT r.slot,r.username,r.actor,r.name,c.class_id FROM public.world_one_trio_ready r JOIN public.interlude_characters c ON c.object_id=r.actor WHERE r.slot<=$1 ORDER BY r.slot`
	if second {
		if next > count {
			if _, err := t.conn.ExecContext(q, `SELECT public.ensure_world_two_starters($1,$2)`, count+1, next); err != nil {
				slog.Warn("world two starter allocation deferred", "first", count+1, "last", next, "error", err)
				next = count
			}
		}
		query = `SELECT slot,username,actor,name,starter FROM public.world_two_population_ready WHERE slot<=$1 ORDER BY slot`
	} else if expanded {
		if next > count && next > 3 {
			if _, err := t.conn.ExecContext(q, `SELECT public.ensure_world_one_starters($1,$2)`, max(4, count+1), next); err != nil {
				slog.Warn("starter allocation deferred", "first", count+1, "last", next, "error", err)
				next = count
			}
		}
		query = `SELECT r.slot,r.username,r.actor,r.name,c.class_id FROM public.world_one_population_ready r JOIN public.interlude_characters c ON c.object_id=r.actor WHERE r.slot<=$1 ORDER BY r.slot`
	}
	rows, err := t.conn.QueryContext(q, query, next)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]trioID, 0, next)
	for rows.Next() {
		var slot int
		var id trioID
		if err = rows.Scan(&slot, &id.user, &id.id, &id.name, &id.class); err != nil {
			return err
		}
		prefix := "world1_trio_"
		if second {
			prefix = "w2_starter_"
		} else if slot > 3 {
			prefix = "w1_starter_"
		}
		if slot > 0 && slot <= count {
			expected := t.ids[slot-1]
			if live := t.members[slot-1].selected.ClassID; live != expected.class && t.hasTemplate(slot-1, live) {
				expected.class = live
			}
			if expected != id {
				return errors.New("changed starter identity")
			}
		}
		if slot != len(ids)+1 || id.user != prefix+strconv.Itoa(slot) || id.id <= 0 {
			return errors.New("unexpected starter identity")
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(ids) != next {
		return errors.New("starter identity unavailable")
	}
	copy(t.ids, ids)
	if next < count {
		if err = t.trim(next); err != nil {
			return err
		}
	}
	if next > count {
		if err = t.open(ctx, ids); err != nil {
			if len(t.members) > count {
				if saveErr := t.trim(count); saveErr != nil {
					return errors.Join(err, saveErr)
				}
				t.organize()
			}
			slog.Warn("starter admission deferred", "first", count+1, "error", err)
			return t.report(ctx, "waiting")
		}
	}
	if next != count {
		t.organize()
		for _, p := range t.parties {
			p.assemble(time.Now())
		}
	}
	if next < target {
		return t.report(ctx, "waiting")
	}
	return t.report(ctx, "running")
}

type huntingParty struct {
	captain      *captainReview
	raid         bartzRaid
	growth       bartzGrowth
	failedFields map[bartzFieldSector]time.Time
	spoil        bartzSweepState
	observation  *bartzPullRecord
	coverTank    *play
	coverMob     *npc
	coverUntil   time.Time
	rescueUntil  time.Time
	rescueID     int32
	formation    huntFormation
	claims       huntClaims
	survey       fieldSurvey
	regroupUntil time.Time

	waitingParty, resting  bool
	response, campResponse huntResponse
	campMob                *npc
	scene                  fieldScene
	campus                 *courseMap
	trip                   *courseTrip
	turn                   int
	nextCourse             time.Time
	members                []*play
	home                   point
	origin                 point
	nextField              time.Time
	nextGear               time.Time
	fieldLevel             int32
	fieldFrom              point
	fieldFound             bool
	focus                  *npc
}

// Keep existing sessions and invitations when other zones grow or shrink.
func (t *worldTrio) organize() {
	t.campus.index(t.g)
	byClass := map[point][]*play{}
	for i, s := range t.members {
		c := t.campus.starterFor(t.ids[i].class)
		if s.activeSlot > 0 {
			c = t.campus.starterFor(s.baseClass)
		}
		// The three protected Cedric identities share a camp even after promotion.
		if t.g.server.ID == 1 && i < 3 {
			c = 0
		}
		home := point{-71354, 258267, -3104}
		if c != 0 {
			home = t.g.classes[c].points[0]
		}
		byClass[home] = append(byClass[home], s)
	}
	previous := t.parties
	t.parties = nil
	for home, sessions := range byClass {
		t.formTeams(home, sessions, previous)
	}
}

// Use the same invitation and acceptance checks as normal players. Pending
// invitations are retried on subsequent ticks without disconnecting the party.
func (t *huntingParty) assemble(now time.Time) bool {
	lead := t.members[0].actor
	g := t.members[0].game
	// A class change disconnects the old leader. Invite through the bot
	// that inherited the roster, never through an accompanying player.
	if lead.roster() == nil {
		for _, s := range t.members[1:] {
			if r := s.actor.roster(); r != nil && len(r.members) > 0 && r.members[0] == s.actor {
				lead = s.actor
				break
			}
		}
	}
	for _, s := range t.members {
		if s.actor == lead {
			continue
		}
		a := s.actor
		if r := a.roster(); r != nil && r == lead.roster() {
			continue
		}
		if a.pendingInvite.Load() || lead.pendingInvite.Load() {
			return false
		}
		g.mu.Lock()
		ok := g.partyRequestLocked(lead, packet{0x29}.text(a.name).ints(3), now) && a.invite != nil && a.invite.leader == lead && g.partyRequestLocked(a, packet{0x2a}.ints(1), now)
		g.mu.Unlock()
		if !ok {
			return false
		}
	}
	return true
}

func (t *worldTrio) hasTemplate(index int, class int32) bool {
	tpl, ok := t.g.classes[class]
	if !ok {
		return false
	}
	if !t.qa && t.g.server.ID == 1 && index < 3 {
		if t.campus.trioThird && class == []int32{90, 94, 97}[index] {
			return true
		}
		if t.campus.trioSecond && class == []int32{5, 12, 16}[index] {
			return true
		}
		return class == 0 || index == 0 && class == 4 && t.campus.knight || index > 0 && class == 10 || index == 1 && class == 11 || index == 2 && class == 15
	}
	if parent := t.campus.starterFor(class); parent != class {
		return t.g.server.ID == 1 && t.campus.racial && (parent == 0 || len(t.g.classes[parent].points) > 0)
	}
	return class == 0 || len(tpl.points) > 0
}

func (t *worldTrio) open(ctx context.Context, ids []trioID) error {
	start := len(t.members)
	g := t.g
	g.mu.Lock()
	for _, id := range ids[start:] {
		if _, pending := g.pending[id.user]; pending || g.active[id.user] {
			g.mu.Unlock()
			return errors.New("trio account busy")
		}
	}
	for _, id := range ids[start:] {
		g.active[id.user] = true
		t.members = append(t.members, &play{ctx: ctx, game: g, user: id.user, worldBot: true, qaPilot: t.qa, stream: &stream{Conn: trioSink{}}})
	}
	g.mu.Unlock()
	t.ids = ids
	for i, s := range t.members[start:] {
		if err := s.list(ctx); err != nil {
			return err
		}
		id := t.ids[start+i]
		if len(s.chars) != 1 || s.chars[0].ObjectID != id.id || s.chars[0].OwnerName != id.user || s.chars[0].Name != id.name || s.chars[0].ClassID != id.class || !t.hasTemplate(i+start, id.class) {
			return errors.New("trio character mismatch")
		}
		for _, msg := range []packet{packet{13}.ints(0), {3}} {
			if err := s.process(ctx, msg); err != nil {
				return err
			}
		}
		// A restored corpse still owns this session. The party scheduler
		// must be able to request revival before any living action is legal.
		if !s.ownsSessionCharacter() {
			return errors.New("trio admission failed")
		}
		s.qaResumeDion()
		s.publishPeer()
	}
	return t.loadErrands(ctx, t.members[start:])
}

func (t *worldTrio) close() error {
	t.travelLog.flush()
	t.stopPeerTrade()
	if t.notebook != nil {
		t.flushBartzMemory(context.Background())
	}
	return t.trim(0)
}
func (t *worldTrio) trim(n int) error {
	losses := t.departingCaptains(n)
	t.releaseDepartingRaidLoot(t.members[n:])
	if n == 0 {
		t.league.stop()
	}
	var result error
	for _, s := range t.members[n:] {
		if s.selected != nil && s.inside {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), 3*time.Second)
			result = errors.Join(result, s.saveSkillState(ctx, time.Now()))
			cancel()
		}
		s.leave()
		if s.selected != nil {
			result = errors.Join(result, s.savePosition(s.ctx))
		}
	}
	t.g.mu.Lock()
	for _, loss := range losses {
		loss.inherit()
	}
	for _, s := range t.members[n:] {
		delete(t.g.active, s.user)
	}
	t.g.mu.Unlock()
	clear(t.members[n:])
	t.members = t.members[:n]
	t.ids = t.ids[:n]
	if n == 0 {
		t.parties = nil
	}
	return result
}
