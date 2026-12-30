package interlude

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkServitorRestart(t *testing.T, p gamePack) {
	if p.gludio == nil {
		t.Fatal("missing summon pack")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login := func(conn *sql.DB, user string) *play {
		t.Helper()
		g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
		s := &play{ctx: ctx, user: user, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		return s
	}
	if user := os.Getenv("LW_SERVITOR_RESTART"); user != "" {
		conn, err := sql.Open("pgx", os.Getenv("TEST_QUEST404_DB"))
		must(err)
		defer func() { must(conn.Close()) }()
		s := login(conn, user)
		defer s.leave()
		if !s.pet.servitor() || s.pet.template.summon.ID != 1111 || s.companion.hp != 43 || s.companion.mp != 17 || len(s.companion.boons) != 11 || s.companion.boons[1077].level != 130 || time.Until(s.companion.boons[1077].until) < 80*time.Second {
			t.Fatal("cold process lost active summon")
		}
		must(s.process(ctx, packet{0x46}))
		return
	}
	_, open, db, c := quest404Database(t)
	runSQL := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	pos := p.classes[0].points[0]
	runSQL("UPDATE interlude_characters SET xp=$2,class_id=14,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, p.experience.ToLevel[60], pos.x, pos.y, pos.z)
	runSQL("INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1111,1),($1,1225,1)", c.id)
	s := login(open(), c.owner)
	defer func() { s.leave() }()
	spawn := func(id int32) {
		t.Helper()
		spec := p.gludio.bySkill[[2]int32{id, 1}]
		if spec == nil {
			t.Fatal("missing summon", id)
		}
		must(s.spawnCompanion(&spec.template, 0, time.Now()))
	}
	restart := func() {
		t.Helper()
		must(s.process(ctx, packet{0x46}))
		if s.pet.id != 0 || len(s.pausedServitors) > 0 {
			t.Fatal("leaked across selection")
		}
		s = login(open(), c.owner)
		var n int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&n))
		if n != 0 {
			t.Fatal("unclaimed", n)
		}
	}
	spawn(1111)
	now := time.Now()
	s.companion.hp, s.companion.mp = 43, 17
	s.companion.expires = now.Add(170 * time.Second)
	s.companion.upkeep = now.Add(35 * time.Second)
	s.applyServitor(1346, now)
	s.companion.boons = map[int32]herbEffect{}
	for _, key := range [][2]int32{{1077, 130}, {1085, 141}, {1086, 2}, {1182, 3}, {1189, 3}, {1191, 3}, {1036, 2}, {1059, 3}, {1087, 3}, {1240, 3}, {1242, 3}} {
		h := s.game.effectCatalog()[key]
		if h.id != key[0] || h.level != key[1] {
			t.Fatal("catalog", key, h)
		}
		h.until = now.Add(87 * time.Second)
		s.companion.boons[h.id] = h
	}
	expected := s.companion.boons
	s.startReuse(1111, 1, now, 600000)
	runSQL("ALTER TABLE interlude_skill_state ADD CONSTRAINT test_reject_servitor CHECK (skills = '[]'::jsonb) NOT VALID")
	if err := s.process(ctx, packet{0x46}); err == nil || s.pet.id == 0 || len(s.companion.boons) != 11 {
		t.Fatal("failed save")
	}
	runSQL("ALTER TABLE interlude_skill_state DROP CONSTRAINT test_reject_servitor")
	must(s.process(ctx, packet{0x46}))
	// A legacy decoder must not apply servitor effects to the character or
	// overwrite the original summon cooldown.
	var raw []byte
	must(db.QueryRowContext(ctx, "SELECT skills FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&raw))
	var legacy []struct {
		skillStamp
		Seconds int32
	}
	must(json.Unmarshal(raw, &legacy))
	if len(legacy) != 2 || legacy[0].ReuseMS != 600000 || legacy[1].Seconds != 0 || legacy[1].ReuseMS != 0 {
		t.Fatal("legacy state", legacy)
	}
	// Roll back the DELETE when validation fails after staging the servitor.
	runSQL(`UPDATE interlude_skill_state SET skills=skills || '[{"ID":0}]'::jsonb WHERE character_id=$1`, c.id)
	failed := &play{game: s.game, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
	must(failed.list(ctx))
	failed.selected = &failed.chars[0]
	if err := failed.restoreSkillState(ctx, time.Now()); err == nil || len(failed.pausedServitors) > 0 || len(failed.skillReuse) > 0 {
		t.Fatal("partial claim")
	}
	var count int
	must(db.QueryRowContext(ctx, "SELECT jsonb_array_length(skills) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&count))
	if count != 3 {
		t.Fatal("lost claim", count)
	}
	runSQL("UPDATE interlude_skill_state SET skills=(skills - 2) || (skills -> 1) WHERE character_id=$1", c.id)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCareerWorld$/^training$/^servitorRestart$")
	cmd.Env = append(os.Environ(), "LW_SERVITOR_RESTART="+c.owner)
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cold restart: %v %s", err, log)
	}
	s = login(open(), c.owner)
	for iteration := range 2 {
		if iteration != 0 {
			restart()
		}
		if !s.pet.servitor() || s.pet.template.summon.ID != 1111 || s.companion.hp != 43 || s.companion.mp != 17 || s.servitorEffect(time.Now()) != 1346 || len(s.companion.boons) != 11 || len(s.boosts) != 0 || !s.skillReuse[1111].After(now) {
			t.Fatal("restore", s.pet.id, s.companion.hp, s.companion.mp, len(s.companion.boons), s.skillReuse)
		}
		check := func(end time.Time, sec time.Duration) {
			t.Helper()
			if left := time.Until(end); left > sec*time.Second || left < (sec-8)*time.Second {
				t.Fatal("duration", left, sec)
			}
		}
		check(s.companion.expires, 170)
		check(s.companion.upkeep, 35)
		for id, h := range expected {
			got := s.companion.boons[id]
			if got.level != h.level || got.amount != h.amount || got.group != h.group {
				t.Fatal("effect", id, got)
			}
			check(got.until, 87)
		}
	}
	must(s.dismissPet())
	restart()
	if s.pet.id != 0 {
		t.Fatal("recalled servitor respawned")
	}
	spawn(1225)
	if len(s.companion.boons) != 0 || s.companion.blessing.id != 0 {
		t.Fatal("different summon")
	}
	must(s.dismissPet())
	s.activeSlot = 1
	spawn(1111)
	if len(s.companion.boons) != 0 {
		t.Fatal("different class slot")
	}
	must(s.dismissPet())
	s.activeSlot = 0
	spawn(1111)
	if len(s.companion.boons) != 11 || s.companion.hp == 43 {
		t.Fatal("recalled effects or vitals")
	}
	s.expireServitor(time.Now().Add(90 * time.Second))
	restart()
	if !s.pet.servitor() || len(s.companion.boons) != 0 || s.companion.blessing.id != 1346 {
		t.Fatal("expired effects")
	}
	s.damageCompanion(s.companion.hp)
	restart()
	if s.pet.id != 0 {
		t.Fatal("dead summon restored")
	}
	spawn(1111)
	if len(s.companion.boons) != 0 || s.companion.blessing.id != 0 {
		t.Fatal("dead effects restored")
	}
}

func TestServitorInvalidState(t *testing.T) {
	s := boonOwner(t, shieldSkill(1086))
	s.game.gludio = &castleMap{}
	s.game.gludio.Powers = map[int32]map[uint32]*companionPower{14111: {
		4378: {ID: 4378, Rank: 1, AbnormalTime: 20},
		4711: {ID: 4711, Rank: 2, AbnormalTime: 10},
	}}
	now := time.Unix(100, 0)
	w := s.pet.template.summon
	w.ID, w.Rank, w.NPCID = 1111, 1, 14111
	s.companion.reflect = now.Add(18 * time.Second)
	s.companion.defend = now.Add(9 * time.Second)
	row := s.snapshotServitor(now, false)
	v := row.Servitor
	if v == nil || len(v.Effects) != 2 || v.LifeMS != 0 {
		t.Fatal("self buffs")
	}
	v.Effects = append(v.Effects, servitorEffectRow{1346, 1, 301}, servitorEffectRow{1347, 1, 0}, servitorEffectRow{1077, 999, 1}, servitorEffectRow{4378, 1, 21})
	s.rememberServitor(row)
	s.companion = siegeCompanion{hp: 100}
	future := now.Add(24 * time.Hour)
	s.restoreServitorEffects(future)
	if len(s.pausedServitors) != 0 || s.companion.blessing.id != 0 || len(s.companion.boons) != 0 || !s.companion.reflect.Equal(future.Add(18*time.Second)) || !s.companion.defend.Equal(future.Add(9*time.Second)) {
		t.Fatal("invalid or unpaused effect")
	}
	s.companion = siegeCompanion{}
	s.restoreServitorEffects(future)
	if !s.companion.defend.IsZero() || !s.companion.reflect.IsZero() {
		t.Fatal("duplicate claim")
	}
	s.pet = petView{}
	for _, id := range []int32{1111, 1225, 1331} {
		s.rememberServitor(savedSkill{skillStamp: skillStamp{ID: id, Rank: 1}, Servitor: &savedServitor{HP: 50, LifeMS: 9000}})
	}
	if err := s.resumeServitor(future); err != nil || s.pet.id != 0 {
		t.Fatal("ambiguous active summons", err)
	}
	for _, r := range s.pausedServitors {
		if r.Servitor.LifeMS != 0 {
			t.Fatal("stale vitals")
		}
	}
}
