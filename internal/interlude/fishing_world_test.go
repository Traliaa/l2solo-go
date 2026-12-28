package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFishingWorld(t *testing.T) {
	if os.Getenv("CT0_FISHING_ROOT") == "" || os.Getenv("TEST_QUEST404_DB") == "" || os.Getenv("TEST_CT0_0127") == "" {
		t.Skip("requires disposable PostgreSQL and CT0 pack")
	}
	t.Setenv("CT0_STARTER_ZONES", "1")
	t.Setenv("CT0_FISH_CHAMPIONSHIP", "1")
	p, err := loadGamePack(os.Getenv("TEST_CT0_0127"), "")
	if err != nil {
		t.Fatal(err)
	}

	f := p.fishing.angling
	t.Log("fish", len(f.fish), "skills", len(f.skills), "rewards", len(f.rewards))
	var n *npc
	for _, group := range p.npcs {
		for _, v := range group {
			if v.data.ID == 31562 {
				n = v
			}
		}
	}
	if n == nil {
		t.Fatal("missing vendor")
	}
	bank := point{2868, 95180, -3632}
	head := int32(32768)
	h, ok := p.geo.nearest(bank)
	if !ok || h.z != bank.z || h.mask == 0 {
		t.Fatal("bank missing from geodata")
	}
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, e := db.ExecContext(ctx, sql, append([]any{c.id}, args...)...)
		must(e)
	}
	exec("UPDATE interlude_characters SET xp=$2,sp=1000000 WHERE object_id=$1", p.experience.ToLevel[6])
	exec("UPDATE interlude_items SET quantity=1000000 WHERE character_id=$1 AND item_id=57")
	q := storage.New(db)
	originalStandings, err := q.LockFishingChampionship(ctx)
	must(err)
	defer func() { must(q.SaveFishingChampionship(ctx, originalStandings)) }()
	must(q.SaveFishingChampionship(ctx, json.RawMessage("{}")))
	_, err = (&Game{db: db, q: q}).syncContest(ctx, true)
	must(err)
	var s *play
	login := func() {
		if s != nil {
			s.leave()
		}
		rows, e := q.InterludeCharacters(ctx, c.owner)
		must(e)
		s = &play{ctx: ctx, user: c.owner, game: &Game{db: db, q: q, gamePack: p, reference: time.Now()}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
		must(s.loadBags(ctx))
		s.enter()
		must(s.resumeTraining(ctx))

	}
	login()
	defer func() { s.leave() }()

	menu := func(action string) {
		s.visible = map[int32]*npc{n.id: n}
		s.target = n.id
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
		must(s.talk(n, 0))
		must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_%s", n.id, action))))
	}
	menu("FishSkillList")
	beforeFee := s.count(57)
	must(s.process(ctx, packet{0x6c}.ints(1315, 2, 1)))
	must(s.process(ctx, packet{0x6c}.ints(1315, 1, 0)))
	if s.count(57) != beforeFee || len(s.learned) > 0 {
		t.Fatal("wrong training type or skipped rank")
	}
	for _, id := range []int32{1312, 1313, 1314, 1315} {
		must(s.process(ctx, packet{0x6b}.ints(id, 1, 1)))
		must(s.process(ctx, packet{0x6c}.ints(id, 1, 1)))
	}
	for _, v := range f.skills {
		if v.Level == 1 {
			beforeFee -= v.Books[0].Count
		}
	}
	if s.count(57) != beforeFee {
		t.Fatal("wrong fee")
	}
	menu("Buy 3156200")
	must(s.process(ctx, packet{0x1f}.ints(3156200, 2, 6529, 1, 6520, 5)))
	login()
	if len(s.learned) != 4 {
		t.Fatal("training", len(s.learned))
	}
	for _, v := range s.learned {
		t.Log(v.ID, v.Cost, v.Bonus, v.Delay)
	}
	for _, id := range []int32{6529, 6520} {
		v := s.findItem(id)
		if v == nil {
			t.Fatal("purchase", id)
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
	}
	login()
	r, l := s.fishingGear()
	if r == nil || l == nil {
		t.Fatal("missing gear")
	}

	if len(f.fish) != 270 || len(f.rewards) != 270 || len(f.skills) != 82 {
		t.Fatal("incomplete pack")
	}
	var cast, pump skillDefinition
	for _, d := range s.learned {
		switch d.ID {
		case 1312:
			cast = d
		case 1313:
			pump = d
		}
	}
	now := time.Now()
	zero := func(int) int { return 0 }
	shore := func() {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ, s.selected.Heading = bank.x, bank.y, bank.z, head
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = n.x, n.y, n.z
	must(s.useFishing(cast, now, zero))
	_, l = s.fishingGear()
	if s.fishingSession != nil || l == nil || l.Quantity != 5 {
		t.Fatal("invalid cast spent lure")
	}
	shore()
	command := packet{0x2f}.ints(1312, 0).bytes(0)
	must(s.process(ctx, command))
	if s.fishingSession == nil {
		t.Fatal("cast")
	}
	must(s.process(ctx, packet{0x11}.ints(7)))
	must(s.process(ctx, command))
	r, l = s.fishingGear()
	if r == nil || l == nil || l.Quantity != 4 || s.fishingSession != nil {
		t.Fatal("cancel")
	}
	fight := func(result int) {
		t.Helper()
		now = now.Add(time.Minute)
		must(s.useFishing(cast, now, zero))
		a := s.fishingSession
		if a == nil || a.kind.Item != 6411 {
			t.Fatal("unexpected fish", a)
		}
		must(s.fishTick(now.Add(9*time.Second), zero))
		if a.fighting {
			t.Fatal("early bite")
		}
		must(s.fishTick(a.next, zero))
		if !a.fighting || a.hp != 100 {
			t.Fatal("no bite")
		}
		before := s.mp
		for i := 0; i < 3; i++ {
			if i > 0 {
				must(s.fishTick(a.next, zero))
				must(s.fishTick(a.next, zero))
			}
			must(s.useFishing(pump, a.next.Add(-time.Second), func(int) int { return result }))
			if i == 0 {
				must(s.useFishing(pump, a.next.Add(-time.Second), zero))
				if a.hp != 58 || s.mp != before-2 {
					t.Fatal("reuse", a.hp, s.mp)
				}
			}
		}
		if s.fishingSession != nil || s.mp != before-6 {
			t.Fatal("combat not complete")
		}
		must(s.endFish(true, zero, now))
	}
	fight(6)
	login()
	readContest := func() fishingContest {
		raw, e := q.LockFishingChampionship(ctx)
		must(e)
		var contest fishingContest
		must(json.Unmarshal(raw, &contest))
		return contest
	}
	board := readContest()
	if len(board.Current) != 1 || board.Current[0].Name != s.selected.Name || board.Current[0].Length != 66.006 {
		t.Fatalf("contest %+v", board)
	}
	must(s.process(ctx, packet{0xd0}.short(0x1f)))
	if len(readContest().Snapshot) != 1 {
		t.Fatal("rank request")
	}
	board.End = time.Now().Add(-time.Second)
	raw, e := json.Marshal(board)
	must(e)
	must(q.SaveFishingChampionship(ctx, raw))
	menu("FishingChampionship")
	if !strings.Contains(s.page, s.selected.Name) || strings.Contains(s.page, "%TABLE%") || !strings.Contains(s.page, "800000") {
		t.Fatal("winner page")
	}
	beforePrize := s.count(57)
	// A failed payout must leave the winning row unclaimed.
	exec("UPDATE interlude_items SET quantity=2147483647 WHERE character_id=$1 AND item_id=57")
	must(s.loadBags(ctx))
	must(s.bypass(packet{}.text(fmt.Sprintf("npc_%d_FishingReward", n.id))))
	if readContest().Winners[0].Claimed {
		t.Fatal("failed payment consumed a prize")
	}
	exec("UPDATE interlude_items SET quantity=$2 WHERE character_id=$1 AND item_id=57", beforePrize)
	must(s.loadBags(ctx))
	menu("FishingChampionship")
	other := open()
	rows, e := q.InterludeCharacters(ctx, c.owner)
	must(e)
	second := &play{ctx: ctx, user: c.owner, game: &Game{db: other, q: storage.New(other), gamePack: p}, stream: &stream{Conn: &packetSink{}}, chars: rows, selected: &rows[0], inside: true}
	must(second.loadBags(ctx))
	second.enter()
	defer second.leave()
	second.selected.PosX, second.selected.PosY, second.selected.PosZ = n.x, n.y, n.z
	second.visible = map[int32]*npc{n.id: n}
	second.target = n.id
	second.page = s.page
	claim := func(a *play) error { return a.bypass(packet{}.text(fmt.Sprintf("npc_%d_FishingReward", n.id))) }
	claims := make(chan error, 2)
	for _, a := range []*play{s, second} {
		go func() { claims <- claim(a) }()
	}
	must(<-claims)
	must(<-claims)
	login()
	if s.count(57) != beforePrize+800000 || !readContest().Winners[0].Claimed {
		t.Fatal("concurrent payment", s.count(57)-beforePrize)
	}
	menu("FishingChampionship")
	must(claim(s))
	if s.count(57) != beforePrize+800000 {
		t.Fatal("repeated payment")
	}

	fish := s.findItem(6411)
	if fish == nil || fish.Quantity != 1 {
		t.Fatal("catch lost")
	}
	// Fail the second output after the first has been written.
	must(s.openCatch(fish, []fishReward{{Chance: 100, Items: []craftItem{{ID: 6908, Count: 1}, {ID: 2147483647, Count: 1}}}}, 0))
	login()
	fish = s.findItem(6411)
	if fish == nil || s.count(6908) != 0 {
		t.Fatal("partial transaction")
	}
	must(s.openCatch(fish, f.rewards[6411], 0))
	must(s.openCatch(fish, f.rewards[6411], 0))
	login()
	if s.count(6411) != 0 || s.count(6908) != 6 {
		t.Fatal("opening", s.count(6908))
	}
	menu("multisell 009")
	must(s.process(ctx, packet{0xa7}.ints(9, 1, 6)))
	login()
	if s.count(6908) != 0 || s.count(7609) != 6 {
		t.Fatal("proofs")
	}
	shore()
	fight(5)
	mobs := s.game.visibleCatches(nil, now)
	if len(mobs) != 1 || mobs[0].data.ID != 18319 || s.count(6411) != 0 {
		t.Fatal("monster roll")
	}
	stats, _, weapon := s.attributes()
	if !stats.fishingRod {
		t.Fatal("missing rod restriction")
	}
	must(s.begin(now, mobs[0], stats, weapon, nil))
	if s.auto != nil || len(s.pending) != 0 {
		t.Fatal("rod attack")
	}
	at := s.game.catches[mobs[0]].activate
	s.game.visibleCatches(nil, at.Add(-time.Millisecond))
	if len(mobs[0].hate) != 0 {
		t.Fatal("early aggression")
	}
	for range 2 {
		s.game.visibleCatches(nil, at)
	}
	if mobs[0].hate[s.actor] != 2000 || mobs[0].enemy() != s.actor {
		t.Fatal("fishing aggro")
	}
	must(s.respond(mobs[0], at))
	if mobs[0].victim != s.actor {
		t.Fatal("missing counterattack")
	}
	if len(s.game.visibleCatches(nil, at.Add(50*time.Second-time.Millisecond))) != 1 || len(s.game.visibleCatches(nil, at.Add(50*time.Second))) != 0 {
		t.Fatal("despawn")
	}
	s.game.spawnCatch(mobs[0].data, bank, nil, now)
	if len(s.game.visibleCatches(nil, now.Add(2*time.Second))) != 0 {
		t.Fatal("orphan catch")
	}
	s.game.spawnCatch(mobs[0].data, bank, s.actor, now)
	mobs = s.game.visibleCatches(nil, now)
	must(s.land(mobs[0], now, mobs[0].maxHP))
	if len(s.game.visibleCatches(nil, now)) != 0 {
		t.Fatal("dead monster retained")
	}
	exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[5])
	login()
	shore()
	fight(6)
	if len(s.game.visibleCatches(nil, now)) != 0 || s.count(6411) != 0 {
		t.Fatal("no monster table for level 5")
	}
	must(s.useFishing(cast, now.Add(time.Minute), zero))
	if s.fishingSession == nil {
		t.Fatal("last lure")
	}
	must(s.fishTick(s.fishingSession.deadline, zero))
	login()
	_, l = s.fishingGear()
	if l != nil || s.count(6520) != 0 || s.count(6411) != 0 {
		t.Fatal("timeout")
	}

	// Ancillary consumables supplied by the test fixture, outside the shop list.
	must(s.exchange(func(ctx context.Context, q *storage.Queries) error {
		for _, id := range []int32{8506, 6535, 6536} {
			if err := s.give(ctx, q, id, 2); err != nil {
				return err
			}
		}
		return nil
	}))
	use := func(id int32) {
		t.Helper()
		v := s.findItem(id)
		if v == nil {
			t.Fatal("missing", id)
		}
		must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
	}
	shore()
	use(8506)
	day := s.game.reference.Add(2 * time.Hour)
	must(s.useFishing(cast, day, zero))
	a := s.fishingSession
	if a == nil || !a.daylight {
		t.Fatal("night lure in daylight")
	}
	must(s.fishTick(a.next, zero))
	if a.fighting {
		t.Fatal("day bite")
	}
	must(s.fishTick(a.deadline, zero))
	must(s.useFishing(cast, s.game.reference.Add(4*time.Hour), zero))
	a = s.fishingSession
	if a == nil || a.daylight {
		t.Fatal("no night cast")
	}
	must(s.fishTick(a.next, func(int) int { return 0 }))
	if !a.fighting || a.grade != 2 {
		t.Fatal("night fight")
	}
	must(s.process(ctx, packet{0xd0}.short(5).ints(6535, 1)))
	if s.fishCharged || s.count(6535) != 2 {
		t.Fatal("auto fishing shot")
	}
	use(6536)
	if s.fishCharged || s.count(6536) != 2 {
		t.Fatal("wrong grade")
	}
	use(6535)
	use(6535)
	if !s.fishCharged || s.count(6535) != 1 {
		t.Fatal("double charge")
	}
	must(s.fishTick(a.next, func(int) int { return 90 }))
	if a.mode != 1 || a.deceptive != 1 {
		t.Fatal("deception")
	}
	must(s.useFishing(pump, a.next, zero))
	if s.fishCharged {
		t.Fatal("unspent charge")
	}
	login()
	if s.fishingSession != nil || s.count(6535) != 1 {
		t.Fatal("relogin")
	}

	// UseItem must enforce both skill conditions before spending the fish.
	must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, 6411, 1) }))
	original := s.bag()
	extra := make(bag, 71)
	s.bags[c.id] = append(append(bag(nil), original...), extra...)
	use(6411)
	if s.count(6411) != 1 {
		t.Fatal("opened without free slots")
	}
	s.bags[c.id] = append(append(bag(nil), original...), held{def: itemDef{weight: s.base().maxLoad}})
	s.bags[c.id][len(original)].Quantity = 1
	use(6411)
	if s.count(6411) != 1 {
		t.Fatal("opened under overload")
	}
	s.bags[c.id] = original
	use(6411)
	login()
	if s.count(6411) != 0 {
		t.Fatal("UseItem failed to consume fish")
	}

	menu("Buy 3156200")
	must(s.process(ctx, packet{0x1f}.ints(3156200, 3, 8193, 2, 8202, 1, 6520, 2)))
	use(8193)
	if s.count(8193) != 2 {
		t.Fatal("potion below requirement")
	}
	exec("UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", p.experience.ToLevel[19])
	login()
	menu("FishSkillList")
	for rank := int32(2); rank <= 4; rank++ {
		must(s.process(ctx, packet{0x6c}.ints(1315, rank, 1)))
	}
	use(8193)
	effect := s.boosts[2274]
	if effect.amount != 2 || effect.duration != time.Hour || s.count(8193) != 1 {
		t.Fatal("potion", effect)
	}
	// Exercise the real restart -> character selection -> EnterWorld path.
	relog := func() {
		t.Helper()
		must(s.process(ctx, packet{0x46}))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
	}
	s.boosts[2274] = herbEffect{id: 2274, level: 1, amount: 2, until: time.Now().Add(125 * time.Second)}
	relog()
	effect = s.boosts[2274]
	if left := time.Until(effect.until); left < 120*time.Second || left > 125*time.Second || effect.amount != 2 || effect.level != 1 || s.count(8193) != 1 {
		t.Fatal("potion after EnterWorld", left, effect)
	}
	use(6520)
	shore()
	must(s.useFishing(cast, effect.until.Add(-time.Minute), zero))
	if s.fishingSession == nil || s.fishingSession.kind.Level != 2 {
		t.Fatal("effective fishing level")
	}
	must(s.endFish(false, zero, now))
	use(8202)
	relog()
	if _, ok := s.boosts[2274]; ok || s.count(8202) != 0 {
		t.Fatal("recovery")
	}
	use(8193)
	until := s.boosts[2274].until
	if s.expireBoosts(until.Add(-1*time.Millisecond)) || !s.expireBoosts(until) {
		t.Fatal("potion duration")
	}
	shore()
	must(s.useFishing(cast, until, zero))
	if s.fishingSession == nil || s.fishingSession.kind.Level != 4 {
		t.Fatal("original rank lost")
	}
}
