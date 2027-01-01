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

// ROSTER rolls back its trial waves. Let the normal refresh allocate slot 4,
// then drive only the party selected by the scheduler for the mystic's area.
func TestBotMysticFieldPostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_FIELD_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL after ROSTER")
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
	db, err := sql.Open("pgx", raw)
	must(err)
	defer func() { must(db.Close()) }()
	var allocated int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM world_one_starters").Scan(&allocated))
	if allocated != 0 {
		t.Fatal("requires the fresh ROSTER allocator")
	}
	_, err = db.ExecContext(ctx, `UPDATE bot_profile SET revision=revision+1,settings=settings||'{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"4"}'::jsonb WHERE server_id=1`)
	must(err)
	home := point{-90875, 248162, -3570}
	// Both camps occupy 17_25. Preserve their different entry heights.
	terrain := flatMap(-3570)
	copy(terrain[len(terrain)/2:], flatMap(-3104))
	geo, err := parseRegion(terrain)
	must(err)
	// The attack starts outside Wind Strike range, inside the ordinary 900-unit pull.
	site := home
	site.x += 760
	mob := &npc{id: 810040, point: site, hp: 5, maxHP: 5, respawn: time.Minute, data: &npcData{Type: "Monster", Level: 1}}
	mob.data.Stats.Defence.Magic = 30
	mob.data.Stats.Defence.Physical = 50
	mob.data.Reward.XP, mob.data.Reward.SP = 50, 5
	login := func() (*worldTrio, *huntingParty, *play) {
		t.Helper()
		conn, err := db.Conn(ctx)
		must(err)
		t.Cleanup(func() { must(conn.Close()) })
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, autoLoot: true, reference: midnight(time.Now())}
		g.server.ID = 1
		g.geo = geo
		g.mods = &statMods{}
		g.classes = fixtureRoster()
		g.npcs = cells{cellID(site): {mob}}
		g.mobiles = []*npc{mob}
		g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]"), 10: json.RawMessage("[]")}
		// TestBotInterruptedLootPostgres left the first two fighters equipped.
		g.defs = itemDefs{57: {slot: -1, stackable: true}, 6101: {slot: 6, kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}}
		for _, id := range []int32{0, 10} {
			f := g.classes[id]
			f.hp, f.mp, f.pAtk, f.pDef, f.pSpeed, f.reach, f.mods = 100, 100, 50, 50, 450, 60, g.mods
			if id == 10 {
				f.points = []point{home}
				f.magic, f.mAtk, f.mSpeed = 30, 30, 333
				// Starter template, same rank and costs as TestMysticCapturedMonster.
				wind := &attackSkill{id: 1177, rank: 1, magicLevel: 1, hit: 4000, reuse: 6000, initial: 2, cost: 7, power: 12, reach: 600, escape: 1100, element: 2, elementPower: 20}
				f.skills = []skillDefinition{{ID: 1177, DisplayID: 1177, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "ONE", Attack: wind}}
			}
			g.classes[id] = f
		}
		w := &worldTrio{g: g, conn: conn}
		must(w.refresh(ctx))
		if len(w.members) != 4 {
			t.Fatalf("admitted %d of 4", len(w.members))
		}
		s := w.members[3]
		if s.user != "w1_starter_4" || s.qaPilot || !s.worldBot || !s.ownsCharacter() || s.selected.ClassID != 10 {
			t.Fatal("unexpected mystic identity")
		}
		for _, p := range w.parties {
			if len(p.members) == 1 && p.members[0] == s && p.origin == home {
				return w, p, s
			}
		}
		t.Fatal("no mystic field party")
		return nil, nil, nil
	}
	w, p, s := login()
	id := s.selected.ObjectID
	start := position(s.selected)
	mana := float64(s.mp) + s.mpPart
	if start != home || s.selected.Xp != 0 || s.selected.Sp != 0 || s.base().level != 1 || mana <= 0 {
		t.Fatal("invalid starter", start, s.selected.Xp, s.selected.Sp, s.base().level, mana)
	}
	now := time.Now()
	cast := false
	for i := 0; i < 80; i++ {
		at := now.Add(time.Duration(i) * 200 * time.Millisecond)
		// Once the AI starts casting, settle that cast with the session tick.
		// Stop before the idle party can order a return to the spawn.
		if len(s.pending) > 0 || mob.hp == 0 {
			must(s.tick(at))
		} else {
			must(p.pulse(at))
		}
		for _, h := range s.pending {
			if h.target == mob && h.spell != nil && h.spell.id == 1177 {
				cast = true
			}
		}
		if s.selected.Xp > 0 {
			break
		}
	}
	end := position(s.selected)
	spent := float64(s.mp) + s.mpPart
	if !cast || mob.hp != 0 || s.selected.Xp != 50 || s.selected.Sp != 5 || end == start || spent >= mana || spent <= 0 {
		t.Fatalf("field cast=%t mob=%d xp=%d sp=%d start=%v end=%v MP=%v -> %v", cast, mob.hp, s.selected.Xp, s.selected.Sp, start, end, mana, spent)
	}
	must(w.close())
	next, _, r := login()
	defer func() { must(next.close()) }()
	if r.selected.ObjectID != id || position(r.selected) != end || float64(r.mp)+r.mpPart != spent || r.selected.Xp != 50 || r.selected.Sp != 5 {
		t.Fatalf("reentry actor=%d at=%v MP=%v xp=%d sp=%d", r.selected.ObjectID, position(r.selected), float64(r.mp)+r.mpPart, r.selected.Xp, r.selected.Sp)
	}
	t.Logf("actor=%d class=10 level=1 Wind Strike, XP 0 -> 50 SP 0 -> 5 MP %v -> %v position %v -> %v, reentry matched", id, mana, spent, start, end)
}
