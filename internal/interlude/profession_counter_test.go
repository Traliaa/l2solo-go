package interlude

import (
	"testing"
	"time"
)

func checkReaction(t *testing.T, d skillDefinition) {
	t.Helper()
	a := spellFixture(t, d, 1)
	now := time.Now()
	cost, hit, reuse, seconds := int32(29), int32(500), int32(300000), 5*time.Second
	if d.ID == 439 {
		cost, hit, reuse, seconds = 87, 4000, 600000, 300*time.Second
	}
	if d.Attack.cost != cost || d.Attack.reuse != reuse || d.Attack.hit != hit {
		t.Fatal("timing", d.ID)
	}
	a.mp = cost - 1
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != cost-1 || !a.skillReuse[d.ID].IsZero() {
		t.Fatal("insufficient MP", d.ID)
	}
	a.mp = 500
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("reaction cast", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	h := a.boosts[d.ID]
	if a.mp != 500-cost || !h.until.Equal(a.ready.Add(seconds)) || !a.skillReuse[d.ID].After(now) {
		t.Fatal("reaction cost/lifetime", d.ID)
	}
	v, _, _ := a.attributes()
	want := map[int32]skillReactions{439: {counter: 40}, 446: {dodge: 100}, 447: {counter: 100}}[d.ID]
	if v.traits.reactions != want {
		t.Fatal("reaction stats", d.ID, v.traits.reactions)
	}
	a.expireBoosts(h.until)
	v, _, _ = a.attributes()
	if v.traits.reactions != (skillReactions{}) {
		t.Fatal("expired", d.ID)
	}
}

func TestCounterRules(t *testing.T) {
	r := skillReactions{dodge: 100, counter: 40}
	for _, tc := range []struct {
		reach, draw, hits int32
		crit              bool
	}{{40, 39, 1, false}, {40, 40, 0, false}, {41, 0, 0, false}, {-1, 39, 2, true}} {
		roll := func(int32) int32 { return tc.draw }
		got := r.respond(tc.reach, tc.crit, 100, 200, .8, roll)
		if got.hits != tc.hits || got.hits > 0 && got.damage != 280 {
			t.Fatal(tc, got)
		}
		if !r.evades(false, roll) || r.evades(true, roll) {
			t.Fatal("debuff exclusion")
		}
	}
}
func equipReaction(a *play, id int32, now time.Time) {
	stat := "vengeancePdam"
	if id == 446 {
		stat = "pSkillEvas"
	}
	a.boosts = map[int32]herbEffect{id: {id: id, until: now.Add(time.Minute), spirit: &spiritSpec{rules: []spiritRule{{stat: stat, value: 100, add: true}}}}}
}
func TestCounterDuel(t *testing.T) {
	now := time.Now()
	a, b := peerPair(t)
	cls := a.game.classes[0]
	cls.pAtk = 100
	a.game.classes[0] = cls
	a.publishPeer()
	b.publishPeer()
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, s := range []*play{a, b} {
		if err := s.syncMatch(); err != nil {
			t.Fatal(err)
		}
		s.matchCP = 5000
	}
	var source template
	send := func(w *attackSkill, flags byte) {
		t.Helper()
		v, _, _ := b.attributes()
		if v.attack <= 0 {
			t.Fatal("no P.Atk")
		}
		source.defence = v.attack * 7
		b.seat.hits <- matchHit{damage: 20, animation: packet{5}, attempt: a.physicalAttempt(source, w, flags)}
		if err := b.matchTickAt(now); err != nil {
			t.Fatal(err)
		}
		if err := a.matchTickAt(now); err != nil {
			t.Fatal(err)
		}
		if len(b.seat.hits) != 0 {
			t.Fatal("recursive counter")
		}
	}
	equipReaction(b, 446, now)
	send(&attackSkill{id: 56, power: 1, reach: 700}, 0)
	if b.matchCP != 5000 {
		t.Fatal("Dodge failed")
	}
	send(&attackSkill{id: 260, power: 1, reach: 40}, 0)
	send(nil, 0)
	send(&attackSkill{id: 1177, power: 1}, 0)
	if b.matchCP != 4940 {
		t.Fatal("debuff, normal or magic dodged", b.matchCP)
	}
	equipReaction(a, 447, now)
	equipReaction(b, 447, now)
	send(&attackSkill{id: 56, power: 1, reach: 700}, 0)
	if a.matchCP != 5000 {
		t.Fatal("ranged counter")
	}
	send(&attackSkill{id: 3, power: 1, reach: 40}, 0)
	send(&attackSkill{id: 261, power: 1, reach: 40}, 0x20)
	send(&attackSkill{id: 16, power: 1, reach: 40}, 0)
	if a.matchCP != 4500 || b.matchCP != 4860 {
		t.Fatal(a.matchCP, b.matchCP)
	}
	// Mortal Blow always returns two hits. Snapshot the dagger at launch.
	gear := make(bag, 3)
	for i, id := range []int32{354, 381, 2413} {
		gear[i].ItemID = id
		gear[i].EquippedSlot = []int32{10, 11, 6}[i]
	}
	b.bags = map[int32]bag{b.selected.ObjectID: gear}
	source.pass.weapon = "DAGGER"
	source.traits.power[1] = 20
	blow := &attackSkill{id: 16, power: 1, reach: 40, element: -1}
	send(blow, 0)
	if a.matchCP != 4500-2*96 {
		t.Fatal("dagger and water", a.matchCP)
	}
	b.boosts[1352] = herbEffect{id: 1352, until: now.Add(time.Minute)}
	send(blow, 0)
	if a.matchCP != 4500-2*96-2*94 {
		t.Fatal("water protected", a.matchCP)
	}
	gear[0].EquippedSlot = -1
	send(blow, 0)
	if a.matchCP != 4500-2*96-2*94-2*100 {
		t.Fatal("removed shirt", a.matchCP)
	}
}

func TestCounterSpawn(t *testing.T) {
	now := time.Now()
	a, _ := peerPair(t)
	n := &npc{id: 29, hp: 5000, maxHP: 5000, data: &npcData{Level: 11, Type: "Monster"}}
	n.data.Stats.Defence.Physical = 100
	n.magic = &monsterMagic{spell: &attackSkill{id: 4179, power: 100, reach: 40}}
	c := n.counterSource(now)
	c.strike = counterStrike{100, 2}
	if err := a.landCounter(c, now); err != nil || n.hp != 4800 || n.damage[a.actor] != 200 {
		t.Fatal(n.hp, err)
	}
	n.magic = &monsterMagic{}
	if err := a.landCounter(c, now); err != nil || n.hp != 4800 {
		t.Fatal("stale spawn", n.hp, err)
	}
}

func TestCounterBackpressure(t *testing.T) {
	var opponent participant
	next := &matchSeat{hits: make(chan matchHit, 1)}
	opponent.match.Store(next)
	next.hits <- matchHit{damage: 10}
	s := matchSeat{opponent: &opponent, deferred: &deferredReaction{next, matchHit{damage: 12}}}
	if s.flushReaction() {
		t.Fatal("saturated queue")
	}
	if (<-next.hits).damage != 10 || !s.flushReaction() || len(next.hits) != 1 || (<-next.hits).damage != 12 || s.deferred != nil {
		t.Fatal("lost reply")
	}
	s.deferred = &deferredReaction{next, matchHit{damage: 12}}
	opponent.match.Store(&matchSeat{})
	if !s.flushReaction() || len(next.hits) != 0 || s.deferred != nil {
		t.Fatal("stale response")
	}
}
