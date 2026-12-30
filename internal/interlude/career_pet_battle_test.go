package interlude

import (
	"context"
	"l2solo/internal/storage"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkPetBattle(t *testing.T, p gamePack) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for _, d := range p.defs {
		if d.petSpecies != "" {
			count++
		}
	}
	want := 55
	if p.gludio != nil {
		want = 67
	}
	if count != want {
		t.Fatal("gear definitions", count)
	}
	for _, id := range []int32{collarID, 3500, 3501, 3502} {
		w := p.petFor(id)
		if (id == 3500 || id == 3501) != (len(w.commands) == 2) {
			t.Fatal("skills", id)
		}
	}
	var g *Game
	pos := p.classes[0].points[0]
	newPlayer := func() func() *play {
		ctx, _, conn, c := quest404Database(t)
		if g == nil {
			g = &Game{gamePack: p, db: conn, q: storage.New(conn), reference: time.Now()}
		}
		_, err := conn.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=11,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, p.experience.ToLevel[40], pos.x, pos.y, pos.z)
		must(err)
		return func() *play {
			s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(0)))
			must(s.process(ctx, packet{3}))
			s.pathDraw = func(int) int { return 0 }
			return s
		}
	}
	if p.careers.summons[16013] != nil {
		checkFarmPet(t, newPlayer(), newPlayer())
	}
	login := newPlayer()
	s := login()
	defer func() { s.leave() }()
	send := func(b packet) { t.Helper(); must(s.process(s.ctx, b)) }
	order := func(id int32) { send(packet{0x45}.ints(id, 0).bytes(0)) }
	use := func(id int32) { t.Helper(); send(packet{0x14}.ints(s.findItem(id).ObjectID, 0)) }
	put := func(id int32) { t.Helper(); send(packet{0x8b}.ints(s.findItem(id).ObjectID, 1)) }
	toggle := func(id int32) {
		t.Helper()
		for _, i := range s.career.pet.bag {
			if i.ItemID == id {
				send(packet{0x8a}.ints(i.ObjectID))
				return
			}
		}
		t.Fatal("missing gear", id)
	}
	for _, id := range []int32{collarID, 3500, 3501, 2505, 2506, 3439, 3919, 3912} {
		must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, id, 1) }))
	}
	use(collarID)
	use(2505)
	if s.findItem(2505).EquippedSlot != -1 {
		t.Fatal("player used canine")
	}
	put(2505)
	put(2506)
	put(3919)
	now := time.Now()
	base := s.petStats(now)
	toggle(3919)
	order(1003)
	if s.career.pet.cast != nil || s.career.pet.bag.gear() != [2]int32{} {
		t.Fatal("wrong species")
	}
	toggle(2505)
	toggle(2506)
	v := s.petStats(now)
	if v.gear != [2]int32{2505, 2506} || v.attack == base.attack || v.defence <= base.defence || v.speed == 0 || v.reach == 0 || v.spread != 10 {
		t.Fatal("gear stats", v, base)
	}
	s.leave()
	s = login()
	if s.petStats(now) != v {
		t.Fatal("relogin", s.petStats(now), v)
	}
	put(3439)
	toggle(3439)
	if s.career.pet.bag.gear() != [2]int32{3439, 2506} {
		t.Fatal("weapon replacement")
	}
	for _, i := range s.career.pet.bag {
		if i.ItemID == 2505 && i.EquippedSlot != -1 {
			t.Fatal("two weapons")
		}
		if i.ItemID == 3439 {
			send(packet{0x8c}.ints(i.ObjectID, 1, 0))
		}
	}
	if s.petStats(now).attack != base.attack || s.count(3439) != 1 {
		t.Fatal("withdraw equipped item")
	}
	toggle(2506)
	if s.petStats(now).defence != base.defence {
		t.Fatal("unequip")
	}
	for _, i := range s.career.pet.bag {
		if i.ItemID == 3919 {
			send(packet{0x8c}.ints(i.ObjectID, 1, 0))
		}
	}
	must(s.dismissPet())
	use(3500)
	put(3919)
	put(3912)
	toggle(3919)
	toggle(3912)
	if s.career.pet.bag.gear() != [2]int32{3919, 3912} {
		t.Fatal("hatchling gear")
	}
	cast := func(action int32) {
		t.Helper()
		order(action)
		c := s.career.pet.cast
		if c == nil || c.at.IsZero() {
			t.Fatal("cast refused", action, s.career.pet.mp)
		}
		must(s.duelTick(c.at))
	}
	base = s.petStats(now)
	mp := s.career.pet.mp
	cast(1004)
	v = s.petStats(time.Now())
	order(1004)
	if s.career.pet.cast != nil || v.defence != 5*base.defence || v.mDef != 5*base.mDef || v.speed >= base.speed || s.career.pet.mp != mp-46 || !s.petRooted(time.Now()) {
		t.Fatal("defense", v, base, s.career.pet.mp)
	}
	s.leave()
	s = login()
	if !s.career.pet.ready[4711].IsZero() || s.career.pet.cast != nil || s.petStats(time.Now()) != v || s.petStats(s.career.pet.effects[4711]) != base {
		t.Fatal("defense persistence or expiry")
	}
	// Isolate HP and raid respawns from the shared pack. Templates are unmodified.
	defs := map[int32]*npcData{}
	for _, name := range []string{"25000-25099.xml", "25300-25399.xml", "20100-20199.xml"} {
		rows, err := readXMLNPCBatch(filepath.Join(os.Getenv("TEST_CT0_0127"), "data", "stats", "npcs", name))
		must(err)
		for _, r := range rows {
			defs[r.ID] = r
		}
	}
	at := s.pet.pos
	isolated := gamePack{mods: p.mods, npcs: cells{}}
	raid := func(id, remaining int32) *raidParty {
		t.Helper()
		r, err := isolated.addRaid(raidSpawn{id: id, x: at.x, y: at.y, z: at.z, delay: 1, hp: remaining}, defs, func(int32) int32 { return 0 })
		must(err)
		if len(r.guards) == 0 {
			t.Fatal("no guards")
		}
		return r
	}
	aim := func(a *play, n *npc) {
		a.visible = map[int32]*npc{n.id: n}
		a.target = n.id
	}
	field := &npc{id: 0x20000120, data: defs[20120], point: at, hp: 1000, maxHP: 1000}
	aim(s, field)
	cast(1003)
	stun, ok := field.curses["STUN"]
	if !ok || field.hp >= 1000 || stun.life != 9*time.Second || s.career.pet.mp != mp-49 {
		t.Fatal("stun", field.hp, stun, s.career.pet.mp)
	}
	field.tickCurses(stun.until)
	if len(field.curses) != 0 {
		t.Fatal("stun persisted")
	}
	must(s.dismissPet())
	use(3501)
	mp = s.career.pet.mp
	must(s.changePet(func(r *petRow) error { r.Hp -= 80; return nil }))
	hp := s.career.pet.hp
	cast(1006)
	if s.career.pet.hp != hp+33+5+int32(math.Sqrt(2*s.petStats(now).magic)) || s.career.pet.mp != mp-5 {
		t.Fatal("heal", hp, s.career.pet.hp)
	}
	// Restore the final 15 HP. Two fixed Bright Burst hits for 7 and one melee hit.
	const remaining = 15
	r := raid(25038, remaining)
	aim(s, r.boss)
	order(1005)
	if s.career.pet.cast == nil {
		t.Fatal("missing pending burst")
	}
	end := s.career.pet.cast.at
	delete(s.visible, r.boss.id)
	must(s.duelTick(end))
	if s.career.pet.mp != mp-5 || s.career.pet.cast != nil || r.boss.hp != remaining {
		t.Fatal("lost target")
	}
	aim(s, r.boss)
	cast(1005)
	if r.boss.hp != remaining-7 || r.boss.damage[s.actor] <= 0 || r.boss.hate[s.career.pet.actor] <= 0 || s.career.pet.mp != mp-11 {
		t.Fatal("first raid hit", r.boss.hp, r.boss.damage, r.boss.hate)
	}
	for _, guard := range r.guards {
		if guard.enemy() != s.career.pet.actor {
			t.Fatal("guard assist")
		}
	}
	other := newPlayer()()
	defer other.leave()
	must(other.exchange(func(ctx context.Context, q *storage.Queries) error { return other.give(ctx, q, 3501, 1) }))
	must(other.process(other.ctx, packet{0x14}.ints(other.findItem(3501).ObjectID, 0)))
	aim(other, r.boss)
	must(other.process(other.ctx, packet{0x45}.ints(1005, 0).bytes(0)))
	if other.career.pet.cast == nil {
		t.Fatal("second cast refused")
	}
	must(other.duelTick(other.career.pet.cast.at))
	if len(r.boss.damage) != 2 || r.boss.damage[other.actor] <= 0 || r.boss.hate[other.career.pet.actor] <= 0 || r.boss.damage[s.actor]+r.boss.damage[other.actor] != int64(remaining-r.boss.hp) {
		t.Fatal("mixed credit", r.boss.damage)
	}
	// Exercise the shared death transaction with two real damage contributors.
	// Isolate the last hit. A pair of unarmed level 35 hatchlings cannot
	// outdamage Tirak's regeneration in a full fight.
	t.Log("raid damage", r.boss.damage[s.actor], r.boss.damage[other.actor])
	first, second := s.career.pet.xp.current, other.career.pet.xp.current
	if r.boss.hp != 1 {
		t.Fatal("second burst", r.boss.hp)
	}
	order(16)
	if s.career.attack.hit.IsZero() {
		t.Fatal("no finisher")
	}
	must(s.duelTick(s.career.attack.hit))
	if r.boss.hp != 0 || !r.down.Load() {
		t.Fatal("raid not settled", r.boss.hp, r.boss.maxHP)
	}
	deadline, err := g.q.RaidDeadline(s.ctx, r.boss.data.ID)
	must(err)
	if deadline != r.boss.revive.UnixMilli() {
		t.Fatal("timer", deadline)
	}
	must(s.syncPetReward())
	must(other.syncPetReward())
	if s.career.pet.xp.current <= first || other.career.pet.xp.current <= second {
		t.Fatal("missing pet XP", first, s.career.pet.xp.current, second, other.career.pet.xp.current)
	}
	order(17)
	low := raid(25360, 1000000)
	aim(s, low.boss)
	cast(1005)
	if low.boss.hp != low.boss.maxHP || !s.career.pet.effects[4215].After(now.Add(59*time.Minute)) {
		t.Fatal("magic raid curse")
	}
	aim(s, low.boss)
	order(1005)
	if s.career.pet.cast != nil {
		t.Fatal("silence bypass")
	}
	aim(other, low.boss)
	must(other.process(other.ctx, packet{0x45}.ints(16, 0).bytes(0)))
	if other.career.attack.hit.IsZero() {
		t.Fatal("no normal attack")
	}
	must(other.duelTick(other.career.attack.hit))
	if !other.petRooted(time.Now()) || other.career.attack.target != nil || low.boss.hp != low.boss.maxHP {
		t.Fatal("physical raid curse")
	}
	hp = other.career.pet.hp
	must(other.damageDuelPet(low.boss, time.Now(), 10))
	if other.career.pet.hp != hp {
		t.Fatal("petrified pet took damage")
	}
	must(s.damageDuelPet(low.boss, time.Now(), s.career.pet.hp))
	if !s.petDead() || len(s.career.pet.effects) != 0 {
		t.Fatal("death retained effects")
	}
	var effects int
	must(g.db.QueryRowContext(s.ctx, "SELECT count(*) FROM interlude_profession_pet_skills WHERE control_id=$1", s.petControl).Scan(&effects))
	if effects != 0 {
		t.Fatal("persisted effects after death")
	}
	edge := &npc{data: &npcData{Level: 27}, raid: r}
	if s.petRaidPenalty(edge) {
		t.Fatal("curse at +8")
	}
}

func TestPetAttackVisibility(t *testing.T) {
	s, w, n := animationFixture(t)
	const id = 0x28000001
	set := func(pet int32, known bool) {
		v := *s.actor.view.Load()
		v.pet.id = pet
		s.actor.publishView(&v)
		if known {
			w.peers[s.actor.id] = knownPeer{s.actor, s.actor.view.Load()}
		}
	}
	deliver := func() {
		for _, msg := range []packet{packet{5}.ints(id, n.id, 10), packet{5}.ints(n.id, id, 20)} {
			s.observeAttack(n, n.point, n.point, msg)
		}
	}
	flush := func() {
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
	}
	set(id, false)
	deliver()
	flush()
	peerPackets(t, w)
	set(id, true)
	deliver()
	flush()
	peerPackets(t, w, 5, 5)
	deliver()
	set(id+1, false)
	flush()
	peerPackets(t, w)
}
