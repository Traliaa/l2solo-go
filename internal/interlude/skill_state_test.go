package interlude

import (
	"bytes"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestSavedSkillThresholds(t *testing.T) {
	now := time.Unix(100, 0)
	s := &play{}
	s.health = 10
	s.startReuse(10, 1, now, 1000)
	s.startReuse(11, 2, now, 1001)
	s.startReuse(12, 3, now, 1002)
	s.startReuse(13, 4, now, 6000)
	s.stances = []activeStance{{id: 99, rank: 1}}
	s.boosts = map[int32]herbEffect{1: {id: 1, level: 2, until: now}}
	rows, _ := s.snapshotSkills(now)
	if len(rows) != 3 || len(s.skillReuse) != 4 {
		t.Fatal(rows)
	}
	later := now.Add(991 * time.Millisecond)
	g := &Game{}
	g.classes = roster{0: {skills: []skillDefinition{{ID: 11, DisplayLevel: 2}, {ID: 12, DisplayLevel: 3}, {ID: 13, DisplayLevel: 4}}}}
	r := &play{game: g}
	if err := r.resumeSkills(rows, later); err != nil {
		t.Fatal(err)
	}
	if got := r.coolTimes(later); !bytes.Equal(got, packet{0xc1}.ints(2, 12, 3, 1, 1, 13, 4, 6, 5)) {
		t.Fatalf("%x", got)
	}
	if len(r.skillReuse) != 2 || !r.skillReuse[12].Equal(later.Add(11*time.Millisecond)) {
		t.Fatal(r.skillReuse)
	}
	if got := r.coolTimes(now.Add(6 * time.Second)); !bytes.Equal(got, packet{0xc1}.ints(0)) {
		t.Fatal(got)
	}
}

func TestSavedHealingPotion(t *testing.T) {
	now := time.Unix(100, 0)
	p := potionEffect{Power: 8, Ticks: 3, Seconds: 15, Reuse: 10000}
	g := &Game{}
	g.defs = itemDefs{1060: {potion: &p}}
	s := &play{game: g}
	s.health = 1
	s.potion = p
	s.potion.next = now.Add(p.period())
	s.potion.until = now.Add(15 * time.Second)
	s.startReuse(2031, 1, now, p.Reuse)
	rows, _ := s.snapshotSkills(now.Add(4100 * time.Millisecond))
	if len(rows) != 1 || rows[0].Seconds != 11 {
		t.Fatal(rows)
	}
	for _, delay := range []time.Duration{6 * time.Second, 24 * time.Hour} {
		later := now.Add(delay)
		r := &play{game: g}
		r.health = 1
		if err := r.resumeSkills(rows, later); err != nil {
			t.Fatal(err)
		}
		if later.Before(r.potion.ready) != (delay < 10*time.Second) || r.potion.until.Sub(later) != 11*time.Second {
			t.Fatal(r.potion)
		}
		r.healOverTime(later, 100)
		if r.health != 1 {
			t.Fatal("offline heal")
		}
		r.healOverTime(later.Add(p.period()), 100)
		if r.health <= 1 {
			t.Fatal("no tick")
		}
	}
	s.health = 0
	rows, _ = s.snapshotSkills(now)
	if len(rows) != 1 || rows[0].Seconds != 0 {
		t.Fatal("dead character", rows)
	}
}

func TestSavedWorld(t *testing.T) {
	if os.Getenv("TEST_QUEST404_DB") == "" || os.Getenv("TEST_CT0_0127") == "" {
		t.Skip("requires disposable PostgreSQL and CT0 pack")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	ctx, _, db, c := quest404Database(t)
	q := storage.New(db)
	if ok, e := q.SkillStateAccess(ctx); e != nil || !ok {
		t.Fatal(e)
	}
	g := &Game{gamePack: p, db: db, q: q, reference: time.Now()}
	s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
	defer s.leave()
	must(s.list(ctx))
	enter := func() {
		s.selected = &s.chars[0]
		must(s.process(ctx, packet{3}))
	}
	enter()
	now := time.Now()
	for _, id := range []int32{1040, 1164} {
		h, ok := g.effectCatalog()[[2]int32{id, 1}]
		if !ok {
			t.Fatalf("missing modifier %d", id)
		}
		h.until = now.Add(h.duration)
		s.applyModifier(now, h)
	}
	var herb int32
	for _, h := range g.effectCatalog() {
		if h.group == "" && h.duration >= 25*time.Second {
			herb = h.id
			h.until = now.Add(h.duration)
			s.boosts[h.id] = h
			break
		}
	}
	if herb == 0 {
		t.Fatal("no timed herb")
	}
	s.startReuse(1040, 1, now, 12000)
	s.startReuse(1216, 1, now, 9000)
	must(s.process(ctx, packet{0x46}))
	if s.selected != nil || len(s.boosts) != 0 {
		t.Fatal("state leaked across restart")
	}
	other := &play{user: "wrong_owner", game: g, selected: &s.chars[0]}
	must(other.restoreSkillState(ctx, now))
	if len(other.boosts)+len(other.skillReuse) != 0 {
		t.Fatal("foreign claim")
	}
	enter()
	must(s.process(ctx, packet{0x9d}))
	for _, id := range []int32{1040, 1164, herb} {
		h := s.boosts[id]
		if h.id != id || h.amount <= 0 || h.until.Before(now.Add(h.duration-time.Second)) {
			t.Fatal("lost effect", id, h)
		}
	}
	if s.boosts[1164].amount >= 1 || s.boosts[1040].amount <= 1 {
		t.Fatal("modifier direction")
	}
	if len(s.timestamps) != 2 || s.skillReuse[1216].UnixMilli() != now.UnixMilli()+9000 {
		t.Fatal(s.timestamps)
	}
	w := &attackSkill{id: 1040}
	if s.canCastModifier(now, template{mSpeed: 333}, w) || !s.canCastModifier(now.Add(12*time.Second), template{mSpeed: 333}, w) {
		t.Fatal("cast gate")
	}
	other.user = c.owner
	must(other.restoreSkillState(ctx, now))
	if len(other.boosts)+len(other.skillReuse) != 0 {
		t.Fatal("duplicate claim")
	}
	must(s.saveSkillState(ctx, now.Add(time.Second)))
	must(other.restoreSkillState(ctx, now.Add(48*time.Hour)))
	if len(other.timestamps) != 0 || len(other.boosts) != 3 {
		t.Fatal("offline clocks")
	}
	if !other.expireBoosts(now.Add(49*time.Hour)) || len(other.boosts) != 0 {
		t.Fatal("expiry")
	}
}
