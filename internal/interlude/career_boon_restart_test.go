package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Exercise the actual character selection and PostgreSQL claim on a recipient
// without learned spells. A fresh game has no cached effects or previous actor.
func checkBoonRestart(t *testing.T, p gamePack) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pos := p.classes[0].points[0]
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, pos.x, pos.y, pos.z)
	must(err)
	login := func() *play {
		conn := open()
		g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
		s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		return s
	}
	count := func(want int) {
		t.Helper()
		var n int
		must(db.QueryRowContext(ctx, "SELECT COALESCE(sum(jsonb_array_length(skills)),0) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&n))
		if n != want {
			t.Fatalf("saved rows %d want %d", n, want)
		}
	}
	s := login()
	defer func() { s.leave() }()
	restart := func(n int) {
		t.Helper()
		must(s.process(ctx, packet{0x46}))
		if s.selected != nil || len(s.boosts) != 0 {
			t.Fatal("session retained effects")
		}
		count(n)
		s = login()
		count(0)
	}
	stats := func() [8]float64 {
		v, _, _ := s.attributes()
		return [8]float64{float64(v.mDef), float64(v.mAtk), float64(v.crit), float64(v.mSpeed), float64(v.pSpeed), float64(v.evasion), float64(v.accuracy), v.traits.criticalDamage}
	}
	base := stats()
	ids := []int32{1036, 1059, 1077, 1085, 1086, 1087, 1182, 1189, 1191, 1240, 1242}
	for rank := int32(1); rank <= 3; rank++ {
		now := time.Now()
		expected := map[int32]herbEffect{}
		for _, id := range ids {
			lv := min(rank, secondBoon(id).ranks)
			h, ok := s.game.effectCatalog()[[2]int32{id, lv}]
			if !ok || h.duration != 20*time.Minute {
				t.Fatal("definition", id, lv)
			}
			h.until = now.Add(137 * time.Second)
			if !s.applyModifier(now, h) {
				t.Fatal("apply", id)
			}
			expected[id] = h
		}
		boosted := stats()
		if boosted == base {
			t.Fatal("no bonus")
		}
		for range 2 {
			restart(len(ids))
			if len(s.boosts) != len(ids) || stats() != boosted {
				t.Fatal("lost or doubled", s.boosts, stats(), boosted)
			}
			for id, want := range expected {
				got := s.boosts[id]
				remaining := time.Until(got.until)
				if remaining > 137*time.Second || remaining < 130*time.Second || got.level != want.level || got.group != want.group || got.amount != want.amount || got.priority != want.priority || got.stat != want.stat || got.magicLevel != want.magicLevel {
					t.Fatal(id, remaining, got, want)
				}
			}
		}
		if rank == 2 {
			s.dispelArea(areaImpact{spell: &attackSkill{id: 4177}}, nil)
		} else {
			var end time.Time
			for _, h := range s.boosts {
				if h.until.After(end) {
					end = h.until
				}
			}
			if s.expireBoosts(end.Add(-time.Nanosecond)) || !s.expireBoosts(end) {
				t.Fatal("expiry boundary")
			}
		}
		restart(0)
		if len(s.boosts) != 0 || stats() != base {
			t.Fatal("returned after removal", s.boosts)
		}
	}
}
