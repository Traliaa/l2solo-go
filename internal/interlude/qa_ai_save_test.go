package interlude

import (
	"encoding/json"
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

func TestBotPotionPostgres(t *testing.T) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := &Game{db: db, q: storage.New(db)}
	g.classes = fixtureRoster()
	g.kits = map[int32]json.RawMessage{10: json.RawMessage("[]")}
	g.server.ID = 1
	g.reference = midnight(time.Now())
	g.mods = &statMods{}
	f := g.classes[10]
	f.hp, f.mp, f.mods = 500, 100, g.mods
	g.classes[10] = f
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 1060: {slot: -1, stackable: true, potion: &potionEffect{Power: 8, Ticks: 3, Seconds: 14, Reuse: 9000}}}
	_, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1060,2)", c.id)
	must(err)
	login := func() *play {
		s := &play{game: g, user: c.owner, ctx: ctx, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		return s
	}
	s := login()
	now := time.Now()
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
	defer r.leave()
	if r.count(1060) != 1 || r.health != hp || float64(r.mp)+r.mpPart != 12.75 || r.selected.Sp != 17 {
		t.Fatal("inventory or vitals", r.health, r.mp, r.mpPart, r.count(1060), r.selected.Sp)
	}
	r.healOverTime(r.potion.until, r.base().hp)
	if r.health <= hp {
		t.Fatal("lost healing after database reentry")
	}
	var n int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&n))
	if n != 0 {
		t.Fatal("state not consumed")
	}
}
