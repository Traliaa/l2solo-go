package interlude

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkPetDeath(t *testing.T, s *play, n *npc, want int) {
	t.Helper()
	ownerHP := s.health
	id := s.pet.id
	now := time.Now()
	roll := func(int32) int32 { return 0 }
	for range 100 {
		if err := s.respondWithRoll(n, now, roll); err != nil {
			t.Fatal(err)
		}
		if n.victim != s.career.pet.actor || n.amount == 0 {
			t.Fatal("missing pet counter", n.victim, n.amount, n.location(), s.pet.pos)
		}
		hp := s.career.pet.hp
		if err := s.respondWithRoll(n, n.hit.Add(-1), roll); err != nil || hp != s.career.pet.hp {
			t.Fatal("early damage", err)
		}
		if err := s.respondWithRoll(n, n.hit, roll); err != nil {
			t.Fatal(err)
		}
		if s.petDead() {
			if s.career.pet.until.Sub(n.hit) != 24*time.Hour {
				t.Fatal("wrong XML corpse time", s.pet.template.npc.CorpseTime, s.career.pet.until, n.hit)
			}
			break
		}
		now = n.ready
	}
	before, after := expectedPetXP(s.pet.template.controlID)
	checkPetXPStatus(t, s, s.pet.template.npc.Level-1, after)
	if lvl, _ := s.career.pet.xp.stats(s.pet.template); lvl != s.pet.template.npc.Level-1 || s.career.pet.xp.current != after || s.career.pet.xp.before != before {
		t.Fatal("XP penalty", lvl, s.career.pet.xp)
	}
	if !s.petDead() || s.health != ownerHP || s.career.pet.actor.here.Load() != nil || !s.actor.view.Load().petDead {
		t.Fatal("pet death", s.career.pet.hp, s.health)
	}
	for _, cmd := range []int32{16, 19} {
		if err := s.process(s.ctx, packet{0x45}.ints(cmd, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	if s.pet.id != id || s.career.attack.target != nil || s.count(s.pet.template.controlID) != 1 || s.progress(230).Vars["Almors"] != want || s.count(3363) != 0 || s.count(3364) != 0 {
		t.Fatal("pet defeat state", s.progress(230))
	}
}

// Two real characters use the same Game and the same opponent. Reach stage 3
// through the dialogue chain, then let the opponent heal to full between pets.
func checkInterference(t *testing.T, a *play, path string, foreignPet bool) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, _, db, c := quest404Database(t)
	g := a.game
	pos := position(a.selected)
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=11,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, g.experience.ToLevel[40], pos.x, pos.y, pos.z)
	must(err)
	login := func() *play {
		b := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
		must(b.list(ctx))
		must(b.process(ctx, packet{13}.ints(0)))
		must(b.process(ctx, packet{3}))
		return b
	}
	b := login()
	defer func() { b.leave() }()
	n := a.visible[a.target]
	must(b.syncNPCs())
	if b.visible[n.id] != n || b.actor == a.actor {
		t.Fatal("separate worlds")
	}
	outside := func() {
		must(b.land(n, time.Now(), 1))
		if a.progress(230).Vars["Almors"] != 3 || a.count(3362) != 0 || b.count(3362) != 0 || n.health(time.Now(), 0) == 0 {
			t.Fatal("false foul")
		}
	}
	outside()
	must(b.exchange(func(ctx context.Context, q *storage.Queries) error { return b.give(ctx, q, collarID, 1) }))
	must(b.process(ctx, packet{0x14}.ints(b.findItem(collarID).ObjectID, 0)))
	for _, line := range strings.Split(path, "\n") {
		var kind, action string
		var id int32
		var roll, weapon int
		if k, _ := fmt.Sscan(line, &kind, &id, &roll, &weapon, &action); k < 4 {
			t.Fatal(line)
		}
		b.pathDraw = func(n int) int { return roll * n / 100 }
		if kind == "onAttack" && id == 27102 {
			break
		}
		switch kind {
		case "onTalk", "onEvent":
			cmd := "Script " + g.careers.scripts[230]
			if kind == "onTalk" {
				careerVisit(t, b, id)
			} else {
				cmd += " " + action
			}
			if !hasBypass(b.page, cmd) {
				t.Fatal(cmd)
			}
			must(b.process(ctx, packet{0x21}.text(cmd)))
		case "onKill":
			careerStrike(t, b, id, true)
		default:
			t.Fatal(line)
		}
	}
	b.selected.PosX, b.selected.PosY, b.selected.PosZ = pos.x, pos.y, pos.z
	b.actor.here.Store(&presence{pos, b.base().level})
	must(b.syncNPCs())
	if b.progress(230).Vars["Almors"] != 2 || b.visible[n.id] != n {
		t.Fatal("not ready", b.progress(230))
	}
	outside()
	if n.health(time.Now().Add(time.Hour), 0) != n.maxHP {
		t.Fatal("not recovered")
	}
	careerStrike(t, b, 27102, false)
	if b.visible[b.target] != n || b.progress(230).Vars["Almors"] != 3 {
		t.Fatal("no second challenger")
	}
	// Race the owner tick against the other session's hit. A second tick
	// must observe the committed outcome regardless of the ordering.
	done := make(chan error, 1)
	go func() { done <- b.careerTick(time.Now()) }()
	var attackErr error
	if foreignPet {
		attackErr = a.landFrom(n, time.Now(), 1, false, nil, a.pet.id)
	} else {
		attackErr = a.land(n, time.Now(), 1)
	}
	must(<-done)
	must(attackErr)
	must(a.land(n, time.Now(), 1))
	must(b.careerTick(time.Now()))
	if n.health(time.Now(), 0) != 0 || b.career.worlds[230]["deathListener"] != int(b.actor.id) || b.progress(230).Vars["Almors"] != 5 || a.progress(230).Vars["Almors"] != 3 || a.count(3362) != 1 || b.count(3362) != 0 || a.count(3364) != 0 || b.count(3364) != 0 {
		t.Fatal("wrong recipients", a.progress(230), b.progress(230))
	}
	b.leave()
	b = login()
	if b.progress(230).Vars["Almors"] != 5 || b.count(3362) != 0 {
		t.Fatal("foul not preserved", b.progress(230))
	}
}

func checkWolfExpiry(t *testing.T, s *play, login func() *play, offline bool) {
	t.Helper()
	g, ctx := s.game, s.ctx
	original, control, end := s.pet, s.petControl, s.career.pet.until
	var spare int32
	for _, item := range s.bag() {
		if item.ItemID == collarID && item.ObjectID != control {
			spare = item.ObjectID
		}
	}
	if spare == 0 {
		t.Fatal("missing spare collar")
	}
	s = login()
	if !s.petDead() || s.pet != original || s.petControl != control || s.career.pet.until != end || !s.actor.view.Load().petDead {
		t.Fatal("dead wolf lost on reconnect")
	}
	if err := s.process(ctx, packet{0x14}.ints(spare, 0)); err != nil || s.pet != original || !s.petDead() {
		t.Fatal("replacement while dead", err)
	}
	if offline {
		s.leave()
		g.decayOffline(ctx, end)
		failed, cancel := context.WithCancel(ctx)
		cancel()
		g.decayOffline(failed, end.Add(time.Second))
		s = login()
		if s.pet != original || !s.petDead() {
			t.Fatal("expired at deadline or lost on cancellation")
		}
		s.leave()
		done := make(chan struct{})
		go func() { g.decayOffline(ctx, end.Add(time.Second)); close(done) }()
		g.decayOffline(ctx, end.Add(time.Second))
		<-done
	} else {
		if err := s.careerTick(end); err != nil || s.pet != original || !s.petDead() {
			t.Fatal("expired at deadline", err)
		}
		for range 2 {
			if err := s.careerTick(end.Add(time.Second)); err != nil || s.pet.id != 0 || s.petControl != 0 || s.actor.view.Load().petDead {
				t.Fatal("online decay", err)
			}
		}
	}
	s = login()
	if s.pet.id != 0 || s.petDead() || s.findItem(collarID) == nil || s.findItem(collarID).ObjectID != spare {
		t.Fatal("spare collar lost")
	}
	for _, item := range s.bag() {
		if item.ObjectID == control {
			t.Fatal("expired collar still present")
		}
	}
	if err := s.process(ctx, packet{0x14}.ints(spare, 0)); err != nil || s.petControl != spare || s.pet.id == original.id || s.petDead() {
		t.Fatal("cannot call second wolf", err)
	}
}

func TestWolfReconnectPetInfo(t *testing.T) {
	w := &petTemplate{npc: &npcData{ID: 12077}}
	v := petView{template: w, id: 42}
	const flags = 1 + 13*4 + 24 + 4*8 + 12
	for _, tc := range []struct {
		hp              int32
		dead, animation byte
	}{{100, 0, 2}, {0, 1, 0}} {
		msg := w.info(v, "", tc.hp, 100)
		if msg[flags+3] != tc.dead || msg[flags+4] != tc.animation {
			t.Fatal("wrong pet state", msg[flags:flags+5])
		}
		// Empty name and title, followed by five ints before current and maximum HP.
		const current = flags + 5 + 4 + 5*4
		if int32(le.Uint32(msg[current:])) != tc.hp || le.Uint32(msg[current+4:]) != 100 {
			t.Fatal("pet HP")
		}
	}
}
