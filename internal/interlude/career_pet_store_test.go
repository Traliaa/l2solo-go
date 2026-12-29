package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkPetRestart(t *testing.T, p gamePack) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	login := func(conn *sql.DB, user string) *play {
		ctx := t.Context()
		g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
		must(g.loadFallenPets(ctx))
		s := &play{ctx: ctx, user: user, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		t.Cleanup(func() { s.leave(); g.Close() })
		return s
	}
	if user := os.Getenv("LW_RESTART_OWNER"); user != "" {
		conn, err := sql.Open("pgx", os.Getenv("TEST_QUEST404_DB"))
		must(err)
		t.Cleanup(func() { must(conn.Close()) })
		s := login(conn, user)
		v := &s.career.pet
		if s.pet.id == 0 || fmt.Sprint(s.petControl) != os.Getenv("LW_RESTART_CONTROL") || v.xp.current != 167658 || v.hp != v.maxHP-7 || v.actor.here.Load().level != 16 || v.mp == 0 || v.fed == 0 {
			t.Fatal("cold start lost trained wolf", s.petControl, v)
		}
		if len(v.bag) != 1 || v.bag[0].ItemID != 2515 || v.bag[0].Quantity != 3 {
			t.Fatal("cold start lost pet bag")
		}
		control := s.petControl
		must(s.dismissPet())
		if err := s.loadBags(s.ctx); err != nil {
			t.Fatal(err)
		}
		item := s.findItem(collarID)
		if item == nil || item.def.petLevel != 16 || le.Uint16(bag{*item}.list(0)[29:]) != 16 {
			t.Fatal("inactive collar lost its displayed level")
		}
		must(s.process(s.ctx, packet{0x14}.ints(control, 0)))
		if v.xp.current != 167658 || v.hp != v.maxHP-7 {
			t.Fatal("reset after explicit dismissal")
		}
		must(s.damageDuelPet(nil, time.Now(), v.hp))
		if !s.petDead() {
			t.Fatal("expected death")
		}
		return
	}
	ctx, open, conn, c := quest404Database(t)
	a := p.classes[0].points[0]
	_, err := conn.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, a.x, a.y, a.z)
	must(err)
	s := login(open(), c.owner)
	must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, collarID, 1) }))
	control := s.findItem(collarID).ObjectID
	must(s.process(ctx, packet{0x14}.ints(control, 0)))
	if s.pet.id == 0 {
		t.Fatal("missing wolf")
	}
	v := &s.career.pet
	grant := func(xp int64, sp int32) error { return s.award([]share{{a: s.actor, xp: xp, sp: sp}}, false, nil) }
	s.pet.pos = position(s.selected)
	s.pet.pos.x += 1500
	must(grant(100, 10))
	s.pet.pos.x--
	must(grant(150000, 100))
	must(s.careerTick(time.Now()))
	owner := s.actor.progress.Load()
	if owner.Xp != 109600 || owner.Sp != 100 || v.xp.current != 167658 || v.hp != v.maxHP || v.actor.here.Load().level != 16 {
		t.Fatal("XP split", owner, v)
	}
	must(s.damageDuelPet(nil, time.Now(), 7))
	must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, 2515, 4) }))
	must(s.process(s.ctx, packet{0x8b}.ints(s.findItem(2515).ObjectID, 3)))
	// Force failure after the pet write, before the owner's reward commits.
	bad := &participant{id: -1, owner: c.owner}
	if s.award([]share{{a: s.actor, xp: 2000}, {a: bad, xp: 1}}, false, nil) == nil {
		t.Fatal("partial reward accepted")
	}
	s.leave()
	s.game.Close()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCareerWorld$/^petRestart$", "-test.v")
	cmd.Env = append(os.Environ(), "LW_RESTART_OWNER="+c.owner, fmt.Sprintf("LW_RESTART_CONTROL=%d", control))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("restart %v: %s", err, out)
	}
	back := login(open(), c.owner)
	if !back.petDead() || back.career.pet.xp.before != 167658 || back.petControl != control {
		t.Fatal("lost corpse or death penalty")
	}
	before := back.career.pet.xp
	must(back.award([]share{{a: back.actor, xp: 100, sp: 100}}, false, nil))
	if back.actor.progress.Load().Xp != 109673 || back.career.pet.xp != before {
		t.Fatal("dead wolf share")
	}
	until := back.career.pet.until
	back.leave()
	g := &Game{gamePack: p, db: conn, q: storage.New(conn)}
	must(g.loadFallenPets(t.Context()))
	g.decayOffline(t.Context(), until.Add(time.Second))
	var row int
	err = conn.QueryRowContext(t.Context(), "SELECT count(*) FROM interlude_profession_pets WHERE character_id=$1", c.id).Scan(&row)
	must(err)
	if row != 0 {
		t.Fatal("expired pet row survived")
	}
	fresh := login(open(), c.owner)
	if fresh.count(2515) != 4 {
		t.Fatal("lost items on offline decay", fresh.count(2515))
	}
	if fresh.pet.id != 0 || fresh.findItem(collarID) != nil {
		t.Fatal("expired collar restored")
	}
	must(fresh.exchange(func(ctx context.Context, q *storage.Queries) error { return fresh.give(ctx, q, 3500, 1) }))
	flute := fresh.findItem(3500)
	if flute == nil {
		t.Fatal("missing flute")
	}
	must(fresh.process(fresh.ctx, packet{0x14}.ints(flute.ObjectID, 0)))
	if fresh.pet.id == 0 {
		t.Fatal("missing hatchling")
	}
	start := fresh.career.pet.xp.current
	// A different session can finish a shared monster during a counterattack.
	otherConn := open()
	other := &play{ctx: t.Context(), game: &Game{db: otherConn, q: storage.New(otherConn), gamePack: p}, career: &career{}}
	result := make(chan error, 1)
	actor := fresh.actor
	hp := fresh.career.pet.hp
	go func() { result <- other.award([]share{{a: actor, xp: 1000}}, false, nil) }()
	hitErr := fresh.damageDuelPet(nil, time.Now(), 1)
	must(<-result)
	must(hitErr)
	must(fresh.syncPetReward())
	if fresh.career.pet.hp != hp-1 || fresh.career.pet.xp.current != start+230 {
		t.Fatal("concurrent award overwrote damage or experience")
	}
	start = fresh.career.pet.xp.current
	for _, group := range p.npcs {
		for _, n := range group {
			if n.data.ID != 18342 || n.health(time.Now(), 0) <= 0 {
				continue
			}
			pos, ok := huntApproach(fresh.game.geo, n)
			if !ok {
				continue
			}
			fresh.selected.PosX, fresh.selected.PosY, fresh.selected.PosZ = pos.x, pos.y, pos.z
			fresh.actor.here.Store(&presence{pos, fresh.base().level})
			must(fresh.followPet())
			must(fresh.syncNPCs())
			must(fresh.land(n, time.Now(), n.maxHP))
			must(fresh.careerTick(time.Now()))
			if fresh.career.pet.xp.current <= start {
				t.Fatal("no kill XP", n.data.Reward, fresh.actor.progress.Load())
			}
			return
		}
	}
	t.Fatal("no reachable gremlin")
}

// Verify each boundary against the supplied CT0 progression tables.
func checkPetGrowth(t *testing.T, p gamePack) {
	g := &Game{gamePack: p}
	for _, tc := range []struct{ id, initial, final, limit int32 }{
		{collarID, 73, 73, 639402878}, {3500, 77, 84, 396620116}, {3501, 80, 85, 316716589}, {3502, 95, 97, 60493290},
	} {
		w := p.petFor(tc.id)
		if w == nil {
			t.Fatal("missing pet", tc.id)
		}
		for i := 1; i <= 80; i++ {
			a := w.levels[i]
			for _, xp := range []int32{a["exp"], a["next"] - 1} {
				level, _ := (petExperience{current: xp}).stats(w)
				if int(level) != i {
					t.Fatal(tc.id, xp, level, i)
				}
			}
		}
		row := petRow{Xp: w.stats["exp"], Hp: 1}
		reward := share{xp: 100, sp: 100}
		if g.splitPetReward(&reward, w, &row) != 0 || reward.xp != int64(tc.initial) || reward.sp != tc.initial || row.Xp != w.stats["exp"] {
			t.Fatal("empty feed", tc.id, reward)
		}
		row.Fed = 1
		reward = share{xp: 10000000000, sp: 100}
		g.splitPetReward(&reward, w, &row)
		if row.Xp != tc.limit || row.Hp != g.petHP(w, 80) || row.Mp != w.levels[80]["org_mp"] {
			t.Fatal("level cap", tc.id, row)
		}
		reward = share{xp: 100, sp: 100}
		g.splitPetReward(&reward, w, &row)
		if row.Xp != tc.limit || reward.sp != tc.final || reward.xp != int64(tc.final) {
			t.Fatal("max level share", tc.id, reward)
		}
	}
}
