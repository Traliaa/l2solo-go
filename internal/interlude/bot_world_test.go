//go:build botworldtest

package interlude

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"l2solo"
	pop "l2solo/internal/bots/population"
	"l2solo/internal/storage"
)

// Test adapter only. A failed Action may leave the previous NPC selected.
// Do not send RequestMagicSkillUse against that old target, or translate
// an ally cast into a self cast. The server still validates every packet.
func submitProbeCast(s *play, intent pop.PartyCast) (bool, error) {
	if !s.inside || s.actor == nil || s.health <= 0 || intent.Skill <= 0 || intent.Caster != int64(s.actor.id) || intent.Target <= 0 || intent.Target != int64(s.target) {
		return false, nil
	}
	for _, d := range s.base().skills {
		if int(d.ID) == intent.Skill {
			if (d.ID == 1216 || d.ID == 1001) && s.target != s.actor.id {
				return false, nil
			}
			return true, s.process(s.ctx, packet{0x2f}.ints(d.ID, 0).bytes(0))
		}
	}
	return false, nil
}

// Exercise the regular session handlers, never siegepreview. Only a new,
// disposable loopback cluster is supported. Lifecycle and scale tests commit.
func openBotWorldDB(t *testing.T, env string, trace pgx.QueryTracer) *sql.DB {
	t.Helper()
	dsn := os.Getenv(env)
	if dsn == "" {
		t.Skip("empty disposable local PostgreSQL required")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.Path != "/postgres" || u.RawQuery != "sslmode=disable" {
		t.Fatal("expected isolated local cluster")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	config, err := pgx.ParseConfig(dsn)
	must(err)
	config.Tracer = trace
	db := stdlib.OpenDB(*config)
	t.Cleanup(func() { must(db.Close()) })
	return db
}
func botWorldDB(t *testing.T, env string) *sql.DB {
	t.Helper()
	return tracedBotWorldDB(t, env, nil)
}
func tracedBotWorldDB(t *testing.T, env string, trace pgx.QueryTracer) *sql.DB {
	t.Helper()
	db := openBotWorldDB(t, env, trace)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var tables int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname=current_schema()").Scan(&tables))
	if tables != 0 {
		t.Fatal("refusing nonempty database")
	}
	goose.SetBaseFS(l2solo.Assets)
	must(goose.SetDialect("postgres"))
	must(goose.Up(db, "migrations"))
	return db
}
func TestBotWorldBoundary(t *testing.T) {
	db := botWorldDB(t, "TEST_BOT_WORLD_DB")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	must(err)
	defer func() { must(tx.Rollback()) }()
	q := storage.New(tx)
	r, err := parseRegion(flatMap(spawnZ))
	must(err)
	classes := fixtureRoster()
	for _, id := range []int32{0, 10} {
		tmpl := classes[id]
		tmpl.hp, tmpl.mp, tmpl.mSpeed, tmpl.pSpeed, tmpl.reach = 100, 100, 333, 300, 60
		tmpl.pAtk = 100
		tmpl.mods = &statMods{}
		if id == 10 {
			tmpl.skills = []skillDefinition{{ID: 1216, DisplayLevel: 1, Bonus: 20, Hit: 500, Delay: 1500, Cost: 5}}
		}
		classes[id] = tmpl
	}
	start := point{spawnX, spawnY, spawnZ}
	g := &Game{q: q, gamePack: gamePack{classes: classes, geo: r, defs: itemDefs{1060: {slot: -1, potion: &potionEffect{Power: 16, Ticks: 3, Seconds: 14, Reuse: 9000}}}, kits: map[int32]json.RawMessage{}, restart: restartMap{towns: map[string][]point{"talking_island_town": {{spawnX + 500, spawnY, spawnZ}}}}}}
	n := &npc{id: 500001, point: start, data: &npcData{Type: "Monster", Level: 1}, hp: 10000, maxHP: 10000}
	n.data.Stats.Defence.Physical = 50
	var group pop.Party
	var sessions []*play
	view := pop.FightView{}
	for _, role := range []string{"dps", "tank", "healer"} {
		class := int32(0)
		if role == "healer" {
			class = 10
		}
		owner := "probe" + role
		_, err = tx.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", owner)
		must(err)
		created, err := q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: owner, Name: owner, ClassID: class, PosX: start.x, PosY: start.y, PosZ: start.z})
		must(err)
		if created != 1 {
			t.Fatal("create", role)
		}
		g.kits[class] = json.RawMessage(`[{"item_id":1060,"quantity":2,"equipped_slot":-1}]`)
		s := &play{ctx: ctx, game: g, user: owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{n.id: n}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		if s.actor == nil || !s.inside || s.health != 100 || len(s.bag()) != 1 {
			t.Fatal("enter", role, s.health)
		}
		id := int64(s.selected.ObjectID)
		sessions = append(sessions, s)
		group = append(group, pop.PartyCandidate{Hunter: pop.Hunter{ID: id, Role: role, Level: 1}})
		view[id] = pop.PartyFighter{HP: s.health, MaxHP: 100, MP: float64(s.mp), MaxMP: 100}
	}
	fighter, tank, healer := sessions[0], sessions[1], sessions[2]
	if len(g.chat) != 3 {
		t.Fatal("missing presence")
	}
	click := func(s *play, id int32) { t.Helper(); must(s.process(ctx, packet{4}.ints(id, 0, 0, 0).bytes(0))) }
	cast := func(s *play, id int) { t.Helper(); must(s.process(ctx, packet{0x2f}.ints(int32(id), 0).bytes(0))) }
	for _, s := range sessions {
		click(s, n.id)
		if s.target != n.id {
			t.Fatal("NPC selection")
		}
	}
	click(fighter, n.id)
	if len(fighter.pending) != 1 || fighter.pending[0].target != n {
		t.Fatal("attack not scheduled")
	}
	t.Log("three EnterWorld sessions, common NPC, fighter attack scheduled")
	// Inject a pending monster hit. The server applies damage and death.
	hurt := func(s *play, amount int32) {
		n.battle = battle{victim: s.actor, amount: amount, hate: map[*participant]int64{s.actor: 10}, ready: time.Now().Add(time.Minute)}
		must(s.respond(n, time.Now()))
		v := view[int64(s.selected.ObjectID)]
		v.HP = s.health
		view[int64(s.selected.ObjectID)] = v
	}
	hurt(tank, 70)
	if tank.health != 30 {
		t.Fatal("damage")
	}
	v := view[group[1].ID]
	v.Skills = []pop.PartySkill{{ID: 110, MP: 5}}
	view[group[1].ID] = v
	intent := group[1].Tactic(v, pop.PartyPressure{RaidBoss: true}, 1000)
	if intent.Skill != 110 {
		t.Fatal(intent)
	}
	if sent, err := submitProbeCast(tank, intent); err != nil || sent {
		t.Fatal("unsupported tank skill forwarded", err)
	}
	// Probe raw rejection independently of the proposal guard.
	cast(tank, intent.Skill)
	if len(tank.pending) != 0 || tank.mp != 100 {
		t.Fatal("unlearned defense accepted")
	}
	v = view[group[2].ID]
	v.Skills = []pop.PartySkill{{ID: 1011, Kind: "heal", Target: "friendly", Power: 50, MP: 5}, {ID: 1016, Kind: "resurrect", Target: "corpse_player", MP: 5}}
	view[group[2].ID] = v
	proposal := group.Heal(view, group[2].ID, group[1].ID, 1000)
	if proposal.Target != group[1].ID || proposal.Skill != 1011 {
		t.Fatal(proposal)
	}
	click(healer, int32(proposal.Target))
	if healer.target != n.id {
		t.Fatal("recheck ally selection")
	}
	if sent, err := submitProbeCast(healer, proposal); err != nil || sent {
		t.Fatal("stale selection forwarded", err)
	}
	// Explicit negative packet, not the adapted decision.
	cast(healer, proposal.Skill)
	if healer.target == tank.selected.ObjectID || tank.health != 30 || healer.mp != 100 || len(healer.pending) != 0 {
		t.Fatal("recheck ally support capability")
	}
	t.Log("party intent only: tank skill 110 and heal 1011 unavailable; ally click leaves NPC selected")
	hurt(healer, 50)
	self := pop.PartyCast{Caster: group[2].ID, Target: group[2].ID, Skill: 1216}
	if sent, err := submitProbeCast(healer, self); sent || err != nil {
		t.Fatal("old NPC selection accepted", err)
	}
	click(healer, healer.selected.ObjectID)
	if sent, err := submitProbeCast(healer, self); !sent || err != nil {
		t.Fatal("confirmed self heal not sent", err)
	}
	if len(healer.pending) != 1 || healer.pending[0].heal == nil {
		t.Fatal("self heal")
	}
	must(healer.tick(healer.pending[0].at))
	if healer.health <= 50 || tank.health != 30 || healer.mp != 95 {
		t.Fatal("self heal affected wrong target", healer.health, tank.health, healer.mp)
	}
	use := packet{0x14}.ints(tank.bag()[0].ObjectID, 0)
	must(tank.process(ctx, use))
	must(tank.process(ctx, use))
	items, err := q.ListInterludeItems(ctx, tank.user)
	must(err)
	if len(items) != 1 || items[0].Quantity != 1 || tank.bag()[0].Quantity != 1 {
		t.Fatal("reuse or database debit")
	}
	tank.healOverTime(tank.potion.next, 100)
	if tank.health <= 30 {
		t.Fatal("no potion effect")
	}
	t.Logf("self heal HP %.0f, MP %d, tank after potion %.0f, SQL stock 2 -> 1", healer.health, healer.mp, tank.health)
	hurt(tank, 200)
	if tank.health != 0 || tank.actor.here.Load() != nil {
		t.Fatal("death")
	}
	revival, ok := group.Revival(view, "probe", 2000)
	if !ok || revival.Target != group[1].ID {
		t.Fatal("revival proposal", revival)
	}
	click(healer, tank.selected.ObjectID)
	if sent, err := submitProbeCast(healer, revival.PartyCast); sent || err != nil {
		t.Fatal("unsupported revival forwarded", err)
	}
	cast(healer, revival.Skill)
	if tank.health != 0 || tank.actor.here.Load() != nil {
		t.Fatal("unexpected revive")
	}
	must(tank.process(ctx, packet{0x6d}.ints(0)))
	if tank.health != 65 || tank.actor.here.Load() == nil || distance3(position(tank.selected), start) < 400 {
		t.Fatal("restart")
	}
	must(tank.process(ctx, packet{1}.ints(start.x, start.y, start.z, tank.selected.PosX, tank.selected.PosY, tank.selected.PosZ, 1)))
	tank.advance(time.Now().Add(15 * time.Second))
	if distance3(position(tank.selected), start) > 16 {
		t.Fatal("manual regroup", position(tank.selected))
	}
	t.Log("revival proposal only; town restart 65% HP; explicit movement back to group")
	if len(g.chat) != 3 {
		t.Fatal("lost presence")
	}

	// Enable only the isolated controller with two explicit learned ranks.
	tpl := classes[10]
	tpl.skills = append(tpl.skills, skillDefinition{ID: 1011, DisplayLevel: 1, Bonus: 40, Cost: 5, Hit: 200, Delay: 1500, RawRange: "400"}, skillDefinition{ID: 1016, DisplayLevel: 1, Cost: 10, Hit: 300, Delay: 30000, RawRange: "400"})
	classes[10] = tpl
	bots := botParty{roster: group, members: map[int64]*play{group[0].ID: fighter, group[1].ID: tank, group[2].ID: healer}}
	now := healer.ready.Add(100 * time.Millisecond)
	hurt(tank, 40)
	must(bots.step(now))
	if healer.target != tank.actor.id || len(healer.pending) != 1 {
		t.Fatal("heal not scheduled", healer.target, tank.health)
	}
	// Target changes during the cast must cancel the impact without spending MP.
	healer.target = n.id
	must(healer.tick(healer.ready))
	if healer.mp != 95 || tank.health != 25 {
		t.Fatal("stale heal", healer.mp, tank.health)
	}
	now = now.Add(400 * time.Millisecond)
	must(bots.step(now))
	must(healer.tick(healer.ready))
	if tank.health != 65 || healer.mp != 90 || healer.health != 70 {
		t.Fatal("ally heal", tank.health, healer.mp, healer.health)
	}
	hurt(tank, 200)
	now = now.Add(400 * time.Millisecond)
	must(bots.step(now))
	must(bots.step(now))
	if tank.health != 0 || len(healer.pending) != 1 || healer.target != tank.actor.id {
		t.Fatal("revive scheduling")
	}
	must(healer.tick(healer.ready))
	if tank.health != 70 || tank.actor.here.Load() == nil || healer.mp != 80 {
		t.Fatal("revive", tank.health, healer.mp)
	}
	t.Log("ally heal 25 -> 65, resurrection 0 -> 70, MP 95 -> 80, stale cast cancelled")
	// A second death during reuse forces town recovery and autonomous regroup.
	hurt(tank, 200)
	now = now.Add(500 * time.Millisecond)
	must(bots.step(now))
	if tank.health != 65 || distance3(position(tank.selected), start) < 400 {
		t.Fatal("no fallback")
	}
	must(tank.savePosition(ctx))
	checkPosition := func() {
		rows, e := q.InterludeCharacters(ctx, tank.user)
		must(e)
		if len(rows) != 1 || position(&rows[0]) != position(tank.selected) {
			t.Fatal("SQL position mismatch")
		}
	}
	checkPosition()
	// Heal is available again but beyond its 400-unit range.
	now = now.Add(2 * time.Second)
	must(bots.step(now))
	if len(healer.pending) != 0 || len(tank.move.path) == 0 {
		t.Fatal("distant heal blocked regroup")
	}
	tank.advance(now.Add(15 * time.Second))
	if distance3(position(tank.selected), start) > 16 {
		t.Fatal("no regroup", position(tank.selected))
	}
	must(tank.savePosition(ctx))
	checkPosition()
	must(bots.step(now))
	if len(healer.pending) != 1 {
		t.Fatal("no heal after regroup")
	}
	// Isolate the mana debit from passive regeneration on this impact.
	healer.regen = healer.ready.Add(regenPeriod)
	must(healer.tick(healer.ready))
	if tank.health != 100 || healer.mp != 75 {
		t.Fatal("post regroup heal", tank.health, healer.mp)
	}
	must(bots.step(healer.ready))
	for _, s := range sessions {
		if s.target != n.id {
			t.Fatal("common focus", s.user, s.target)
		}
	}
	if len(tank.pending) != 1 || tank.pending[0].target != n {
		t.Fatal("tank did not attack")
	}
	t.Log("town and regroup positions verified in SQL, three sessions refocused and tank attacked")
}

func TestBotWorldObstacle(t *testing.T) {
	// Synthetic NSWE wall from the starting region, with an opening at each end.
	data := []byte{1}
	for i := range 64 {
		x, y := i/8, i%8
		mask := byte(15)
		if y >= 2 && y <= 5 {
			switch x {
			case 2:
				mask = 14
			case 3:
				mask = 0
			case 4:
				mask = 13
			}
		} else if x == 3 && y == 1 {
			mask = 11
		} else if x == 3 && y == 6 {
			mask = 7
		}
		data = cell(data, -4000, mask)
	}
	geo, err := parseRegion(append(data, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 24, regionY + 56, -4000}
	to := point{regionX + 107, regionY + 56, -4000}
	if geo.canMoveToTarget(from, to, geoPolicy{}) {
		t.Fatal("invalid wall")
	}
	g := &Game{gamePack: gamePack{classes: fixtureRoster(), geo: geo}}
	c := &character{ObjectID: 100, PosX: from.x, PosY: from.y, PosZ: from.z}
	s := &play{game: g, stream: &stream{Conn: &packetSink{}}, selected: c, inside: true}
	if err = s.process(t.Context(), packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1)); err != nil {
		t.Fatal(err)
	}
	segments := 0
	for len(s.move.path) > 0 && segments < 16 {
		segments++
		start := position(c)
		s.advance(s.move.start.Add(time.Second * 10))
		if !geo.canMoveToTarget(start, position(c), geoPolicy{}) {
			t.Fatal("crossed blocked cell")
		}
		s.nextSegment(time.Now())
	}
	if segments < 2 || position(c) != to {
		t.Fatal(segments, position(c))
	}
	t.Logf("direct route blocked, detour completed in %d segments", segments)
}
