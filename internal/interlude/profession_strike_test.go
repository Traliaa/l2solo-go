package interlude

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func checkStrike(t *testing.T, d skillDefinition) {
	t.Helper()
	a := spellFixture(t, d, 2)
	now := time.Now()
	for _, n := range a.visible {
		n.data.Stats.Defence.Physical = 100
	}
	castShield(t, a, now)
	if len(a.pending) != 0 {
		t.Fatal("unarmed", d.ID)
	}
	equipTestWeapon(a, itemDef{weaponType: d.Attack.weapons[0], stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	if chargingStrike(d.ID) {
		a.health = 50
		castShield(t, a, now)
		if len(a.pending) > 0 || a.energy.level != 0 {
			t.Fatal("insufficient HP")
		}
		a.health = 600
		a.energy.set(6, now)
	}
	if d.ID == 362 {
		a.health = 600
	}
	if d.ID == 81 {
		a.health = 399
		castShield(t, a, now)
		if len(a.pending) > 0 || a.health != 399 {
			t.Fatal("HP threshold")
		}
		a.health = 600
	}
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("no strike", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(k int) int {
			if k == 100 {
				return 0
			}
			return k / 2
		}); err != nil {
			t.Fatal(err)
		}
	}
	if d.ID == 30 {
		w := d.Attack
		if w.rank != 37 || w.magicLevel != 74 || w.power != 5479 || w.blow != 30 || w.physicalCrit != 20 || w.cool != 720 || w.hit != 1080 || w.reuse != 11000 || w.reach != 40 || w.escape != 400 || w.cost != 125 || !w.follow || w.fullLethal != 4 || w.halfLethal != 1 {
			t.Fatal("Backstab", w)
		}
	} else if d.ID == 263 {
		w := d.Attack
		if w.rank != 37 || w.reach != 40 || w.cost != 75 || w.halfLethal != 0 || w.blow != 20 || w.physicalCrit != 0 || w.cool != 720 || w.lethalRoll(w.magicLevel+6, 1, 49999) != fullLethal || w.lethalRoll(w.magicLevel, 1, 50000) != noLethal || w.lethalRoll(w.magicLevel+7, 1, 0) != noLethal {
			t.Fatal("Deadly Blow", w)
		}
	} else if lethalSkill(d.ID) {
		if d.Attack.magicLevel != 76 || d.Attack.reach != map[int32]int32{343: 900, 344: 40}[d.ID] || d.Attack.cost != map[int32]int32{343: 170, 344: 85}[d.ID] || d.Attack.fullLethal != map[int32]int32{343: 6, 344: 8}[d.ID] || d.Attack.halfLethal != 2 {
			t.Fatal("lethal properties", d.ID)
		}
	}
	if d.ID == 81 && (a.health != 201 || a.controlled(a.ready, false)) {
		t.Fatal("Punch of Doom", a.health)
	}
	if chargingStrike(d.ID) {
		if a.health != 550 || a.energy.level != 7 || a.mp != 495 || d.Attack.reach != 600 || d.Attack.escape != 1100 || d.Attack.physicalCrit != 10 || d.Attack.power != 0 {
			t.Fatal("charging strike", d.ID, a.health, a.mp, a.energy)
		}
		old := a.energy
		if !a.canUsePhysical(a.ready.Add(time.Minute), d.Attack) {
			t.Fatal("full charge blocked attack")
		}
		a.gainCharge(d.Attack.focusLimit, a.ready.Add(time.Minute))
		if old != a.energy {
			t.Fatal("refreshed full charge")
		}
	}
	if d.ID == 19 || d.ID == 101 {
		w := d.Attack
		if w.reach != 900 || w.escape != 1400 || w.cool != 1000 || w.hit != 3000 || !w.overHit || d.ID == 19 && (w.physicalCrit != 20 || w.reuse != 25000) || d.ID == 101 && (w.cancelRate != 40 || w.reuse != 10000) {
			t.Fatal("archer skill", w)
		}
	}
	if d.ID == 354 && a.visible[29].curseFactor("SPEED_DOWN") != 0.5 {
		t.Fatal("missing slow")
	}
	if d.ID == 369 {
		evasion := func() int32 { stats, _, _ := a.attributes(); return stats.evasion }
		before := evasion()
		if a.boosts[369].until != a.ready.Add(30*time.Second) || !a.expireBoosts(a.ready.Add(30*time.Second)) || evasion() != before-6 {
			t.Fatal("evade shot", before, evasion())
		}
	}
	if stunStrike(d.ID) && a.visible[29].curses["STUN"].npcCurse == nil {
		t.Fatal("missing stun", d.ID)
	}
	if d.ID == 362 {
		n := a.visible[29]
		if a.health != 262 || n.stunDefence(a.ready) != .7 || n.spellDefence(a.ready) != .7 || n.stunDefence(a.ready.Add(9*time.Second)) != 1 || n.spellDefence(a.ready.Add(9*time.Second)) != 1 {
			t.Fatal("armor crush", a.health)
		}
	}
	if d.ID == 95 {
		if a.visible[29].hp != 10000 || a.visible[29].curseFactor("SPEED_DOWN") != .7 {
			t.Fatal("cripple")
		}
		return
	}
	if a.visible[29].hp >= 10000 || a.visible[30].hp != 10000 || a.mp != 500-d.Attack.cost {
		t.Fatal("strike", d.ID, a.mp, a.visible[29].hp)
	}
}

func checkRankTraining(t *testing.T, s *play, teacher, skill int32) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(menu string) {
		careerVisit(t, s, teacher)
		must(s.process(s.ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_%s", s.pageSource.id, menu))))
		if s.trainer != s.pageSource.id {
			t.Fatal("trainer", menu)
		}
	}
	open("SkillList")
	base := int32(37)
	if skill == 99 {
		base = 2
	}
	for rank := int32(1); rank <= base; rank++ {
		must(s.process(s.ctx, packet{0x6c}.ints(skill, rank, 0)))
		if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == skill && d.DisplayLevel == rank }) {
			t.Fatal("learn rank", skill, rank)
		}
	}
	open("EnchantSkillList")
	req := func(op uint16, rank int32) packet { return packet{0xd0}.short(op).ints(skill, rank) }
	apply := func(rank int32, roll int) {
		must(s.process(s.ctx, req(6, rank)))
		if s.summonQuote == nil || s.summonQuote.Rank != rank {
			t.Fatal("quote", rank)
		}
		must(s.enchantRequest(req(7, rank), func(int) int { return roll }))
		must(s.process(s.ctx, req(7, rank)))
	}
	xp, sp := s.selected.Xp, s.selected.Sp
	must(s.process(s.ctx, req(6, 102)))
	if s.summonQuote != nil {
		t.Fatal("skipped rank")
	}
	apply(101, 96)
	if s.count(6622) != 1 || s.selected.Xp != xp-3060000 || s.selected.Sp != sp-306000 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
		return d.ID == skill && (skill == 99 && d.Attack.modifier.duration > 1200*time.Second || skill != 99 && d.Attack.power == 2151) && d.DisplayLevel == 101
	}) {
		t.Fatal("power", skill)
	}
	must(s.process(s.ctx, req(6, 141)))
	if s.summonQuote != nil {
		t.Fatal("route switch")
	}
	apply(102, 99)
	if s.count(6622) != 1 || s.selected.Xp != xp-3060000 || s.selected.Sp != sp-306000 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == skill && d.DisplayLevel == base }) {
		t.Fatal("reset", skill)
	}
	apply(141, 0)
	if s.count(6622) != 0 || s.selected.Xp != xp-6120000 || s.selected.Sp != sp-612000 {
		t.Fatal("cost", skill)
	}
}

func TestEnergyDuel(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		w := &attackSkill{id: 6, rank: 1, energyMin: 2, energySpend: 2, weapons: []string{"DUAL"}, power: 200, reach: 40, escape: 400, hit: 1200, reuse: 3000, cost: 12, physicalCrit: 15}
		a, b := shieldPair(t, skillDefinition{ID: 6, DisplayID: 6, DisplayLevel: 1, Attack: w}, 16)
		equipTestWeapon(a, itemDef{weaponType: "DUAL", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		a.mp = 80
		now := time.Now()
		a.energy.set(4, now)
		castShield(t, a, now)
		if len(a.pending) != 0 {
			t.Fatal("not paired")
		}
		stop, err := a.game.BeginPvP(1, 2, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(stop)
		for _, s := range []*play{a, b} {
			if err = s.syncMatch(); err != nil {
				t.Fatal(err)
			}
		}
		syncPlayers(t, a, b, a)
		b.matchCP = 50000
		a.energy.set(1, now)
		castShield(t, a, now)
		if len(a.pending) != 0 {
			t.Fatal("missing charges")
		}
		a.energy.set(4, now)
		a.shots.loaded[1] = 100
		castShield(t, a, now)
		if len(a.pending) != 1 || a.mp != 80 {
			t.Fatal("start", len(a.pending), a.mp, a.health, a.target)
		}
		if cancel {
			stop()
		}
		for len(a.pending) > 0 {
			h := a.pending[0]
			a.pending = a.pending[1:]
			if err = h.support(h.at); err != nil {
				t.Fatal(err)
			}
		}
		if cancel {
			if a.energy.level != 4 || a.mp != 80 || a.shots.loaded[1] == 0 || len(b.seat.hits) != 0 {
				t.Fatal("stale hit")
			}
			continue
		}
		if a.energy.level != 2 || a.mp != 68 || a.shots.loaded[1] != 0 || len(b.seat.hits) != 1 {
			t.Fatal("payment", a.mp, a.energy)
		}
		if err = b.matchTick(); err != nil || b.matchCP == 50000 {
			t.Fatal("CP", err)
		}
		dmg, _ := a.matchDamage(now, template{attack: 50}, &peerView{defence: 77}, w, pvpPhysical, 2, 1.25, func(k int32) int32 { return k / 2 })
		if dmg != 750 {
			t.Fatal("pvp boost", dmg)
		}
	}
}

// Use the trainer's actual learned ranks and inventory. Only the opponent
// and the weapon fixture are synthetic. Stone transactions reload the bag.
func checkDuelTraining(t *testing.T, a *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	other := *a.selected
	other.ObjectID++
	other.Name = "Opponent"
	other.PosX += 12
	b := &play{ctx: a.ctx, inside: true, game: a.game, selected: &other, stream: &stream{Conn: &packetSink{}}}
	b.enter()
	defer b.leave()
	syncPlayers(t, b, a, b)
	stop, err := a.game.BeginPvP(a.actor.id, b.actor.id, false)
	must(err)
	defer stop()
	must(a.syncMatch())
	must(b.syncMatch())
	syncPlayers(t, a, b, a)
	clickPlayer(t, a, b.actor.id)
	now := time.Now().Add(-30 * time.Minute)
	for _, d := range a.learned {
		w := d.Attack
		if w == nil || !w.dealsPhysicalDamage() && w.id != 95 || !fighterStrike(d.ID) && !energySkill(d.ID) {
			continue
		}
		now = now.Add(time.Minute)
		bag := a.bag()
		for i := range bag {
			if bag[i].EquippedSlot == 7 {
				bag[i].EquippedSlot = -1
			}
		}
		test := held{def: itemDef{weaponType: w.weapons[0], stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}}}
		test.EquippedSlot = 7
		a.bags[a.actor.id] = append(bag, test)
		a.mp = 2000
		a.health = 3000
		charges := max(1, w.energyMin)
		a.energy.set(charges, now)
		b.matchCP = 1000000
		before := a.count(5589)
		cast := packet{0x2f}.ints(d.ID, 0).bytes(0)
		must(a.action(cast, now))
		must(a.action(cast, now))
		for range 2 {
			if len(a.pending) != 1 || a.pending[0].support == nil {
				t.Fatal("duel phase", d.ID, a.target, len(a.pending), a.count(5589))
			}
			h := a.pending[0]
			a.pending = nil
			must(h.support(h.at))
		}
		expected := charges - w.energySpend
		if w.focusLimit > 0 {
			expected++
		}
		if len(b.seat.hits) != 1 || a.energy.level != expected || a.health != 3000-float64(w.hpCost) || a.mp != 2000-w.cost || before-a.count(5589) != w.consumeCount {
			t.Fatal("duel price", d.ID, a.energy.level, a.mp, before, a.count(5589))
		}
		must(b.matchTickAt(a.ready))
		if w.id != 344 && (b.matchCP >= 1000000) != (w.id == 95) {
			t.Fatal("missed opponent", d.ID)
		}
	}
	stop()
	must(a.syncMatch())
	a.energy.expire(time.Now())
	must(a.loadBags(a.ctx))
}
func TestDuelStun(t *testing.T) {
	a, b := peerPair(t)
	a.publishPeer()
	b.publishPeer()
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err = b.syncMatch(); err != nil {
		t.Fatal(err)
	}
	w := &attackSkill{id: 281, rank: 1, magicLevel: 40, activation: 50, levelBonus: 1, trait: "SHOCK", curse: &npcCurse{group: "STUN", priority: 1, life: 9 * time.Second, con: true}}
	v := &peerView{level: 40, con: 40}
	if !w.affectsPeer(v, 24) || w.affectsPeer(v, 25) {
		t.Fatal("chance cap")
	}
	v.traits.shock = 1.8
	if w.affectsPeer(v, 9) || !w.affectsPeer(v, 8) {
		t.Fatal("shock resistance")
	}
	now := time.Now()
	b.pending = []impact{{at: now.Add(time.Second)}}
	b.seat.hits <- matchHit{damage: 2, animation: packet{5}, debuff: w}
	if err = b.matchTickAt(now); err != nil || len(b.pending) != 0 || !b.controlled(now, false) || b.controlled(now.Add(9*time.Second), false) || a.controlled(now, false) {
		t.Fatal("stun delivery", err)
	}
}

func checkFighterSelf(t *testing.T, d skillDefinition) {
	t.Helper()
	if chargeDefence(d.ID) {
		checkChargeDefence(t, d)
		return
	}
	if reactionSkill(d.ID) {
		checkReaction(t, d)
		return
	}
	if shieldMirror(d.ID) {
		checkMirror(t, d)
		return
	}
	a := spellFixture(t, d, 1)
	now := time.Now()
	if daggerFocus(d.ID) {
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 500 || !a.skillReuse[d.ID].IsZero() {
			t.Fatal("focus without dagger", d.ID)
		}
	}
	if spiritTotem(d.ID) {
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 500 {
			t.Fatal("totem without fists", d.ID)
		}
	}
	if pinchSkill(d.ID) {
		a.health = 1501
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 500 {
			t.Fatal("above 30%", d.ID)
		}
		a.health = 1500
	}
	if d.Attack.energySpend > 0 {
		castShield(t, a, now)
		if len(a.pending) > 0 {
			t.Fatal("no charge", d.ID)
		}
		a.energy.set(3, now)
	}
	if d.ID == 451 {
		castShield(t, a, now)
		if len(a.pending) > 0 {
			t.Fatal("no dual")
		}
	}
	if d.ID == 461 {
		a.boosts = map[int32]herbEffect{1: {group: "ROOT_MAGICALLY", priority: 3, until: now.Add(time.Minute)}, 2: {group: "SPEED_DOWN", priority: 1, until: now.Add(time.Minute)}, 3: {group: "ROOT_PHYSICALLY", priority: 4, until: now.Add(time.Minute)}}
	}
	kind := "DUAL"
	if fighterSpirit(d.ID) {
		kind = "DUALFIST"
		if daggerFocus(d.ID) {
			kind = "DAGGER"
		}
		if bowSpirit(d.ID) {
			kind = "BOW"
		}
	}
	equipTestWeapon(a, itemDef{weaponType: kind, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325, "critRate": 10}})
	before, _, _ := a.attributes()
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 || a.pending[0].support == nil {
			t.Fatal("self cast", d.ID, before.pass.weapon)
		}
		h := a.pending[0]
		a.pending = nil
		if err := h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	if a.mp != 500-d.Attack.cost-d.Attack.initial || d.Attack.energySpend > 0 && a.energy.level != 3-d.Attack.energySpend {
		t.Fatal("self payment", d.ID)
	}
	after, _, _ := a.attributes()
	if fighterSpirit(d.ID) {
		if a.boosts[d.ID].spirit == nil || d.ID == 420 && a.health != 1500-float64(d.Attack.hpCost) {
			t.Fatal("spirit payment or effect", d.ID, a.health)
		}
	}
	switch d.ID {
	case 355, 356, 357:
		if d.Attack.cost != 36 || d.Attack.reuse != 120000 || d.Attack.hit != 2000 || !a.boosts[d.ID].until.Equal(a.ready.Add(120*time.Second)) {
			t.Fatal("focus cast parameters", d.ID)
		}
		if d.ID == 355 {
			w := &attackSkill{id: 16, blow: 25}
			cast := after.castDefinition(skillDefinition{Attack: w})
			if cast.Attack.blow != 40 || w.blow != 25 || before.crit <= after.crit || after.criticalPosition(1.2) != 1.9 {
				t.Fatal("Focus Death", before.crit, after.crit, cast.Attack.blow)
			}
		}
	case 461:
		if _, ok := a.boosts[1]; ok || a.boosts[3].priority != 4 || (a.boosts[2].priority > 0) != (d.DisplayLevel == 1) {
			t.Fatal("dispel", a.boosts)
		}
		return
	case 451:
		if after.run-before.run != []int32{0, 40, 66}[d.DisplayLevel] {
			t.Fatal("speed", before.run, after.run)
		}
	case 78:
		if after.attack <= before.attack {
			t.Fatal("war cry", before.attack, after.attack)
		}
	case 297:
		if after.pSpeed <= before.pSpeed || a.boosts[297].pvpPhysical != []float64{0, 1.05, 1.1}[d.DisplayLevel] {
			t.Fatal("dualist spirit")
		}
		equipTestWeapon(a, itemDef{weaponType: "SWORD", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		sword, _, _ := a.attributes()
		if sword.pSpeed != before.pSpeed {
			t.Fatal("sword haste")
		}
	}
	a.expireBoosts(a.ready.Add(d.Attack.modifier.duration))
	if a.boosts[d.ID].id != 0 {
		t.Fatal("expired self buff", d.ID)
	}
}

func TestFighterDamageBoundary(t *testing.T) {
	a, _ := peerPair(t)
	now := time.Now()
	v := &peerView{defence: 76, heading: 32768, point: point{x: 50}, blockAngle: 360, blockRate: 100, blockDef: 100}
	stats := template{attack: 50}
	punch := &attackSkill{id: 81, physicalCrit: 25, power: 100}
	hit := func(roll int32) int32 {
		dmg, _ := a.matchDamage(now, stats, v, punch, pvpPhysical, 1, 1, func(k int32) int32 { return min(k-1, roll) })
		return dmg
	}
	if hit(249) != 300 || hit(250) != 150 {
		t.Fatal("punch critical threshold", hit(249), hit(250))
	}
	a.boosts = map[int32]herbEffect{297: {until: now.Add(time.Minute), pvpPhysical: 1.10}}
	if hit(250) != 165 {
		t.Fatal("duelist multiplier", hit(250))
	}
}

func TestThirdStrikeInteractions(t *testing.T) {
	a, _ := peerPair(t)
	now := time.Now()
	v := &peerView{defence: 76, heading: 32768, point: point{x: 50}, blockAngle: 360, blockRate: 40, blockDef: 76}
	hit := func(w *attackSkill, draw int32) int32 {
		dmg, _ := a.matchDamage(now, template{attack: 50}, v, w, pvpPhysical, 1, 1, func(k int32) int32 { return min(k-1, draw) })
		return dmg
	}
	// A bow raises the shield rate from 40 to 52. This roll misses both critical thresholds.
	shot := &attackSkill{id: 369, power: 50}
	if hit(shot, 51) != 50 || hit(shot, 52) != 100 {
		t.Fatal("bow block boundary", hit(shot, 51), hit(shot, 52))
	}
	rage := &attackSkill{id: 345, focusLimit: 7, physicalCrit: 10}
	if hit(rage, 51) != 100 || !rage.dealsPhysicalDamage() {
		t.Fatal("missing weapon damage")
	}
	a.energy.set(6, now)
	a.gainCharge(7, now)
	capped := a.energy
	a.gainCharge(7, now.Add(time.Minute))
	if capped.level != 7 || a.energy != capped || a.energy.current(now.Add(10*time.Minute)) != 0 {
		t.Fatal("charge cap or expiry")
	}
	weaker := herbEffect{id: 4, group: "SPEED_UP_SPECIAL", priority: 1, until: now.Add(time.Minute)}
	if !a.applyModifier(now, weaker) || !a.applyModifier(now, shot.evadeEffect(now)) || a.boosts[4].id != 0 || a.applyModifier(now, weaker) {
		t.Fatal("evasion priority")
	}
	if !a.expireBoosts(now.Add(30*time.Second)) || !a.applyModifier(now.Add(30*time.Second), weaker) {
		t.Fatal("evasion expiry")
	}
}
