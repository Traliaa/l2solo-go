package interlude

import (
	"testing"
	"time"
)

// Run one scheduled event without advancing unrelated combat or regeneration.
func channelStep(t *testing.T, s *play) {
	t.Helper()
	if len(s.pending) != 1 || s.pending[0].channel == nil {
		t.Fatal("missing scheduled channel")
	}
	h := s.pending[0]
	s.pending = nil
	if err := s.channelTick(h); err != nil {
		t.Fatal(err)
	}
	s.publishPeer()
}
func checkForce(t *testing.T, d skillDefinition) {
	a, b := shieldPair(t, d, 32)
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) > 0 {
		t.Fatal("solo force", d.ID)
	}
	effect := forceFor(d.ID).id
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	casters := []*play{a}
	for _, id := range []int32{3, 4} {
		c := &play{inside: true, game: a.game, selected: &character{ObjectID: id, Name: string(rune(65 + id)), PosX: a.selected.PosX, PosY: a.selected.PosY}, stream: &stream{Conn: &packetSink{}}}
		c.enter()
		c.learned = []skillDefinition{d}
		t.Cleanup(c.leave)
		r.members = append(r.members, c.actor)
		casters = append(casters, c)
	}
	for _, p := range r.members {
		p.party.Store(r)
	}
	defer func() {
		for _, p := range r.members {
			p.party.Store(nil)
		}
	}()
	for i, c := range casters {
		c.mp = 150
		castShield(t, c, now)
		channelStep(t, c)
		if c.mp != 135 {
			t.Fatal("pulse mana", c.mp)
		}
		if err := b.updateLife(now.Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if got := b.boosts[effect]; got.level != int32(i+1) || got.amount != [3]float64{1.05, 1.10, 1.15}[i] {
			t.Fatal("force rank", i, got)
		}
	}
	old := b.boosts[effect]
	channelStep(t, a)
	if err := b.updateLife(now.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if !b.boosts[effect].until.Equal(old.until) {
		t.Fatal("refreshed same rank")
	}
	a.mp = 14
	channelStep(t, a)
	if len(a.pending) != 0 || a.mp != 14 || a.actor.view.Load().forceEnd != 0 {
		t.Fatal("force continued without mana")
	}
}
func checkGround(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	s.ready = time.Time{}
	s.mp = 1500
	s.visible = spellFixture(t, d, 3).visible
	s.hp = map[int32]int32{}
	for _, n := range s.visible {
		n.point = position(s.selected)
		n.data.Stats.Defence.Magic = 5000
		n.data.Radius.Value = 12
		s.hp[n.id] = n.hp
	}
	s.visible[30].x += 100
	s.visible[31].x += 200
	p := position(s.selected)
	cast := func(x int32) {
		if err := s.process(t.Context(), packet{0xd0, 0x2f, 0}.ints(x, p.y, p.z, d.ID, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	cast(p.x)
	if len(s.pending) != 0 || s.mp != 1500 || s.count(8876) != 1 {
		t.Fatal("accepted without Spell Force")
	}
	chargeGroundSpell(t, s, func() {
		cast(p.x)
		if len(s.pending) != 0 || s.count(8876) != 1 {
			t.Fatal("accepted level 2 Force")
		}
	})
	cast(p.x + 901)
	if len(s.pending) != 0 || s.mp != 1500 || s.count(8876) != 1 {
		t.Fatal("range")
	}
	cast(p.x)
	if len(s.pending) != 1 || s.count(8876) != 0 || s.mp != 1464 {
		t.Fatal("ground cast", s.count(8876), len(s.pending), s.mp)
	}
	h := s.pending[0]
	if len(h.channel.initial) != 2 || s.skillReuse[d.ID].Sub(s.ready) != 1785*time.Second {
		t.Fatal("target count or reuse", len(h.channel.initial))
	}
	for range 7 {
		channelStep(t, s)
	}
	if s.mp != 904 || s.visible[29].hp == 10000 || s.visible[30].hp != 10000 {
		t.Fatal("channel ticks", s.mp, s.visible[29].hp, s.visible[30].hp)
	}
	channelStep(t, s)
	if len(s.pending) != 1 || s.pending[0].channel != nil {
		t.Fatal("missing impact")
	}
	final := s.pending[0]
	s.pending = nil
	if err := s.elementImpact(final, final.at, func(int) int { return 0 }); err != nil {
		t.Fatal(err)
	}
	if s.mp != 904-h.channel.w.cost || s.visible[30].hp >= 10000 || s.visible[31].hp != 10000 {
		t.Fatal("final impact", s.mp, s.visible[30].hp, s.visible[31].hp)
	}
}

// Charge the logged-in recipient via three independent party members.
func chargeGroundSpell(t *testing.T, s *play, atTwo func()) {
	t.Helper()
	chargeField(t, s, 94, 427, 5105, atTwo)
}
func chargeField(t *testing.T, s *play, class, skill, effect int32, atTwo func()) {
	t.Helper()
	var force skillDefinition
	for _, lesson := range s.game.classes[class].training {
		if lesson.ID == skill {
			force = lesson.Def
			break
		}
	}
	if force.Attack == nil {
		t.Fatal("missing force")
	}
	p := position(s.selected)
	s.publishPeer()
	r := &partyRoster{members: []*participant{s.actor}}
	var helpers []*play
	for i := range int32(3) {
		c := &play{inside: true, game: s.game, selected: &character{ObjectID: 10 + i, Name: string(rune(65 + i)), PosX: p.x, PosY: p.y, PosZ: p.z}, stream: &stream{Conn: &packetSink{}}}
		c.enter()
		defer c.leave()
		c.mp = 150
		c.learned = []skillDefinition{force}
		c.publishPeer()
		helpers = append(helpers, c)
		r.members = append(r.members, c.actor)
	}
	for _, member := range r.members {
		member.party.Store(r)
	}
	defer func() {
		for _, member := range r.members {
			member.party.Store(nil)
		}
	}()
	now := time.Now()
	for i, c := range helpers {
		castShield(t, c, now.Add(-2*time.Second))
		channelStep(t, c)
		if err := s.updateLife(now); err != nil {
			t.Fatal(err)
		}
		if s.boosts[effect].level != int32(i+1) {
			t.Fatal("charge", i, s.boosts[effect])
		}
		if i == 1 {
			atTwo()
		}
	}
}

func TestChannelAbort(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	w := &attackSkill{id: 1419, hit: 15000, reuse: 1800000, pulse: 80, initial: 36, cost: 36, area: 200}
	now := time.Now()
	if err := a.beginChannel(now, w, position(a.selected)); err != nil {
		t.Fatal(err)
	}
	if err := a.action(packet{0x37, 0, 0}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(a.pending) != 0 || a.mp != 464 || !a.skillReuse[w.id].Equal(now.Add(30*time.Minute)) {
		t.Fatal("interrupted channel")
	}
	if err := a.process(t.Context(), packet{0xd0, 0x2f, 0}); err != errPacket {
		t.Fatal("malformed ground request", err)
	}
}

func TestChannelSchedule(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 0)
	now := time.Now()
	a.mp = 116
	w := &attackSkill{id: 1419, hit: 15000, reuse: 1800000, pulse: 80, initial: 36, cost: 36, area: 200}
	if err := a.beginChannel(now, w, position(a.selected)); err != nil {
		t.Fatal(err)
	}
	tickShield(t, a, now.Add(1999*time.Millisecond))
	if len(a.pending) != 1 || a.mp != 80 {
		t.Fatal("early tick", a.mp)
	}
	tickShield(t, a, now.Add(2*time.Second))
	if len(a.pending) != 1 || a.mp != 0 {
		t.Fatal("pulse", a.mp)
	}
	tickShield(t, a, now.Add(4*time.Second))
	if len(a.pending) != 0 || a.mp < 0 {
		t.Fatal("overdraw", a.mp)
	}
}

func checkMixedForce(t *testing.T, lessons []skillLearn, physical skillDefinition) {
	t.Helper()
	var magic skillDefinition
	for _, lesson := range lessons {
		if lesson.ID == 427 {
			magic = lesson.Def
			break
		}
	}
	if magic.Attack == nil {
		t.Fatal("missing Spell Force")
	}
	a, b := shieldPair(t, physical, 32)
	c := &play{inside: true, game: a.game, selected: &character{ObjectID: 3, Name: "Third", PosX: a.selected.PosX, PosY: a.selected.PosY}, stream: &stream{Conn: &packetSink{}}}
	c.enter()
	c.learned = []skillDefinition{magic}
	defer c.leave()
	c.publishPeer()
	roster := &partyRoster{members: []*participant{a.actor, b.actor, c.actor}}
	for _, p := range roster.members {
		p.party.Store(roster)
	}
	defer func() {
		for _, p := range roster.members {
			p.party.Store(nil)
		}
	}()
	now := time.Now()
	for _, src := range []*play{a, c} {
		src.mp = 150
		castShield(t, src, now)
		channelStep(t, src)
	}
	if err := b.updateLife(now.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if b.boosts[5104].level != 1 || b.boosts[5105].level != 1 || len(b.boosts) != 2 {
		t.Fatal("mixed channels counted together", b.boosts)
	}
	if a.boosts[5104].id != 0 || c.boosts[5105].id != 0 {
		t.Fatal("self buff")
	}
	v := template{mods: &statMods{}, pAtk: 100, mAtk: 200, level: 11, boosts: b.boosts}
	v.calculate(0, 333)
	if v.attack != 105 || v.magic != 210 {
		t.Fatal("mixed attack modifiers", v.attack, v.magic)
	}
	b.expireBoosts(now.Add(17 * time.Second))
	if len(b.boosts) != 0 {
		t.Fatal("force duration")
	}
}

func TestPartyForceSeparation(t *testing.T) {
	skill := func(id int32) skillDefinition {
		return skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, MagicKind: "2", Attack: &attackSkill{id: id, rank: 1, hit: 15000, reuse: 30000, pulse: 15, reach: 400, escape: 600}}
	}
	checkMixedForce(t, []skillLearn{{ID: 427, Def: skill(427)}}, skill(426))
}
