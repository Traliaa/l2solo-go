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

// The third service fighter has not hunted in the preceding ROSTER tests.
// Count deaths of a single spawn, never reset it or reissue a hit manually.
func TestBotHuntSavePostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_HUNT_SAVE_DB")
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
 FROM world_one_trio_ready r JOIN interlude_characters c ON c.object_id=r.actor WHERE r.slot=3`).Scan(&id.user, &id.id, &id.name, &id.class, &field.x, &field.y, &field.z))
	if id.user != "world1_trio_3" || id.class != 0 {
		t.Fatal("expected ordinary third fighter")
	}
	geo, err := parseRegion(flatMap(-3104))
	must(err)
	site := field
	site.x += 20
	mob := &npc{id: 810042, point: site, hp: 10, maxHP: 10, respawn: 3 * time.Second, data: &npcData{Type: "Monster", Level: 1}}
	mob.data.Stats.Defence.Physical = 50
	mob.data.Stats.Defence.Magic = 50
	mob.data.Reward.XP, mob.data.Reward.SP = 29, 2
	login := func(fighter trioID) (*worldTrio, *play) {
		t.Helper()
		db := open()
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, autoLoot: true, reference: midnight(time.Now())}
		g.server.ID = 1
		g.geo = geo
		g.mods = &statMods{}
		g.classes = fixtureRoster()
		f := g.classes[0]
		f.hp, f.mp, f.pAtk, f.pDef, f.pSpeed, f.reach, f.mods = 100, 100, 50, 50, 450, 60, g.mods
		// Existing starter XP thresholds and level-gain fixtures.
		f.curve = &experienceData{Max: 4, ToLevel: []int64{0, 0, 68, 363}}
		f.gains = map[int]levelGain{2: {HP: 120, MP: 150}, 3: {HP: 130, MP: 160}}
		g.classes[0] = f
		g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
		g.defs = itemDefs{6101: {slot: 6, kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}}
		g.npcs = cells{cellID(site): {mob}}
		g.mobiles = []*npc{mob}
		w := &worldTrio{g: g}
		must(w.open(ctx, []trioID{fighter}))
		w.organize()
		s := w.members[0]
		if s.qaPilot || !s.worldBot || !s.ownsCharacter() || len(w.parties) != 1 {
			t.Fatal("wrong session")
		}
		return w, s
	}
	w, s := login(id)
	if s.base().level != 1 || s.selected.Xp != 0 || s.selected.Sp != 0 {
		t.Fatal("expected zero-XP starter")
	}
	now := time.Now()
	kills, respawns := 0, 0
	check := func() {
		t.Helper()
		var xp int64
		var sp int32
		must(reader.QueryRowContext(ctx, "SELECT xp,sp FROM interlude_characters WHERE owner_name=$1 AND object_id=$2", id.user, id.id).Scan(&xp, &sp))
		if xp != int64(kills)*29 || sp != int32(kills)*2 {
			t.Fatalf("after %d kills: XP=%d SP=%d", kills, xp, sp)
		}
	}
	for i := 0; i < 200 && kills < 4; i++ {
		alive := mob.hp > 0
		deadline := mob.revive
		must(w.partyTick(now))
		if !alive && mob.hp > 0 {
			if deadline.IsZero() || now.Before(deadline) {
				t.Fatal("early respawn")
			}
			respawns++
		}
		if alive && mob.hp == 0 {
			kills++
			check()
			if kills == 3 {
				// Close after the lethal tick commits, before the next updateLife
				// consumes the award. The level-up refill must survive this boundary.
				if s.selected.Xp != 58 || s.visualLevel != 1 || s.health != 100 || s.mp != 100 {
					t.Fatal("missed the pre-update boundary", s.selected.Xp, s.visualLevel, s.health, s.mp)
				}
				prior := s.selected
				must(w.close())
				if prior.Xp != 58 || prior.Sp != 4 {
					t.Fatal("saving rewrote session progress")
				}
				w, s = login(id)
				if s.selected.Xp != 87 || s.selected.Sp != 6 || s.base().level != 2 || s.health != s.base().hp || float64(s.mp)+s.mpPart != s.base().mp {
					t.Fatalf("third kill reentry level=%d XP=%d SP=%d HP=%v/%v MP=%v/%v", s.base().level, s.selected.Xp, s.selected.Sp, s.health, s.base().hp, float64(s.mp)+s.mpPart, s.base().mp)
				}
			}
		}
		now = now.Add(200 * time.Millisecond)
	}
	if kills != 4 || respawns != 3 {
		t.Fatal("hunt stalled", kills, respawns)
	}
	must(w.partyTick(now))
	must(w.close())
	w, s = login(id)
	check()
	if s.selected.Xp != 116 || s.selected.Sp != 8 || s.base().level != 2 {
		t.Fatal("final progress", s.selected.Xp, s.selected.Sp, s.base().level)
	}
	t.Logf("actor=%d kills=%d respawns=%d level=%d XP=%d SP=%d HP=%v MP=%v", id.id, kills, respawns, s.base().level, s.selected.Xp, s.selected.Sp, s.health, float64(s.mp)+s.mpPart)
	must(w.close())

	// A second fighter earned 50 XP in the interrupted-loot test. Let the
	// regular updateLife process his next kill, without disconnecting first.
	var other trioID
	must(reader.QueryRowContext(ctx, "SELECT username,actor,name,profession FROM world_one_trio_ready WHERE slot=2").Scan(&other.user, &other.id, &other.name, &other.class))
	w, s = login(other)
	if s.selected.Xp != 50 || s.base().level != 1 {
		t.Fatal("missing control fighter")
	}
	for i := 0; i < 120 && s.base().level == 1; i++ {
		now = now.Add(200 * time.Millisecond)
		must(w.partyTick(now))
	}
	if s.base().level != 2 || s.selected.Xp != 79 || s.selected.Sp != 7 || s.health != 120 || s.mp != 150 {
		t.Fatal("ordinary level-up", s.selected.Xp, s.selected.Sp, s.health, s.mp)
	}
	// Use the normal damage handler to isolate a wound after the level
	// was consumed. Closing twice cannot apply that level-up again.
	s.takeDamageAt(10, now)
	must(w.close())
	for i := 0; i < 2; i++ {
		w, s = login(other)
		if s.health != 110 || s.mp != 150 || s.selected.Xp != 79 || s.selected.Sp != 7 {
			t.Fatal("repeated level-up", i, s.health, s.mp, s.selected.Xp, s.selected.Sp)
		}
		must(w.close())
	}
	t.Log("control level 2 normal refill 120/150, wounded HP 110 retained across two entries")
}
