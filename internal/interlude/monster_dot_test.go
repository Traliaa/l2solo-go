package interlude

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestMonsterDotTicks(t *testing.T) {
	now := time.Unix(12345, 0)
	s := &play{}
	s.health = 1000
	poison := herbEffect{id: 4035, level: 1, priority: 2, group: "POISON", amount: 16, period: 1998 * time.Millisecond, until: now.Add(30 * time.Second)}
	poison.next = now.Add(poison.period)
	bleed := herbEffect{id: 4088, level: 3, priority: 4, group: "BLEEDING", amount: 17, period: 3330 * time.Millisecond, until: now.Add(20 * time.Second)}
	bleed.next = now.Add(bleed.period)
	s.applyModifier(now, poison)
	s.applyModifier(now, bleed)
	if s.tickDots(poison.next.Add(-time.Nanosecond)) || !s.tickDots(poison.next) || s.tickDots(poison.next) {
		t.Fatal("tick timing")
	}
	if s.health != 1000-16*float64(float32(1.998)) {
		t.Fatal(s.health)
	}
	if !s.tickDots(now.Add(time.Minute)) {
		t.Fatal("missed delayed ticks")
	}
	want := 1000 - 15*16*float64(float32(1.998)) - 6*17*float64(float32(3.330))
	if math.Abs(s.health-want) > 1e-6 || s.tickDots(now.Add(time.Hour)) {
		t.Fatal(s.health, want)
	}
	s.expireBoosts(now.Add(time.Minute))
	if len(s.boosts) != 0 {
		t.Fatal("stale effects")
	}
	s.applyModifier(now, poison)
	s.applyModifier(now, bleed)
	strong := poison
	strong.priority++
	if !s.applyModifier(now, strong) || s.applyModifier(now, poison) || s.curePoison(2) || !s.curePoison(3) || len(s.boosts) != 1 {
		t.Fatal("priority or cure")
	}
	s.health = 2
	s.tickDots(bleed.next)
	if s.health != 1 || s.tickDots(now.Add(time.Minute)) {
		t.Fatal("lethal bleed")
	}
}

func TestMonsterDotWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" || os.Getenv("TEST_QUEST404_DB") == "" {
		t.Skip("requires disposable PostgreSQL and CT0 pack")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	p, err := loadGamePack(root, "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	var spider *npc
	seen := map[int32]int{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if !n.data.hasDots() {
				continue
			}
			seen[n.data.ID]++
			if n.data.ID == 20038 {
				if cell, ok := p.geo.nearest(n.location()); ok && cell.mask != 0 {
					spider = n
				}
			}
		}
	}
	t.Log("loaded casters", seen)
	if spider == nil {
		t.Fatal("no Venomous Spider")
	}
	// Read a real level 31 template in isolation. No extra production spawn.
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/21000-21099.xml"))
	must(err)
	var eye *npc
	for _, d := range rows {
		if d.ID == 21012 {
			eye = &npc{data: d, point: spider.location(), id: 999, hp: 100, maxHP: 100}
		}
	}
	if eye == nil {
		t.Fatal("missing Magical Eye")
	}
	lab := gamePack{npcs: cells{{}: {eye}}, dots: p.dots}
	must(lab.loadMonsterDots(root))
	if !eye.data.hasDots() || eye.data.dotSkills[0][0].rank != 3 || eye.data.dotSkills[0][0].id != 4088 || eye.data.dotSkills[0][0].curse.value != 17 {
		t.Fatal("bleed definition")
	}
	ctx, _, db, c := quest404Database(t)
	q := storage.New(db)
	chars, err := q.InterludeCharacters(ctx, c.owner)
	must(err)
	g := &Game{gamePack: p, db: db, q: q, reference: time.Now()}
	s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}, selected: &chars[0]}
	at := spider.location()
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
	s.enter()
	defer s.leave()
	s.health = 500
	now := time.Unix(100000, 0)
	zero := func(int32) int32 { return 0 }
	cast := func(n *npc, success int32) {
		n.hate = map[*participant]int64{s.actor: 1}
		must(s.respondWithRoll(n, now, zero))
		if n.magic == nil || n.magic.target != s.actor {
			t.Fatalf("cast %d", n.data.ID)
		}
		mp := n.magic.mp
		must(s.respondWithRoll(n, n.ready.Add(-400*time.Millisecond), zero))
		if !n.magic.checked || n.magic.mp != mp {
			t.Fatal("launch")
		}
		must(s.respondWithRoll(n, n.ready, func(int32) int32 { return success }))
		if n.magic.target != nil || n.magic.mp != mp-float64(n.magic.spell.cost) {
			t.Fatal("MP")
		}
		if s.beginMonsterDot(n, n.ready, zero) != nil {
			t.Fatal("ignored cooldown")
		}
	}
	if spider.data.dotSkills[1][0].monsterChance(spider.data, g.mods, template{level: 1, mDef: 1}) != 25 {
		t.Fatal("Player.ini cap")
	}
	cast(spider, 25)
	if len(s.boosts) != 0 {
		t.Fatal("resisted")
	}
	now = spider.magic.ready
	cast(spider, 0)
	cast(eye, 99)
	if len(s.boosts) != 2 || s.boosts[4035].amount != 16 || s.boosts[4088].period != 3330*time.Millisecond {
		t.Fatal(s.boosts)
	}
	now = spider.ready
	if eye.ready.After(now) {
		now = eye.ready
	}
	must(s.saveSkillState(ctx, now))
	s.leave()
	s.enter()
	later := now.Add(24 * time.Hour)
	must(s.restoreSkillState(ctx, later))
	s.health = 500
	if len(s.boosts) != 2 || s.tickDots(later) || !s.tickDots(later.Add(1998*time.Millisecond)) {
		t.Fatal("resume", s.boosts)
	}
	if !s.curePoison(2) || !s.tickDots(later.Add(3330*time.Millisecond)) {
		t.Fatal("bleed lost after cure")
	}
	now = later.Add(time.Minute)
	must(s.respondWithRoll(spider, now, zero))
	if spider.magic.target != nil {
		t.Fatal("stale hate after logout")
	}
	spider.hate = map[*participant]int64{s.actor: 1}
	must(s.respondWithRoll(spider, now, zero))
	if spider.magic.target == nil {
		t.Fatal("no second cast")
	}
	s.selected.PosX += 1200
	must(s.respondWithRoll(spider, spider.ready, zero))
	if _, ok := s.boosts[4035]; ok || spider.magic.target != nil {
		t.Fatal("out of range")
	}

	s.selected.PosX = at.x
	now = spider.magic.ready
	must(s.respondWithRoll(spider, now, zero))
	if spider.magic.target != s.actor {
		t.Fatal("cast missing")
	}
	s.leave()
	s.enter()
	must(s.respondWithRoll(spider, spider.ready, zero))
	if spider.magic.target != nil || len(s.boosts) != 0 {
		t.Fatal("cast crossed sessions")
	}
	spider.magic = &monsterMagic{mp: float64(spider.data.dotSkills[1][0].cost)}
	if s.beginMonsterDot(spider, now, zero) != nil {
		t.Fatal("allowed MP equal to cost")
	}
}

func TestMonsterDotMana(t *testing.T) {
	now := time.Unix(1000, 0)
	m := monsterMagic{mp: 20}
	m.spend(now, 0)
	if !m.regen.IsZero() {
		t.Fatal("regen before MP consumption")
	}
	m.spend(now.Add(time.Second), 5)
	m.recover(now.Add(regenPeriod), 20, 1.5)
	if m.mp != 15 {
		t.Fatal("early MP tick")
	}
	m.recover(now.Add(time.Second+regenPeriod), 20, 1.5)
	if m.mp != 16.5 {
		t.Fatal(m.mp)
	}
	m.recover(now.Add(time.Minute), 20, 1.5)
	if m.mp != 20 || !m.regen.IsZero() {
		t.Fatal(m.mp)
	}
}
