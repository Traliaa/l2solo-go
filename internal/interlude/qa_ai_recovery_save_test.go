package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// ROSTER's first fighter already earned XP, SP and a helmet in
// TestBotInterruptedLootPostgres. Never seed or edit his inventory.
func TestBotRecoveryPostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_RECOVERY_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL after the ROSTER loot test")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() *sql.DB {
		t.Helper()
		db, err := sql.Open("pgx", raw)
		must(err)
		t.Cleanup(func() { must(db.Close()) })
		return db
	}
	reader := open()
	var id trioID
	var field point
	must(reader.QueryRowContext(ctx, `SELECT r.username,r.actor,r.name,r.profession,c.pos_x,c.pos_y,c.pos_z
 FROM world_one_trio_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE r.slot=1`).Scan(&id.user, &id.id, &id.name, &id.class, &field.x, &field.y, &field.z))
	if id.user != "world1_trio_1" || id.class != 0 {
		t.Fatal("expected ordinary first fighter")
	}
	geo, err := parseRegion(flatMap(-3104))
	must(err)
	town := field
	town.x -= 1400
	site := field
	site.x += 20
	mob := &npc{id: 810041, point: site, hp: 5000, maxHP: 5000, respawn: time.Minute, data: &npcData{Type: "Monster", Level: 1}}
	mob.data.Stats.Defence.Physical = 50
	mob.data.Stats.Defence.Magic = 50
	atk := &mob.data.Stats.Attack
	atk.Power, atk.Speed, atk.Reach = 300, 500, 90
	login := func() (*worldTrio, *play, *huntingParty) {
		t.Helper()
		db := open()
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, autoLoot: true, reference: midnight(time.Now())}
		g.server.ID = 1
		g.geo = geo
		g.mods = &statMods{}
		g.classes = fixtureRoster()
		f := g.classes[0]
		f.hp, f.mp, f.pAtk, f.pDef, f.pSpeed, f.reach, f.mods = 100, 100, 50, 50, 450, 60, g.mods
		g.classes[0] = f
		g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
		g.defs = itemDefs{57: {slot: -1, stackable: true}, 6101: {slot: 6, kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}}
		g.npcs = cells{cellID(site): {mob}}
		g.mobiles = []*npc{mob}
		g.restart.towns = map[string][]point{"talking_island_town": {town}}
		w := &worldTrio{g: g}
		must(w.open(ctx, []trioID{id}))
		s := w.members[0]
		if s.qaPilot || !s.worldBot || !s.ownsSessionCharacter() || s.base().level != 1 {
			t.Fatal("wrong session")
		}
		return w, s, &huntingParty{members: w.members, home: field, origin: field}
	}
	w, s, p := login()
	helmet := s.itemObject(6101)
	if helmet <= 0 || s.health <= 0 || position(s.selected) != field {
		t.Fatal("missing initial fighter state")
	}
	check := func(stage string) {
		t.Helper()
		var xp int64
		var sp, count int32
		var hp float64
		must(reader.QueryRowContext(ctx, `SELECT xp,sp,current_hp,
 (SELECT count(*) FROM interlude_items WHERE character_id=c.object_id)
 FROM interlude_characters c WHERE object_id=$1 AND owner_name=$2`, id.id, id.user).Scan(&xp, &sp, &hp, &count))
		b := s.bag()
		if xp != 50 || sp != 5 || s.selected.Xp != xp || s.selected.Sp != sp || hp != s.health || count != 1 || len(b) != 1 || b[0].ObjectID != helmet || b[0].EquippedSlot != 6 || b[0].Quantity != 1 || b[0].ItemID != 6101 {
			t.Fatalf("%s XP=%d SP=%d HP=%v inventory rows=%d", stage, xp, sp, hp, count)
		}
	}
	check("initial")
	// Fix only the hit rolls. The NPC must acquire hate on its own and land
	// a lethal counter. End the session before the next party recovery step.
	s.combatRoll = func(n int32) int32 { return n / 4 }
	now := time.Now()
	must(p.pulse(now))
	if len(s.pending) == 0 {
		t.Fatal("no field engagement")
	}
	for i := 1; i <= 30 && s.health > 0; i++ {
		must(s.tick(now.Add(time.Duration(i) * 200 * time.Millisecond)))
	}
	if s.health != 0 || mob.hp <= 0 || mob.hp >= mob.maxHP || s.actor.here.Load() != nil {
		t.Fatal("no lethal retaliation", s.health, mob.hp)
	}
	must(w.close())
	for i := 0; i < 2; i++ {
		w, s, p = login()
		if s.ownsCharacter() || s.health != 0 || s.actor.here.Load() != nil || position(s.selected) != field {
			t.Fatal("corpse not restored", i)
		}
		check("dead login")
		must(s.processAt(ctx, packet{4}.ints(mob.id, 0, 0, 0).bytes(0), time.Now()))
		if s.target != 0 || s.auto != nil || len(s.pending) != 0 {
			t.Fatal("dead fighter engaged")
		}
		if i == 0 {
			must(w.close())
		}
	}
	must(p.pulse(time.Now()))
	arrived := position(s.selected)
	if s.health != s.base().hp*.65 || !s.ownsCharacter() || distance3(arrived, town) > 75 {
		t.Fatal("town revival failed", arrived, s.health)
	}
	must(s.process(ctx, packet{0x6d}.ints(0)))
	if position(s.selected) != arrived || s.health != s.base().hp*.65 {
		t.Fatal("duplicate restart applied")
	}
	must(w.close())
	var persisted point
	must(reader.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=$1", id.id).Scan(&persisted.x, &persisted.y, &persisted.z))
	if persisted != arrived || persisted.z != town.z+5 {
		t.Fatal("town not saved", arrived, persisted)
	}
	w, s, _ = login()
	defer func() { must(w.close()) }()
	floor, ok := geo.entrySurface(arrived)
	if !ok || position(s.selected) != (point{arrived.x, arrived.y, floor.z}) || !s.ownsCharacter() || s.health != s.base().hp*.65 {
		t.Fatal("invalid town reentry", position(s.selected), s.health)
	}
	check("town login")
	t.Logf("fighter=%d lethal retaliation, two dead logins, town=%v hp=%v XP=50 SP=5 helmet=%d retained", id.id, arrived, s.health, helmet)
}
