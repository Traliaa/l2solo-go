package interlude

import (
	"math"
	"testing"
	"time"
)

func checkDefensiveSkill(t *testing.T, s *play, id int32) {
	t.Helper()
	toggle := func() {
		if err := s.process(s.ctx, packet{0x2f}.ints(id, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	mp := s.mp
	orig, _, _ := s.attributes()
	toggle()
	if len(s.stances) != 1 || s.stances[0].id != id {
		t.Fatal("stance", id)
	}
	if id == 1262 {
		if mp-s.mp != 7 || s.stances[0].spec.transfer != 10 {
			t.Fatal("Transfer Pain", mp-s.mp)
		}
		checkTransfer(t, s)
		now := time.Now()
		spec := &summonSpec{LifeTime: 60}
		spec.template = petTemplate{npc: &npcData{Level: 40}, summon: spec, stats: map[string]int32{"org_hp": 100}}
		if err := s.spawnCompanion(&spec.template, 0, now); err != nil {
			t.Fatal(err)
		}
		hp := s.health
		packets := s.damageFrom(&npc{data: &npcData{Name: "Test"}}, 100, now, func(int32) int32 { return 0 })
		if s.health != hp-90 || s.companion.hp != 90 || len(packets) < 2 || packets[1][0] != 0x64 || le.Uint32(packets[1][len(packets[1])-4:]) != 90 {
			t.Fatal("transferred hit", hp, s.health, s.companion.hp)
		}
		if err := s.dismissPet(); err != nil {
			t.Fatal(err)
		}
	} else {
		stat, _, _ := s.attributes()
		if mp-s.mp != 35 || stat.pSpeed >= orig.pSpeed || stat.traits.reflect != 30 || stat.run >= orig.run || orig.accuracy-stat.accuracy != 4 {
			t.Fatal("Riposte", mp-s.mp, stat.traits)
		}
		n := &npc{data: &npcData{}}
		if s.riposteHit(n, 100) != 30 {
			t.Fatal("melee")
		}
		n.data.Equipment.RightHand = 14
		if s.riposteHit(n, 100) != 0 {
			t.Fatal("bow")
		}
	}
	toggle()
	if len(s.stances) != 0 {
		t.Fatal("still active")
	}
}
func checkTransfer(t *testing.T, s *play) {
	defer func() { s.pet = petView{}; s.companion = siegeCompanion{} }()
	s.pet = petView{id: 33, pos: position(s.selected), template: &petTemplate{npc: &npcData{}}}
	s.companion.hp = 50
	if d, _ := s.transferPain(101.5); d != 101.5 {
		t.Fatal("ordinary pet")
	}
	s.pet.template.summon = &summonSpec{}
	s.pet.pos.x += 1100
	if d, _ := s.transferPain(101.5); d != 101.5 {
		t.Fatal("distant servitor")
	}
	s.pet.pos.x -= 1100
	if d, p := s.transferPain(101.5); d != 91.5 || len(p) != 1 || s.companion.hp != 40 {
		t.Fatal(d, s.companion.hp)
	}
	if d, _ := s.transferPain(500); d != 461 || s.companion.hp != 1 {
		t.Fatal("lethal transfer")
	}
}
func TestTransferPain(t *testing.T) {
	a, _ := shieldPair(t, skillDefinition{}, 32)
	a.stances = []activeStance{{spec: &stanceSpec{transfer: 10}}}
	checkTransfer(t, a)
}
func TestRiposteChance(t *testing.T) {
	for _, r := range []int32{29, 30} {
		n := &npc{data: &npcData{}}
		w := &attackSkill{activation: 100, reflectable: true, curse: &npcCurse{group: "STUN", life: time.Second}}
		v := template{traits: professionTraits{reflect: 30}}
		now := time.Unix(1, 0)
		if n.acceptDebuff(w, v, nil, now, func(int32) int32 { return r }) != (r == 30) || (len(n.curses) > 0) != (r == 29) {
			t.Fatal(r)
		}
		n.tickCurses(now.Add(time.Second))
		if len(n.curses) != 0 {
			t.Fatal("expired")
		}
	}
}

func spellFixture(t *testing.T, d skillDefinition, count int32) *play {
	a, _ := shieldPair(t, d, 32)
	cls := a.game.classes[0]
	cls.mAtk = 30
	cls.mp = 500
	cls.hp = 5000
	a.game.classes[0] = cls
	a.mp = 500
	a.health = 100
	a.visible = map[int32]*npc{}
	a.hp = map[int32]int32{}
	for i := range count {
		n := &npc{id: 29 + i, hp: 10000, maxHP: 10000, point: position(a.selected), data: &npcData{Type: "Monster", Level: 1}}
		n.y += 32 + i
		n.data.Stats.Defence.Magic = 50
		n.data.Stats.HP.MP = 500
		a.visible[n.id] = n
		a.hp[n.id] = n.maxHP
	}
	a.target = 29
	return a
}
func TestElementLimit(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 21)
	now := time.Now()
	for _, r := range []int{0, 11} {
		list := a.spellTargets(a.visible[29], &attackSkill{area: 100}, now, func(int) int { return r })
		if len(list) != 5+r || list[0].id != 29 {
			t.Fatal(len(list))
		}
	}
}
func checkElementSpell(t *testing.T, d skillDefinition) {
	if d.ID == 1343 {
		checkDarkResistance(t, d)
	}
	t.Helper()
	a := spellFixture(t, d, 3)
	now := time.Now()
	w := d.Attack
	n, near, far := a.visible[29], a.visible[30], a.visible[31]
	castShield(t, a, now)
	if len(a.pending) != 1 || a.mp != 500-w.initial {
		t.Fatal("launch", d.ID, a.mp)
	}
	far.y += 3000
	impact := func() time.Time {
		if len(a.pending) != 1 {
			t.Fatal("pending", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
		return h.at
	}
	impact()
	at := impact()
	if n.hp >= 10000 || far.hp != 10000 || (near.hp < 10000) != (w.area > 0) || a.mp != 500-w.initial-w.cost {
		t.Fatal("hit", d.ID, n.hp, near.hp, far.hp, a.mp)
	}
	if w.area > 0 {
		return
	}
	if len(n.curses) != 1 || n.magic == nil || (a.health > 100) != (d.ID == 1343) {
		t.Fatal("effect", d.ID, a.health)
	}
	want := [5][4]float64{{.9, .7, .9, 0}, {.7, .9, .9, 0}, {.9, .9, .7, 0}, {1, 1, 1, 6}, {1, 1, 1, 6}}
	got := [4]float64{n.curseFactor("SPEED_DOWN"), n.curseFactor("ATTACK_TIME_UP"), n.curseFactor("vortexCast"), n.accuracyPenalty()}
	for i, x := range got {
		if math.Abs(x-want[d.ID-1339][i]) > 1e-6 {
			t.Fatal("vortex stats", d.ID, got)
		}
	}
	if chance := w.elementChance(n.data, a.game.mods, 100, 1, 1); chance != 25 {
		t.Fatal("abnormal chance", chance)
	}
	bonus := n.elementBonus(w, at)
	hp := n.hp
	for range 2 {
		n.tickCurses(at.Add(3330 * time.Millisecond))
	}
	if n.hp != hp || math.Abs(n.magic.mp-(500-12*float64(float32(3.33)))) > .0001 {
		t.Fatal("mana tick", d.ID, n.magic.mp)
	}
	n.tickCurses(at.Add(30 * time.Second))
	if len(n.curses) != 0 || n.elementBonus(w, at) >= bonus {
		t.Fatal("expiry", d.ID)
	}
}

func TestRipostePhysicalDebuff(t *testing.T) {
	w := &attackSkill{id: 4180, activation: 80, reflectable: true, curse: &npcCurse{group: "STUN", life: time.Second, con: true}}
	for _, r := range []int32{24, 25} {
		n := &npc{data: &npcData{}}
		v := template{traits: professionTraits{reflect: 30}}
		if n.acceptDebuff(w, v, nil, time.Now(), func(int32) int32 { return r }) || (len(n.curses) > 0) != (r == 24) {
			t.Fatal(r)
		}
	}
}
func TestElementSightAtLaunch(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.x += 32
	n.y -= 32
	w := &attackSkill{id: 1176, cost: 12, area: 200, escape: 1400}
	now := time.Now()
	h := impact{spell: w, launch: true, checkSight: true, targets: a.spellTargets(n, w, now, func(int) int { return 0 })}
	block := []byte{1}
	for i := range 64 {
		var z int16
		if i == 8 {
			z = 56
		}
		block = cell(block, z, 15)
	}
	geo, err := parseRegion(append(block, flatMap(0)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	a.game.geo = geo
	if err := a.elementImpact(h, now, nil); err != nil || len(a.pending) != 0 || a.mp != 500 || n.hp != 10000 {
		t.Fatal("blocked spell", err)
	}
}

func TestElementConcurrentTicks(t *testing.T) {
	start := time.Unix(100, 0)
	run := func(step time.Duration) float64 {
		n := &npc{data: &npcData{}}
		n.magic = &monsterMagic{capacity: 120, mp: 120}
		n.data.Stats.HP.MPRegen = 8
		for i, key := range []string{"fire", "wind"} {
			n.setCurse(start.Add(time.Duration(i)*time.Second), &npcCurse{group: key, period: 3330 * time.Millisecond, life: 30 * time.Second, value: 12, vortex: &vortexEffect{}}, point{}, nil)
		}
		for t := step; t <= 15*time.Second; t += step {
			n.tickCurses(start.Add(t))
		}
		return n.magic.mp
	}
	if small, batch := run(100*time.Millisecond), run(15*time.Second); small != batch {
		t.Fatal(small, batch)
	}
}
