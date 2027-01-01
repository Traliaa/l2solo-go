package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBotPotionPhase(t *testing.T) {
	now := time.Unix(100, 0)
	p := potionEffect{Power: 8, Ticks: 3, Seconds: 14, Reuse: 9000}
	g := &Game{}
	g.defs = itemDefs{1060: {potion: &p}}
	s := &play{game: g, worldBot: true}
	s.health = 1
	s.potion = p
	s.potion.next = now.Add(p.period())
	s.potion.until = now.Add(14 * time.Second)
	s.startReuse(2031, 1, now, p.Reuse)
	at := now.Add(13100 * time.Millisecond)
	s.healOverTime(at, 500)
	rows, _ := s.snapshotSkills(at)
	later := at.Add(time.Hour)
	r := &play{game: g, worldBot: true}
	r.health = s.health
	if err := r.resumeSkills(rows, later); err != nil {
		t.Fatal(err)
	}
	r.healOverTime(later, 500)
	if r.health != s.health {
		t.Fatal("offline heal")
	}
	s.healOverTime(at.Add(time.Second), 500)
	r.healOverTime(later.Add(time.Second), 500)
	if s.health != r.health {
		t.Fatalf("last tick lost: uninterrupted %.6f, restored %.6f", s.health, r.health)
	}
}

func TestBotPotionLegacy(t *testing.T) {
	now := time.Unix(100, 0)
	p := potionEffect{Power: 8, Ticks: 3, Seconds: 14, Reuse: 9000}
	g := &Game{}
	g.defs = itemDefs{1060: {potion: &p}}
	s := &play{game: g}
	s.health = 1
	s.potion = p
	s.potion.next = now.Add(886 * time.Millisecond)
	s.potion.until = now.Add(900 * time.Millisecond)
	rows, _ := s.snapshotSkills(now)
	const legacy = `[{"ID":2031,"Rank":1,"ReuseMS":0,"EndMS":0,"Seconds":1}]`
	b, err := json.Marshal(rows)
	if err != nil || string(b) != legacy {
		t.Fatal("player snapshot changed", string(b), err)
	}
	var old []savedSkill
	if err := json.Unmarshal([]byte(legacy), &old); err != nil {
		t.Fatal(err)
	}
	for _, bot := range []bool{false, true} {
		r := &play{game: g, worldBot: bot}
		if err := r.resumeSkills(old, now); err != nil {
			t.Fatal(err)
		}
		if !r.potion.next.Equal(now.Add(p.period())) || !r.potion.until.Equal(now.Add(time.Second)) {
			t.Fatal("legacy phase changed", bot, r.potion)
		}
	}
}

func TestBotPotionPostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_POTION_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() *sql.DB {
		db, err := sql.Open("pgx", raw)
		must(err)
		t.Cleanup(func() { must(db.Close()) })
		return db
	}
	db := open()
	c := characterKey{owner: fmt.Sprintf("save_%d", time.Now().UnixNano())}
	name := fmt.Sprintf("Q%x", time.Now().UnixNano()&0xfffffffffff)
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", c.owner)
	must(err)
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, err := db.ExecContext(cleanup, "DELETE FROM interlude_characters WHERE owner_name=$1", c.owner)
		must(err)
		_, err = db.ExecContext(cleanup, "DELETE FROM player_accounts WHERE username=$1", c.owner)
		must(err)
	})
	g := &Game{db: db, q: storage.New(db), autoLoot: true}
	g.classes = fixtureRoster()
	g.kits = map[int32]json.RawMessage{10: json.RawMessage("[]")}
	g.server.ID = 1
	g.reference = midnight(time.Now())
	g.mods = &statMods{}
	f := g.classes[10]
	f.points = []point{{-71354, 258267, -3104}}
	f.hp, f.mp, f.mods = 500, 100, g.mods
	g.classes[10] = f
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 1060: {slot: -1, stackable: true, potion: &potionEffect{Power: 8, Ticks: 3, Seconds: 14, Reuse: 9000}}}
	create := &play{game: g, user: c.owner, ctx: ctx, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(create.create(ctx, packet{}.text(name).ints(0, 0, 10).zero(24).ints(0, 0, 0)))
	if len(create.chars) != 1 || create.chars[0].Name != name {
		t.Fatal("starter creation failed")
	}
	c.id = create.chars[0].ObjectID
	login := func() *play {
		s := &play{game: g, user: c.owner, ctx: ctx, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		return s
	}
	s := login()
	now := time.Now()
	if s.count(1060) != 0 || s.count(57) != 0 || s.selected.Sp != 0 || s.selected.Xp != 0 {
		t.Fatal("expected an empty start")
	}
	mob := &npc{id: 810000, point: position(s.selected), hp: 10, maxHP: 10, respawn: 3 * time.Second, data: &npcData{Type: "Monster", Level: 1}}
	mob.data.Reward.XP, mob.data.Reward.SP = 50, 5
	mob.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 1060, Min: 2, Max: 2, Chance: 100}}}}
	must(s.land(mob, now, mob.hp))
	must(s.autoCollect(now))
	if s.count(1060) != 2 {
		t.Fatal("missing kill loot", s.count(1060))
	}
	s.takeDamageAt(200, now)
	s.setMana(12.75)
	must(s.drink(ctx, s.findItem(1060), now))
	at := now.Add(13100 * time.Millisecond)
	s.healOverTime(at, s.base().hp)
	hp := s.health
	must(s.saveSkillState(ctx, at))
	s.leave()
	g.db = open()
	g.q = storage.New(g.db)
	r := login()
	if r.count(1060) != 1 || r.health != hp || float64(r.mp)+r.mpPart != 12.75 || r.selected.Sp != 5 || r.selected.Xp != 50 {
		t.Fatal("inventory or vitals", r.health, r.mp, r.mpPart, r.count(1060), r.selected.Sp)
	}
	if r.potion.until.Sub(r.potion.next) != 14*time.Millisecond {
		t.Fatal("first phase", r.potion)
	}
	must(r.saveSkillState(ctx, r.potion.until.Add(-450*time.Millisecond)))
	r.leave()
	g.db = open()
	g.q = storage.New(g.db)
	last := login()
	defer last.leave()
	if last.potion.until.Sub(last.potion.next) != 14*time.Millisecond || last.count(1060) != 1 || last.selected.Sp != 5 || last.selected.Xp != 50 {
		t.Fatal("second restore", last.potion)
	}
	next, end := last.potion.next, last.potion.until
	last.healOverTime(next.Add(-time.Nanosecond), last.base().hp)
	if last.health != hp {
		t.Fatal("early healing")
	}
	last.healOverTime(next, last.base().hp)
	healed := last.health
	last.healOverTime(end, last.base().hp)
	if healed <= hp || last.health != healed {
		t.Fatal("lost or doubled healing after database reentry")
	}
	var n int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&n))
	if n != 0 {
		t.Fatal("state not consumed")
	}
}
