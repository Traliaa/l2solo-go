package interlude

import (
	"math"
	"os"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/storage"
)

func TestOlympiadConfig(t *testing.T) {
	for raw, want := range map[string]int32{"": -1, "-1": -1, "0": 0, "3": 3, "16": 16, "20": 20, "-2": -2, "x": -2} {
		t.Setenv("CT0_OLYMPIAD_ENCHANT_LIMIT", raw)
		n, e := olympiadLimit()
		if (e != nil) != (want == -2) || e == nil && n != want {
			t.Fatal(raw, n, e)
		}
	}
}
func TestPvPPairRace(t *testing.T) {
	a, b := peerPair(t)
	a.publishPeer()
	b.publishPeer()
	result := make(chan func(), 2)
	for range 2 {
		go func() { stop, _ := a.game.BeginPvP(1, 2, true); result <- stop }()
	}
	stop, other := <-result, <-result
	if (stop == nil) == (other == nil) {
		t.Fatal("expected exactly one admission")
	}
	if stop == nil {
		stop = other
	}
	if err := a.syncMatch(); err != nil {
		t.Fatal(err)
	}
	a.seat.hits <- matchHit{damage: 200, animation: packet{5}}
	if err := a.matchTick(); err != nil {
		t.Fatal(err)
	}
	if a.health != 1 || a.seat != nil || b.actor.match.Load() != nil {
		t.Fatal("defeat did not close the pair")
	}
	stop()
}

func TestPvPMatchWorld(t *testing.T) {
	root := os.Getenv("TEST_DWARF_PATHS")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, e := loadGamePack(root, "")
	must(e)
	p.geo, e = parseRegion(flatMap(0))
	must(e)
	checkPvPCatalog(t, p.defs)
	ctx, _, db, ca := quest404Database(t)
	_, _, _, cb := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), olympiadLimit: 3}
	login := func(c characterKey, x int32) *play {
		_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=0 WHERE object_id=$1", c.id, x, regionY+8)
		must(err)
		s := &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		t.Cleanup(s.leave)

		s.publishPeer()
		return s
	}
	equip := func(c characterKey, class int32, ids ...int32) {
		_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[76], class)
		must(err)
		for _, id := range ids {
			d := p.defs[id]
			_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot,enchant_level) VALUES($1,$2,1,$3,12)", c.id, id, d.slot)
			must(err)
		}
	}
	equip(ca, 10, 6580, 58, 59, 47, 910)
	equip(cb, 0, 6581, 626, 60, 879, 847)
	a, b := login(ca, regionX+8), login(cb, regionX+24)
	syncPlayers(t, a, b, a)
	clickPlayer(t, a, cb.id)
	clickPlayer(t, b, ca.id)
	type snapshot struct {
		patk, matk, pdef, mdef, speed, shield, weight int32
		hp, mp, cp, regen                             float64
		glow                                          byte
	}
	stats := func(s *play) snapshot {
		v, _, _ := s.attributes()
		return snapshot{v.pAtk, v.mAtk, v.pDef, v.mDef, v.pSpeed, s.actor.view.Load().blockDef, v.maxLoad, v.hp, v.mp, v.cp, v.setRegen, s.bag().weaponGlow()}
	}
	beforeA, beforeB := stats(a), stats(b)
	if beforeA.regen != 1.518 || beforeB.shield != 131 {
		t.Fatal("gear", beforeA, beforeB)
	}
	now := time.Now()
	attack := packet{10}.ints(cb.id, 0, 0, 0).bytes(0)
	must(a.action(attack, now))
	if len(a.pending) > 0 {
		t.Fatal("unpaired attack")
	}
	enter := func(oly bool) func() {
		stop, e := g.BeginPvP(ca.id, cb.id, oly)
		must(e)
		must(a.syncMatch())
		must(b.syncMatch())
		syncPlayers(t, a, b, a)
		return stop
	}
	exit := func(stop func()) {
		stop()
		stop()
		must(a.syncMatch())
		must(b.syncMatch())
		if stats(a) != beforeA || stats(b) != beforeB {
			t.Fatal("not restored", stats(a), stats(b))
		}
	}
	// Loopback practice is disabled by default and requires two live GM approvals.
	command := func(s *play, cmd string) {
		t.Helper()
		s.flood = rate.NewLimiter(rate.Inf, 1)
		must(s.process(ctx, packet{0x38}.text(cmd).ints(0)))
	}
	g.gmPractice = true
	command(a, "//test_olympiad")
	if a.actor.request.target != nil {
		t.Fatal("ordinary account")
	}
	for _, c := range []characterKey{ca, cb} {
		_, err := db.ExecContext(ctx, "UPDATE player_accounts SET disabled=false WHERE username=$1", c.owner)
		must(err)
		n, err := g.q.ChangeCharacterGM(ctx, storage.ChangeCharacterGMParams{Actor: "admin", CharacterID: c.id, OwnerName: c.owner, GrantGm: true})
		must(err)
		if n != 1 {
			t.Fatal("grant")
		}
	}
	g.gmPractice = false
	command(a, "//test_olympiad")
	if a.actor.request.target != nil {
		t.Fatal("flag off")
	}
	g.gmPractice = true
	command(a, "//test_olympiad")
	command(b, "//test_pvp")
	if a.actor.match.Load() != nil {
		t.Fatal("mismatched mode")
	}
	command(b, "//test_olympiad")
	must(a.syncMatch())
	if a.seat == nil || a.seat.limit != 3 || stats(a) == beforeA {
		t.Fatal("confirmed pair")
	}
	command(a, "//test_end")
	must(b.syncMatch())
	if stats(a) != beforeA || stats(b) != beforeB {
		t.Fatal("practice end")
	}
	g.gmPractice = false
	stop := enter(false)
	if stats(a) != beforeA || stats(b) != beforeB {
		t.Fatal("cap outside Olympiad")
	}
	if _, err := g.BeginPvP(ca.id, cb.id, true); err == nil {
		t.Fatal("duplicate pair")
	}
	exit(stop)
	old := stop
	for _, limit := range []int32{-1, 0, 3, 6, 16} {
		g.olympiadLimit = limit
		stop = enter(true)
		old()
		if a.actor.match.Load() == nil {
			t.Fatal("stale match closure")
		}
		av, bv := stats(a), stats(b)
		t.Logf("cap %d A %+v B %+v", limit, av, bv)
		if limit < 0 || limit >= 12 {
			if av != beforeA || bv != beforeB {
				t.Fatal("unexpected reduction")
			}
		} else if av.patk >= beforeA.patk || av.matk >= beforeA.matk || av.pdef >= beforeA.pdef || av.mdef >= beforeA.mdef || bv.shield >= beforeB.shield || bv.pdef >= beforeB.pdef || bv.mdef >= beforeB.mdef {
			t.Fatal("missing reduction")
		}
		if av.regen != beforeA.regen || av.glow != 12 || bv.glow != 12 || av.hp != beforeA.hp || av.cp != beforeA.cp || av.mp != beforeA.mp {
			t.Fatal("passive or appearance changed")
		}
		for _, s := range []*play{a, b} {
			must(s.loadBags(ctx))
			for _, v := range s.bag() {
				if v.EquippedSlot < 0 {
					continue
				}
				n := int32(12)
				if limit >= 0 {
					n = min(n, limit)
				}
				want := g.defs[v.ItemID].enchanted(n)
				if v.EnchantLevel != 12 {
					t.Fatal("lost real enchant")
				}
				for k, val := range want.stats {
					if v.def.stats[k] != val {
						t.Fatal("reload", v.ItemID, k)
					}
				}
			}
		}
		if stats(a) != av || stats(b) != bv {
			t.Fatal("cap lost after reload")
		}
		for _, k := range []pvpKind{pvpAttack, pvpPhysical, pvpMagic} {
			rate := a.bag().pvpFactor(k)
			if rate != 1.1025 || b.bag().pvpFactor(k) != 1.05 {
				t.Fatal("passive rate", rate)
			}
			checkMatchDamage(t, a, b, k, rate)
		}
		exit(stop)
		old = stop
	}
	// Exercise the normal learned-skill route with real skill definitions.
	for _, cast := range []struct {
		from, to *play
		skill    int32
	}{{a, b, 1177}, {b, a, 3}} {
		src, dst := cast.from, cast.to
		for _, lesson := range p.classes[src.selected.ClassID].training {
			if lesson.ID == cast.skill && lesson.Level == 1 && lesson.Def.Attack != nil {
				src.learned = []skillDefinition{lesson.Def}
				break
			}
		}
		stop = enter(true)
		now = now.Add(10 * time.Second)
		src.regen = now.Add(time.Minute) // Isolate skill payment from a regeneration tick.
		oldMP := src.mp
		must(src.action(packet{0x2f}.ints(cast.skill, 0).bytes(0), now))
		if len(src.pending) != 1 || src.pending[0].support == nil {
			t.Fatal("skill launch", cast.skill, len(src.pending), len(src.learned))
		}
		if cast.skill == 3 {
			if src.mp != oldMP {
				t.Fatal("early physical cost")
			}
			must(src.tick(src.pending[0].at))
			if len(src.pending) != 1 || src.pending[0].support == nil || src.mp != oldMP || len(dst.seat.hits) != 0 {
				t.Fatal("physical launch")
			}
		} else if src.mp >= oldMP {
			t.Fatal("missing magic cost")
		}
		must(src.tick(src.pending[0].at))
		if cast.skill == 3 && src.mp != oldMP-src.learned[0].Attack.cost {
			t.Fatal("physical cost", src.mp)
		}
		if len(dst.seat.hits) != 1 {
			t.Fatal("skill hit", cast.skill)
		}
		must(dst.matchTick())
		src.learned = nil
		exit(stop)
	}
	stop = enter(true)
	// Real Action packet and impact. Retry misses using new actions.
	before := b.health + float64(b.matchCP)
	for i := 0; i < 32 && b.health+float64(b.matchCP) == before; i++ {
		now = now.Add(5 * time.Second)
		must(a.action(attack, now))
		if len(a.pending) != 1 {
			t.Fatal("attack not launched", a.target, a.seat, a.selected.PosX, b.selected.PosX)
		}
		must(a.tick(a.pending[0].at))
		must(b.matchTick())
	}
	if b.health+float64(b.matchCP) >= before {
		t.Fatal("damage not delivered")
	}
	now = now.Add(5 * time.Second)
	must(a.action(attack, now))
	at := a.pending[0].at
	exit(stop)
	stop = enter(true)
	must(a.tick(at))
	if len(b.seat.hits) != 0 {
		t.Fatal("late hit")
	}
	stop()
	must(a.syncMatch())
	must(b.syncMatch())
	g.olympiadLimit = 0
	stop = enter(true)
	b.leave()
	must(a.syncMatch())
	if stats(a) != beforeA || a.seat != nil {
		t.Fatal("disconnect")
	}
	stop()
	b = login(cb, regionX+24)
	if stats(b) != beforeB {
		t.Fatal("relogin", stats(b))
	}
	var count int
	must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE character_id IN ($1,$2) AND enchant_level=12", ca.id, cb.id).Scan(&count))
	if count != 10 {
		t.Fatal("stored enchant changed", count)
	}
}

func checkPvPCatalog(t *testing.T, defs itemDefs) {
	t.Helper()
	counts := map[pvpRates]int{}
	for id, d := range defs {
		if d.pvp == nil {
			continue
		}
		b := bag{{storage.InterludeItem{ItemID: id, EquippedSlot: 7, EnchantLevel: 4}, d}}
		rates := pvpRates{b.pvpFactor(0), b.pvpFactor(1), b.pvpFactor(2)}
		counts[rates]++
		if (id == 5626 || id == 6601) && rates[1] != 1 {
			t.Fatal(id, rates)
		}
		b[0].EquippedSlot = -1
		if b.pvpFactor(0) != 1 {
			t.Fatal("unequipped")
		}
	}
	t.Log("rates", counts)
	if counts[pvpRates{1.05, 1.05, 1.05}] != 155 || counts[pvpRates{1.05, 1, 1.05}] != 2 || counts[pvpRates{1.1025, 1.1025, 1.1025}] != 2 || counts[pvpRates{1.07, 1.07, 1.07}] != 1 || len(counts) != 4 {
		t.Fatal(counts)
	}
	b := bag{{storage.InterludeItem{EquippedSlot: 7, EnchantLevel: 3}, defs[6580]}}
	if b.pvpFactor(pvpAttack) != 1.05 {
		t.Fatal("premature +4")
	}
}
func checkMatchDamage(t *testing.T, a, b *play, k pvpKind, rate float64) {
	t.Helper()
	att, _, _ := a.attributes()
	v := *b.actor.view.Load()
	v.blockRate = 0
	v.heading = combatHeading(position(a.selected), v.point) + 32768
	att.crit, att.spread = 0, 0
	var w *attackSkill
	var base float64
	switch k {
	case pvpAttack:
		base = 76 * att.attack / v.defence
	case pvpPhysical:
		w = &attackSkill{id: 3, power: 120}
		base = 76 * (att.attack + 120) / v.defence
	case pvpMagic:
		w = &attackSkill{id: 1177, power: 120, magicLevel: v.level}
		base = 91 * math.Sqrt(att.magic) * 120 / float64(v.mDef)
	}
	roll := func(n int32) int32 {
		if n == 1000 && k == pvpAttack {
			return 0
		}
		return n / 2
	}
	if k == pvpPhysical {
		charged, _ := a.matchDamage(time.Now(), att, &v, w, k, 2, rate, roll)
		want := int32(76 * (2*att.attack + 120) / v.defence * rate)
		if charged != want {
			t.Fatalf("charged skill got %d want %d", charged, want)
		}
	}
	got, _ := a.matchDamage(time.Now(), att, &v, w, k, 1, rate, roll)
	if got != int32(base*rate) {
		t.Fatalf("channel %d got %d expected %.2f", k, got, base*rate)
	}
}
