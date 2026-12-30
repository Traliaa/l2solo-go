package interlude

import (
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

func TestWeaknessLifetime(t *testing.T) {
	now := time.Unix(100, 0)
	n := &npc{hp: 10, maxHP: 10, respawn: time.Second}
	m := attackModifier{group: "PA_DOWN", priority: 2, factor: 0.75, duration: 5 * time.Second}
	weak := m
	weak.priority = 1
	weak.factor = 0.9
	n.weaken(now, m)
	n.weaken(now.Add(time.Second), weak)
	if got := n.attackPower(100, now); got != 75 {
		t.Fatal(got)
	}
	n.weaken(now.Add(2*time.Second), m)
	end := now.Add(7 * time.Second)
	if n.attackPower(100, end.Add(-1)) != 75 || n.attackPower(100, end) != 100 {
		t.Fatal("refresh or expiration")
	}
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			if i%2 == 0 {
				n.weaken(now, m)
			} else {
				n.weaken(now, weak)
			}
		})
	}
	wg.Wait()
	if n.attackPower(100, now) != 75 {
		t.Fatal("concurrent application")
	}
	n.health(now, 10)
	n.health(now.Add(time.Second), 0)
	if n.attackPower(100, now.Add(time.Second)) != 100 {
		t.Fatal("respawn retained curse")
	}
}

func TestWeaknessChance(t *testing.T) {
	w := attackSkill{id: 1164, magicLevel: 10, activation: 50, levelBonus: 2}
	n := &npcData{Level: 13}
	n.Stats.Men = 30
	n.Stats.Defence.Magic = 110
	end := float64(n.Level+89) / 100
	if got := w.curseChance(n, &statMods{}, 16, 1); math.Abs(got-20*1.01/end) > 1e-8 {
		t.Fatal(got)
	}
	if w.curseChance(n, &statMods{}, 16, 4) != 25 || w.curseChance(n, &statMods{}, 0, 1) != 0 {
		t.Fatal("chance bounds")
	}
}

func TestModifierCastPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator datapack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var n *npc
	for _, group := range p.npcs {
		for _, v := range group {
			if v.data.ID == 18342 {
				n = v
				break
			}
		}
	}
	if n == nil {
		t.Fatal("starter mob")
	}
	s := testFighter(p, 10, n)
	now := time.Now()
	for _, v := range p.classes[10].training {
		if v.ID == 1040 || v.ID == 1068 || v.ID == 1164 {
			s.learned = append(s.learned, v.Def)
		}
	}
	if len(s.learned) != 3 {
		t.Fatal("missing skills")
	}
	s.mp = 100
	run := func(b packet) {
		t.Helper()
		if err := s.action(b, now); err != nil {
			t.Fatal(err)
		}
	}
	selectID := func(id int32) { run(packet{4}.ints(id, 0, 0, 0).bytes(0)) }
	cast := func(id int32) { run(packet{0x2f}.ints(id, 0).bytes(0)) }
	before, _, _ := s.attributes()
	cast(1068)
	if len(s.pending) != 0 || s.mp != 100 {
		t.Fatal("missing target")
	}
	selectID(s.selected.ObjectID)
	cast(1068)
	if len(s.pending) != 1 || s.mp != 98 || len(s.boosts) != 0 {
		t.Fatal("begin might")
	}
	now = s.ready
	if err := s.tick(now); err != nil {
		t.Fatal(err)
	}
	boosted, _, _ := s.attributes()
	if s.mp != 90 || boosted.attack <= before.attack || boosted.magic != before.magic {
		t.Fatal("might", s.mp, before.attack, boosted.attack)
	}
	cast(1068)
	if len(s.pending) != 0 || s.mp != 90 {
		t.Fatal("reuse")
	}
	selectID(n.id)
	cast(1164)
	if len(s.pending) != 1 || s.mp != 89 {
		t.Fatal("begin curse")
	}
	h := s.pending[0]
	s.pending = nil
	now = h.at
	if err := s.modifierImpact(now, h, 0); err != nil {
		t.Fatal(err)
	}
	if s.mp != 87 || n.attackPower(100, now) >= 100 || n.attackPower(100, now.Add(15*time.Second)) != 100 {
		t.Fatal("curse", s.mp)
	}
	now = now.Add(16 * time.Second)
	if err := s.modifierImpact(now, h, 99); err != nil || n.attackPower(100, now) != 100 || s.mp != 85 {
		t.Fatal("resisted curse", err)
	}
	s.target = 0
	if err := s.modifierImpact(now, h, 0); err != nil || s.mp != 85 || n.attackPower(100, now) != 100 {
		t.Fatal("target lost", err)
	}
	if err := s.updateLife(s.boosts[1068].until); err != nil {
		t.Fatal(err)
	}
	after, _, _ := s.attributes()
	if after.attack != before.attack || len(s.boosts) != 0 {
		t.Fatal("expired might")
	}
	now = now.Add(21 * time.Minute)
	selectID(n.id)
	cast(1040)
	if len(s.pending) != 0 || s.mp != 85 {
		t.Fatal("shield accepted monster")
	}
	selectID(s.selected.ObjectID)
	cast(1040)
	if len(s.pending) != 1 || s.mp != 83 {
		t.Fatal("begin shield", s.mp)
	}
	now = s.ready
	if err := s.tick(now); err != nil {
		t.Fatal(err)
	}
	shield, _, _ := s.attributes()
	if s.mp != 75 || shield.attack != before.attack || shield.magic != before.magic || math.Abs(shield.defence-before.defence*1.08) > 1e-8 || shield.pDef != int32(shield.defence) || !s.boosts[1040].until.Equal(now.Add(20*time.Minute)) {
		t.Fatal("shield", s.mp, before.defence, shield.defence)
	}
	if err := s.updateLife(now.Add(20 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if expired, _, _ := s.attributes(); expired.defence != before.defence {
		t.Fatal("shield expiry")
	}
}

func TestMightPriorityAndExpiry(t *testing.T) {
	now := time.Now()
	m := &statMods{}
	p := gamePack{classes: roster{10: {hp: 100, mp: 100, pAtk: 100, mSpeed: 333, pSpeed: 300, mods: m}}, mods: m}
	s := testFighter(p, 10, &npc{id: 2, data: &npcData{}})
	s.target = s.selected.ObjectID
	w := &attackSkill{id: 1068, rank: 1, hit: 2000, reuse: 4000, initial: 3, cost: 7, modifier: &attackModifier{factor: 1.5, priority: 2, duration: time.Minute}}
	before, _, _ := s.attributes()
	s.mp = 9
	if err := s.castModifier(now, nil, before, w); err != nil || len(s.pending) != 0 || s.mp != 9 {
		t.Fatal("insufficient MP", err)
	}
	s.mp = 100
	h := impact{spell: w, shot: 1}
	if err := s.modifierImpact(now, h, 0); err != nil {
		t.Fatal(err)
	}
	boosted, _, _ := s.attributes()
	if boosted.attack != before.attack*1.5 {
		t.Fatal(boosted.attack, before.attack)
	}
	w.modifier = &attackModifier{factor: 1.1, priority: 1, duration: 2 * time.Minute}
	if err := s.modifierImpact(now.Add(time.Second), h, 0); err != nil {
		t.Fatal(err)
	}
	if s.expireBoosts(now.Add(time.Minute-1)) || !s.expireBoosts(now.Add(time.Minute)) {
		t.Fatal("weaker replacement or expiry")
	}
	after, _, _ := s.attributes()
	if after.attack != before.attack || s.expireBoosts(now.Add(2*time.Minute)) {
		t.Fatal("stale modifier")
	}
}

func TestShieldBeforeFlatArmorMastery(t *testing.T) {
	base := template{level: 11, mods: &statMods{}, pDef: 100, skills: []skillDefinition{{ID: 244, Bonus: 10}}, boosts: map[int32]herbEffect{1040: {stat: modifierStat(1040), amount: 1.08}}}
	base.calculate(0, 0)
	if base.defence != 118 || base.pDef != 118 {
		t.Fatalf("defence %.4f, displayed %d", base.defence, base.pDef)
	}
}

func checkSoulShield(t *testing.T, s *play) {
	t.Helper()
	now := time.Now()
	s.mp = 50
	before, _, _ := s.attributes()
	if before.defence <= 0 {
		t.Fatal("missing base defence")
	}
	if err := s.action(packet{4}.ints(s.selected.ObjectID, 0, 0, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	cast := packet{0x2f}.ints(1010, 0).bytes(0)
	if err := s.action(cast, now); err != nil || len(s.pending) != 1 || s.mp != 48 {
		t.Fatal("start Soul Shield", err, s.mp, len(s.pending))
	}
	w := s.pending[0].spell
	if w.rank != 1 || w.hit != 2500 || w.reuse != 5000 || w.modifier.group != "PD_UP" {
		t.Fatal("cast parameters", w)
	}
	now = s.ready
	if err := s.tick(now); err != nil {
		t.Fatal(err)
	}
	buffed, _, _ := s.attributes()
	until := now.Add(20 * time.Minute)
	if s.mp != 40 || !s.boosts[1010].until.Equal(until) || math.Abs(buffed.defence-before.defence*1.08) > 1e-8 || buffed.attack != before.attack || buffed.mDef != before.mDef {
		t.Fatal("Soul Shield", s.mp, before.defence, buffed.defence)
	}
	if err := s.action(cast, now); err != nil || len(s.pending) != 0 || s.mp != 40 {
		t.Fatal("reuse", err)
	}
	if s.expireBoosts(until.Add(-time.Nanosecond)) {
		t.Fatal("early expiry")
	}
	if err := s.updateLife(until); err != nil {
		t.Fatal(err)
	}
	if after, _, _ := s.attributes(); after.defence != before.defence || len(s.boosts) != 0 {
		t.Fatal("expired Soul Shield")
	}
}

// Same group, different skill IDs. No book, class or targeting permissions
// are granted here: this exercises only the effect replacement rule.
func TestSoulShieldGroup(t *testing.T) {
	mods := &statMods{}
	p := gamePack{classes: roster{49: {hp: 100, mp: 100, pDef: 100, pSpeed: 300, mSpeed: 333, mods: mods}}, mods: mods}
	s := testFighter(p, 49, &npc{id: 2, data: &npcData{}})
	defer s.leave()
	s.target = s.selected.ObjectID
	start := time.Now()
	base, _, _ := s.attributes()
	apply := func(id, priority int32, group string, factor float64, offset time.Duration) {
		t.Helper()
		w := &attackSkill{id: id, rank: priority, modifier: &attackModifier{group: group, priority: priority, factor: factor, duration: 20 * time.Minute}}
		if err := s.modifierImpact(start.Add(offset), impact{spell: w, shot: 1}, 0); err != nil {
			t.Fatal(err)
		}
	}
	apply(1068, 1, "PA_UP", 1.08, 0)
	apply(1040, 1, "PD_UP", 1.08, 0)
	apply(1010, 1, "PD_UP", 1.08, time.Second)
	got, _, _ := s.attributes()
	if len(s.boosts) != 2 || s.boosts[1068].id != 1068 || s.boosts[1010].id != 1010 || math.Abs(got.defence-base.defence*1.08) > 1e-8 {
		t.Fatal("defence stacked or unrelated buff removed", got.defence, s.boosts)
	}
	apply(1040, 2, "PD_UP", 1.12, 2*time.Second)
	apply(1010, 1, "PD_UP", 1.08, 3*time.Second)
	if len(s.boosts) != 2 || s.boosts[1040].priority != 2 {
		t.Fatal("weaker replacement", s.boosts)
	}
	apply(1010, 1, "PD_UP", 1.08, 20*time.Minute+2*time.Second)
	if s.boosts[1010].id != 1010 || s.boosts[1040].id != 0 {
		t.Fatal("expired effect blocked recast", s.boosts)
	}
}
