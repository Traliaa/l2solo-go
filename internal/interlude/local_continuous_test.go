//go:build localdev && botworldtest

package interlude

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLocalMovementClock(t *testing.T) {
	g := new(Game)
	g.classes = fixtureRoster()
	tpl := g.classes[0]
	tpl.mods = &statMods{}
	tpl.run = 100
	g.classes[0] = tpl
	var err error
	g.geo, err = parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s := sightSession(g, 1)
	s.ctx = t.Context()
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	now := time.Now().Add(-time.Minute)
	s.writes = &pulseWrites{at: now}
	if err = s.partyMove(now, point{spawnX + 500, spawnY, spawnZ}); err != nil {
		t.Fatal(err)
	}
	s.writes.at = now.Add(100 * time.Millisecond)
	s.advance(s.writes.at)
	at := position(s.selected)
	if at.x <= spawnX || at.x > spawnX+12 {
		t.Fatal("first step", at)
	}
	if err = s.partyMove(s.writes.at, point{spawnX, spawnY + 500, spawnZ}); err != nil {
		t.Fatal(err)
	}
	if position(s.selected) != at {
		t.Fatal("route change advanced twice")
	}
}

func TestBotFallen(t *testing.T) {
	ctx := t.Context()
	g := huntFixture(t, botWorldDB(t, "TEST_BOT_FALLEN_DB"), 1, false)()
	w := localWorld{game: g, parties: make([]botParty, 1)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	dd, tank, h := w.owned[0], w.owned[1], w.owned[2]
	at := position(tank.selected)
	n := &npc{id: 810000, point: at, hp: 1000, maxHP: 1000, data: &npcData{Type: "Monster", Level: 1}}
	now := time.Now()
	n.ready = now.Add(time.Hour)
	n.hate = map[*participant]int64{dd.actor: 1}
	g.npcs = cells{cellID(at): {n}}
	g.mobiles = []*npc{n}
	tank.takeDamageAt(200, time.Now())
	far := false
	for tick := range 220 {
		now = now.Add(100 * time.Millisecond)
		must(w.pulse(now))
		d := distance3(position(h.selected), at)
		if d > 1000 {
			far = true
		}
		if tank.health > 0 {
			if !far || d > 600 || h.mp >= 100 || botEnemy(n) != nil {
				t.Fatal("invalid recovery", tick, d, h.mp)
			}
			t.Logf("revived at tick %d distance %.0f", tick, d)
			return
		}
	}
	t.Fatal("no revival", position(h.selected), w.parties[0].escape)
}

func TestBotContinuous(t *testing.T) {
	bots, ticks := 24, 1800
	if os.Getenv("TEST_BOT_CONTINUOUS") == "5000" {
		bots = 5000
	}
	groups := bots / 3
	ctx := t.Context()
	switch os.Getenv("TEST_BOT_DURATION") {
	case "minute":
		ticks = 600
	case "long":
		ticks = 3600
	case "30m":
		ticks = 18000
	case "60m":
		ticks = 36000
	case "", "standard":
	default:
		t.Fatal("unknown TEST_BOT_DURATION")
	}
	trace := new(huntProfile)
	db := tracedBotWorldDB(t, "TEST_BOT_CONTINUOUS_DB", trace)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hdd := os.Getenv("TEST_BOT_HDD") == "1"
	if hdd {
		// WAL rotation and CHECKPOINT are cluster-wide. Require the
		// disposable launcher marker before touching either.
		var disposable bool
		must(db.QueryRowContext(ctx, "SELECT coalesce(current_setting('l2solo.hunt_fixture',true),'')='on' AND inet_server_port()<>5432 AND inet_server_addr()='127.0.0.1'::inet").Scan(&disposable))
		if !disposable {
			t.Fatal("HDD test requires a dedicated hunt fixture cluster")
		}
		// Force small logged writes between switches so PostgreSQL can
		// recycle the segments at the initial checkpoint, before timers start.
		_, err := db.ExecContext(ctx, "CREATE TABLE hunt_warmup (id integer)")
		must(err)
		for i := 0; i < 10; i++ {
			_, err = db.ExecContext(ctx, "INSERT INTO hunt_warmup VALUES ($1)", i)
			must(err)
			_, err = db.ExecContext(ctx, "SELECT pg_switch_wal()")
			must(err)
		}
		_, err = db.ExecContext(ctx, "DROP TABLE hunt_warmup")
		must(err)
		_, err = db.ExecContext(ctx, "CHECKPOINT")
		must(err)
		// Only the freshly migrated, isolated fixture tables. Leave space for
		// HOT updates before loading any character or inventory pages.
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_characters SET (fillfactor=75)")
		must(err)
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items SET (fillfactor=75)")
		must(err)
	}
	g := huntFixture(t, db, groups+bots%3, false)()
	placeHuntTeams(t, g, groups)
	configureHunt(g, groups)
	w := localWorld{game: g, parties: make([]botParty, groups)}
	w.supply.enabled = os.Getenv("TEST_BOT_SUPPLY") == "1"
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	for i := range bots % 3 {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", groups+i+1), "dps"))
	}
	if len(w.owned) != bots {
		t.Fatal("sessions")
	}
	if hdd {
		// Measure long stalls rather than dropping them at the 3s default.
		w.writeTimeout = 15 * time.Second
		_, err := db.ExecContext(ctx, "ANALYZE interlude_characters, interlude_items")
		must(err)
	}
	var settings string
	must(db.QueryRowContext(ctx, `SELECT concat_ws(' ',current_setting('fsync'),current_setting('synchronous_commit'),current_setting('full_page_writes'),current_setting('wal_compression'),current_setting('checkpoint_timeout'),current_setting('wal_segment_size'))`).Scan(&settings))
	t.Logf("hdd=%v fsync/sync_commit/full_pages/compression/checkpoint/segment=%s", hdd, settings)
	if hdd && !strings.HasPrefix(settings, "on on on ") {
		t.Fatal("durable PostgreSQL required")
	}
	type balance struct {
		xp int64
		sp int32
	}
	expected := map[int32]balance{}
	deaths, revivals := 0, 0
	fallen := make([]bool, bots)
	dead := make([]bool, len(g.mobiles))
	last := make([]*npc, groups)
	changes := make([]int, groups)
	previous := make([]point, bots)
	for i, s := range w.owned {
		previous[i] = position(s.selected)
	}
	now := time.Now()
	var m runtime.MemStats
	var peak, warm uint64
	times := make([]time.Duration, 0, ticks)
	other := make([]time.Duration, 0, ticks)
	var minute huntMinute
	loopStart := time.Now()
	stop := trace.begin(t)
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	kills, respawns, slow, transfers := 0, 0, 0, 0
	var priorKills int
	for tick := 1; tick <= ticks; tick++ {
		now = now.Add(100 * time.Millisecond)
		prior := trace.elapsed()
		beforeCommit := trace.commitNS.Load()
		start := time.Now()
		if err := w.pulse(now); err != nil {
			t.Fatalf("tick %d after %v: %v", tick, time.Since(start), err)
		}
		elapsed := time.Since(start)
		sqlTime := trace.elapsed() - prior
		other = append(other, elapsed-sqlTime)
		minute.add(elapsed, sqlTime, time.Duration(trace.commitNS.Load()-beforeCommit))
		if tick%600 == 0 {
			minute.log(t, tick)
			minute = huntMinute{}
		}
		times = append(times, elapsed)
		if elapsed > 100*time.Millisecond {
			slow++
		}
		if tick == 600 && ticks > 600 {
			trace.report(t, times, slices.Clone(other))
			window := slices.Clone(times)
			slices.Sort(window)
			t.Logf("window ticks=600 p50=%.3f p95=%.3f p99=%.3f over100=%d", float64(window[299])/1e6, float64(window[569])/1e6, float64(window[593])/1e6, slow)
		}
		for i, n := range g.mobiles {
			if n.hp == 0 && !dead[i] {
				kills++
				shares, _ := n.splitKill(nil, 0)
				if len(shares) == 0 {
					t.Fatal("no reward", i)
				}
				for _, r := range shares {
					a := expected[r.a.id]
					a.xp += r.xp
					a.sp += r.sp
					expected[r.a.id] = a
				}
			} else if n.hp > 0 && dead[i] {
				respawns++
			}
			dead[i] = n.hp == 0
		}
		for i, s := range w.owned {
			at := position(s.selected)
			if s.health <= 0 && !fallen[i] {
				deaths++
			} else if s.health > 0 && fallen[i] {
				revivals++
			}
			fallen[i] = s.health <= 0
			if len(s.pending) > 1 || distance3(previous[i], at) > float64(s.speed())/10+3 {
				t.Fatal("invalid state", tick, s.user, s.health, s.count(1060), s.potion.next, s.base().defence, previous[i], at)
			}
			previous[i] = at
		}
		if tick%600 == 0 {
			var empty, emptyTank, down int
			for i, s := range w.owned {
				if s.count(1060) == 0 {
					empty++
					if i < groups*3 && i%3 == 1 {
						emptyTank++
					}
				}
				if s.health <= 0 {
					down++
				}
			}
			t.Logf("supply_min=%d wins=%d empty=%d tanks_empty=%d down=%d bought=%d sponsored=%d spent=%d used=%d", tick/600, kills-priorKills, empty, emptyTank, down, w.supply.bought, w.supply.sponsored, w.supply.spent, w.potionUses)
			priorKills = kills
		}
		for i := range w.parties {
			tank := w.owned[3*i+1]
			if n := w.parties[i].focus; n != nil && n.damage[tank.actor] > 0 && n != last[i] {
				if last[i] != nil && distance3(last[i].point, n.point) >= 400 {
					changes[i]++
					transfers++
				}
				last[i] = n
			}
		}
		if tick%30 == 0 {
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapAlloc)
		}
		if tick%300 == 0 {
			runtime.GC()
			runtime.ReadMemStats(&m)
			if tick == 600 {
				warm = m.HeapAlloc
			}
			t.Logf("tick=%d kills=%d respawns=%d ground=%d transfers=%d heap=%d objects=%d workers=%d", tick, kills, respawns, len(g.ground.items), transfers, m.HeapAlloc, m.HeapObjects, runtime.NumGoroutine())
			if tick > 600 && m.HeapAlloc > warm+(32<<20) {
				t.Fatal("live heap growth")
			}
		}
	}
	stop()
	stop = nil
	t.Logf("loop_ms=%d expired_adena=%d", time.Since(loopStart).Milliseconds(), w.expiredAdena)
	trace.report(t, times, other)
	t.Logf("deaths=%d revivals=%d", deaths, revivals)
	users := w.owned
	left := len(g.ground.items)
	must(w.close(ctx))
	var xp, sp, coins, used int64
	moved := 0
	for _, c := range changes {
		if c > 0 {
			moved++
		}
	}
	for _, s := range users {
		rows, e := g.q.InterludeCharacters(ctx, s.user)
		must(e)
		a := expected[s.selected.ObjectID]
		if len(rows) != 1 || rows[0].Xp != a.xp || rows[0].Sp != a.sp || position(&rows[0]) != position(s.selected) {
			t.Fatal("saved progress", s.user, a, rows)
		}
		items, e := g.q.ListInterludeItems(ctx, s.user)
		must(e)
		var money, potions int32
		for _, item := range items {
			switch item.ItemID {
			case 57:
				money += item.Quantity
			case 1060:
				potions += item.Quantity
			}
		}
		if money != s.count(57) || potions != s.count(1060) {
			t.Fatal("inventory", s.user, money, potions)
		}
		xp += a.xp
		sp += int64(a.sp)
		coins += int64(money)
		used += 20 - int64(potions)
	}
	used += w.supply.bought
	if used != w.potionUses || w.supply.spent != 10*w.supply.bought {
		t.Fatal("supply balance")
	}
	if len(g.active)+len(g.chat)+db.Stats().InUse != 0 {
		t.Fatal("resources retained")
	}
	runtime.GC()
	runtime.ReadMemStats(&m)
	slices.Sort(times)
	ms := func(i int) float64 { return float64(times[i]) / 1e6 }
	t.Logf("bots=%d ticks=%d kills=%d respawns=%d moved=%d transfers=%d xp=%d sp=%d adena=%d ground=%d potions=%d p50=%.3f p95=%.3f p99=%.3f max=%.3f over100=%d peak=%d closed=%d", bots, ticks, kills, respawns, moved, transfers, xp, sp, coins, left, used, ms(ticks/2-1), ms(ticks*95/100-1), ms(ticks*99/100-1), ms(ticks-1), slow, peak, m.HeapAlloc)
	if os.Getenv("TEST_BOT_P99_GATE") == "1" && times[ticks*99/100-1] > 100*time.Millisecond {
		t.Error("P99 exceeded 100 ms")
	}
	if respawns < groups || moved < groups*9/10 || used == 0 || coins == 0 || coins+w.supply.spent+w.expiredAdena+7*int64(left) != 7*int64(kills) {
		t.Fatal("incomplete hunt")
	}
}

func placeHuntTeams(t *testing.T, g *Game, groups int) {
	t.Helper()
	_, err := g.db.ExecContext(t.Context(), `WITH roster AS (
 SELECT object_id,(substring(owner_name from '[0-9]+')::int-1)%$1::int AS team FROM interlude_characters)
 UPDATE interlude_characters c SET pos_x=-97600+920*(team%34),pos_y=230000+640*(team/34)
 FROM roster WHERE c.object_id=roster.object_id`, groups)
	if err != nil {
		t.Fatal(err)
	}
}
func configureHunt(g *Game, groups int) {
	for id, tpl := range g.classes {
		tpl.pAtk, tpl.pDef, tpl.pSpeed = 50, 50, 450
		tpl.gains = map[int]levelGain{1: {HPRegen: 3, MPRegen: 12}}
		if id == 10 {
			tpl.skills = append(tpl.skills, skillDefinition{ID: 1011, DisplayLevel: 7, Bonus: 18, Cost: 20, Hit: 300, Delay: 35000, RawRange: "600"})
		}
		g.classes[id] = tpl
	}
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 1060: {slot: -1, price: 10, stackable: true, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}}
	kit := json.RawMessage(`[{"item_id":1060,"quantity":20,"equipped_slot":-1}]`)
	g.kits = map[int32]json.RawMessage{0: kit, 10: kit}
	g.npcs = cells{}
	for i := range groups * 2 {
		site := point{-97600 + 920*int32(i/2%34) + 430*int32(i%2), 230000 + 640*int32(i/2/34), spawnZ}
		hp := int32(480 + 30*(i%9))
		n := &npc{id: 810000 + int32(i), point: site, hp: hp, maxHP: hp, respawn: 9 * time.Second, data: &npcData{Type: "Monster", Level: 1}}
		n.data.Stats.Defence.Physical = 50
		a := &n.data.Stats.Attack
		a.Power, a.Speed, a.Reach = 6, 500, 90
		n.data.Reward.XP, n.data.Reward.SP = 1000, 100
		n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 7, Max: 7, Chance: 100}}}}
		g.npcs[cellID(site)] = append(g.npcs[cellID(site)], n)
		g.mobiles = append(g.mobiles, n)
	}
}
