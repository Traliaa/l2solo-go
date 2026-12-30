package interlude

import (
	"math"
	"testing"
	"time"
)

func checkOffense(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	w := d.Attack
	if w == nil || d.ID == 1083 && w.rank != 4 {
		t.Fatal("offense rank", d.ID)
	}
	a := spellFixture(t, d, 3)
	a.health = 1000
	cast := func() {
		if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	if w.consumeID != 0 {
		a = s
		a.ready = time.Time{}
		a.visible = spellFixture(t, d, 3).visible
		a.hp = map[int32]int32{}
		for _, n := range a.visible {
			n.point = position(a.selected)
			a.hp[n.id] = n.hp
		}
		a.target = 29
		if summonArea(d.ID) {
			before := a.count(3031)
			cast()
			if len(a.pending) > 0 || a.count(3031) != before {
				t.Fatal("cast without servitor")
			}
			a.pet = petView{id: 37, pos: position(a.selected), template: &petTemplate{npc: &npcData{}, summon: &summonSpec{}}}
			a.companion.hp = 50
			defer func() { a.pet = petView{}; a.companion = siegeCompanion{} }()
		}
	}
	if d.ID == 1298 {
		a.health = 505
		cast()
		if len(a.pending) > 0 {
			t.Fatal("lethal HP payment")
		}
		a.health = 1000
	}
	if d.ID >= 1288 && d.ID <= 1291 {
		cast()
		if len(a.pending) > 0 || a.mp != 500 {
			t.Fatal("missing seed gate", d.ID)
		}
		a.visible[29].data.Stats.Defence.Magic = 500
		first := max(1285, d.ID-4)
		last := first
		if d.ID == 1288 {
			last++
		}
		a.seeds.add(first, now.Add(time.Millisecond))
		a.seeds.add(last, now.Add(time.Millisecond))
	}
	n := a.visible[29]
	near := a.visible[30]
	far := a.visible[31]
	far.x += 1200
	if d.ID == 1049 || singleUndead(d.ID) {
		cast()
		if len(a.pending) > 0 || a.mp != 500 {
			t.Fatal("accepted non-undead target")
		}
		n.data.Race = "UNDEAD"
		near.data.Race = "UNDEAD"
	}
	if areaInstant(d.ID) {
		for _, mob := range []*npc{n, near, far} {
			mob.running = true
			mob.hate = map[*participant]int64{a.actor: 50}
			mob.ready = now.Add(time.Minute)
			mob.magic = &monsterMagic{target: a.actor, spell: &attackSkill{id: 4035}}
			for _, slot := range w.dispelSlots {
				mob.setCurse(now, &npcCurse{group: slot, life: time.Minute}, point{}, nil)
			}
		}
	}
	if d.ID == 1417 {
		n.victim = a.actor
		near.victim = a.actor
	}
	if d.ID == 1210 || d.ID == 1399 {
		for _, mob := range []*npc{n, near} {
			mob.data.Stats.Defence.Magic = 500
			mob.data.Stats.HP.MP = 500
		}
	}
	before := a.count(w.consumeID)
	mp, hp := a.mp, a.health
	cast()
	if len(a.pending) != 1 || before-a.count(w.consumeID) != w.consumeCount {
		t.Fatal("cast", d.ID, len(a.pending), before, a.count(w.consumeID))
	}
	if w.consumeID != 0 || d.ID == 1181 {
		cast()
		if len(a.pending) != 1 || before-a.count(w.consumeID) != w.consumeCount {
			t.Fatal("duplicate cost", d.ID)
		}
	}
	cost := a.pending[0].spell
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("cancelled", d.ID)
		}
		h := a.pending[0]
		a.pending = nil
		now = h.at
		if err := a.elementImpact(h, now, func(int) int { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	if mp-a.mp != cost.initial+cost.cost || w.hpCost > 0 && hp-a.health != 505 {
		t.Fatal("cost", d.ID)
	}
	if d.ID == 1210 || d.ID == 1399 {
		if n.hp != 10000 || near.hp != 10000 || n.magic == nil || near.magic == nil || n.magic.mp >= 500 || near.magic.mp >= 500 || far.magic != nil {
			t.Fatal("mana damage", d.ID)
		}
		if d.ID == 1210 {
			c := n.curses["DOT_MP"]
			before := n.magic.mp
			n.tickCurses(c.next)
			if n.magic.mp >= before || n.hp != 10000 {
				t.Fatal("mana tick", before, n.magic.mp)
			}
			n.tickCurses(c.until)
			if len(n.curses) != 0 {
				t.Fatal("seal expired")
			}
		}
		return
	}
	if d.ID == 1417 && (n.victim != nil || near.victim != nil) {
		t.Fatal("flash cancellation")
	}
	if areaInstant(d.ID) {
		for _, mob := range []*npc{n, near, far} {
			affected := mob == n || mob == near && w.area > 0
			switch d.ID {
			case 1412:
				if (mob.magic.target == nil) != affected {
					t.Fatal("spell turning")
				}
			case 1105, 1213:
				if mob.running == affected || len(mob.hate) != 1 || mob.hp != 10000 {
					t.Fatal("mirage")
				}
			case 1273:
				if (len(mob.hate) == 0) != affected {
					t.Fatal("serenade")
				}
			case 1381:
				if (mob.fleeOnce != nil) != affected || (mob.magic.target == nil) != affected || len(mob.curses) != 0 {
					t.Fatal("run away")
				}
			default:
				if (len(mob.curses) == 0) != affected {
					t.Fatal("dispel")
				}
			}
		}
		return
	}
	if w.id == 1181 && (n.hate[a.actor] < int64(w.hate) || near.hate[a.actor] < int64(w.hate) || far.hate[a.actor] != 0) {
		t.Fatal("Flame Strike area threat")
	}
	if (w.id == 1159 || w.id == 1231 || w.id == 1031 || w.id == 1172 || wizardBolt(w.id) || w.id == 1069 || w.id == 1201) && (w.hate <= 0 || n.hate[a.actor] < int64(w.hate)) {
		t.Fatal("missing spell threat", w.id, n.hate)
	}
	if w.power > 0 && n.hp >= 10000 || w.power == 0 && n.hp != 10000 || far.hp != 10000 || len(far.curses) != 0 {
		t.Fatal("damage", d.ID, n.hp)
	}
	if (len(near.curses) > 0 || near.hp < 10000) != (w.area > 0) {
		t.Fatal("area", d.ID)
	}
	if w.consumeID != 0 && a.count(w.consumeID) == 0 {
		now = a.skillReuse[w.id].Add(time.Second)
		if now.Before(a.ready) {
			now = a.ready.Add(time.Second)
		}
		beforeMP := a.mp
		cast()
		if len(a.pending) != 0 || a.mp != beforeMP {
			t.Fatal("accepted without reagent", d.ID)
		}
		now = a.ready
	}
	if w.curse == nil {
		if w.drain > 0 && a.health <= hp {
			t.Fatal("drain")
		}
		return
	}
	c, ok := n.curses[w.curse.group]
	if !ok {
		t.Fatal("missing debuff", d.ID)
	}
	if w.curse.blocksTrait {
		n.setCurse(now.Add(time.Second), c.npcCurse, point{}, nil)
		if n.curses[c.group].until != c.until {
			t.Fatal("ignored trait immunity", d.ID)
		}
	}
	switch d.ID {
	case 1336:
		if c.group != "SILENCE_ALL" || c.life != 30*time.Second {
			t.Fatal("doom")
		}
	case 1337:
		if n.activeFactor("PD_UP", now) != .7 || n.spellDefence(now) != 1 || n.accuracyPenalty() != 0 || n.curseFactor("MA_DOWN") != .7 || n.curseFactor("vortexCast") != .8 || n.curseFactor("SPEED_DOWN") != .9 || n.curseFactor("mCritRate") != .7 {
			t.Fatal("abyss")
		}
	case 1338:
		before := n.magic.mp
		n.tickCurses(c.next)
		if n.hp != 10000 || n.magic.mp >= before || n.spellCost(now, 100, true) != 130 || n.spellCost(now, 100, false) != 110 || n.spellCost(c.until, 100, true) != 100 {
			t.Fatal("chaos", before, n.magic.mp)
		}
	case 1366:
		if n.curseFactor("SPEED_DOWN") != .8 || n.curseFactor("ATTACK_TIME_UP") != .7 || n.curseFactor("PA_DOWN") != .9 || n.spellDefence(now) != .7 || n.accuracyPenalty() != 6 || n.curseFactor("critRate") != .7 || n.curseFactor("critDmg") != .7 {
			t.Fatal("despair")
		}
	case 1367, 1291:
		if n.receivedHeal(now, 100) != 50 || n.receivedHeal(c.until, 100) != 100 {
			t.Fatal("heal effect")
		}
	case 1290:
		if n.curseFactor("SPEED_DOWN") != .5 {
			t.Fatal("blizzard")
		}
	case 1289:
		before := n.hp
		n.tickCurses(now.Add(666 * time.Millisecond))
		if n.hp >= before {
			t.Fatal("inferno")
		}
	case 1071, 1074, 1083, 1223, 1383, 1384, 1385:
		i := map[int32]int32{1071: 1, 1074: 2, 1083: 0, 1223: 3, 1383: 0, 1384: 1, 1385: 2}[d.ID]
		sub := 30.
		if d.ID == 1083 {
			sub = 25
		}
		if c.resist[i] != -sub || c.resist[i^1] != 15 {
			t.Fatal(d.ID, c.resist)
		}
		test := &attackSkill{element: i, elementPower: 20}
		normal := n.elementBonus(test, c.until)
		boosted := n.elementBonus(test, now)
		if boosted <= normal {
			t.Fatal("surrender", d.ID)
		}
		n.setCurse(now, c.npcCurse, point{}, nil)
		if d.ID == 1083 {
			var fire *attackSkill
			for _, lesson := range s.learned {
				if lesson.ID == 1230 {
					fire = lesson.Attack
				}
			}
			if fire == nil {
				t.Fatal("missing Prominence")
			}
			caster, _, weapon := a.attributes()
			hit := func(at time.Time) int32 {
				return elementDamage(caster, n, fire, 1, n.elementBonus(fire, at), weapon != 20, at, func(limit int) int { return limit / 2 })
			}
			if hit(now) <= hit(c.until) {
				t.Fatal("Prominence unchanged after Surrender")
			}
		}
		if n.elementBonus(test, now) != boosted {
			t.Fatal("stacked same surrender")
		}
		n.setCurse(now, &npcCurse{group: "vortex", life: time.Second, vortex: &vortexEffect{element: i, resistance: 20}}, point{}, nil)
		if n.elementBonus(test, now) <= boosted {
			t.Fatal("vortex interaction")
		}
		test.element = i ^ 1
		if n.elementBonus(test, now) >= normal {
			t.Fatal("opposite element")
		}
	case 1382, 1263:
		if math.Abs(n.spellDefence(now)-.77) > 1e-6 {
			t.Fatal("gloom")
		}
	case 1247:
		n.hp = 5000
		n.regen = now.Add(regenPeriod)
		n.regenerate(now.Add(2 * regenPeriod))
		if n.hp != 5000 {
			t.Fatal("scourge")
		}
		n.regenerate(c.until.Add(regenPeriod))
		if n.hp <= 5000 {
			t.Fatal("regeneration not restored")
		}
	case 1248:
		if n.curseFactor("REUSE_DELAY_UP") != 3 {
			t.Fatal("suspension")
		}
	case 1358, 1360:
		if n.activeFactor("PD_UP", now) != .9 {
			t.Fatal("block shield")
		}
	case 1359, 1361:
		if n.curseFactor("SPEED_DOWN") != .9 {
			t.Fatal("block wind walk")
		}
	case 1096, 1222:
		if n.accuracyPenalty() <= 0 {
			t.Fatal("chaos")
		}
	case 105, 1236, 1099, 102, 127, 1160:
		if n.curseFactor("SPEED_DOWN") >= 1 {
			t.Fatal("slow")
		}
	case 1104:
		if n.curseFactor("ATTACK_TIME_UP") >= 1 {
			t.Fatal("winter")
		}
	case 122:
		if math.Abs(n.activeFactor("PD_UP", now)-.77) > 1e-6 {
			t.Fatal("hex")
		}
	case 115:
		if n.attackPower(100, now) >= 100 {
			t.Fatal("break")
		}
	case 1269:
		if n.receivedHeal(now, 100) != 50 {
			t.Fatal("disease")
		}
	case 1386:
		if math.Abs(n.curseFactor("vortexCast")-.77) > 1e-6 {
			t.Fatal("disruption")
		}
	case 1201:
		if !n.rooted() {
			t.Fatal("root")
		}
	case 65, 1169:
		if c.away == n.location() {
			t.Fatal("fear destination")
		}
	case 1042, 1170:
		if c.group != "PARALYZE" {
			t.Fatal("paralysis")
		}
	case 1064:
		if c.group != "SILENCE" {
			t.Fatal("silence")
		}
	case 1049, 1208, 1246, 1272:
		if c.group == "" {
			t.Fatal("control")
		}
	case 1298:
		if n.curseFactor("SPEED_DOWN") != .55 {
			t.Fatal("slow")
		}
	case 1072, 1069, 1394:
		if c.group != "SLEEP" {
			t.Fatal("sleep")
		}
	default:
		before := n.hp
		n.tickCurses(c.next)
		if n.hp >= before {
			t.Fatal("no tick", d.ID)
		}
	}
	n.tickCurses(c.until)
	if len(n.curses) != 0 {
		t.Fatal("expiry", d.ID)
	}
}

func TestOffenseCenters(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 24)
	now := time.Now()
	a.pet = petView{id: 37, pos: position(a.selected), template: &petTemplate{npc: &npcData{}, summon: &summonSpec{}}}
	a.pet.pos.x += 500
	other := a.visible[30]
	other.x += 500
	w := &attackSkill{id: 1383, area: 200, minTargets: 10, extraTargets: 10}
	targets := a.spellTargets(nil, w, now, func(int) int { return 0 })
	if len(targets) != 1 || targets[0] != other {
		t.Fatal("not centered on summon")
	}
	w = &attackSkill{id: 1104, area: 450, aura: true}
	targets = a.spellTargets(nil, w, now, nil)
	if len(targets) != 23 {
		t.Fatal("aura truncated", len(targets))
	}
	w = &attackSkill{id: 1167, area: 200, minTargets: 9, extraTargets: 10}
	for _, r := range []int{0, 9} {
		targets = a.spellTargets(a.visible[29], w, now, func(int) int { return r })
		if len(targets) != 9+r {
			t.Fatal("cloud limit", len(targets))
		}
	}
}

func TestOffenseResistedCurse(t *testing.T) {
	w := &attackSkill{id: 1083, element: 0, activation: 80, magicLevel: 40, levelBonus: 2, escape: 1400, cost: 10, curse: &npcCurse{group: "ARMOR_FIRE", life: 30 * time.Second}}
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	h := impact{spell: w, shot: 1, targets: []*npc{n}}
	if err := a.elementImpact(h, time.Now(), func(int) int { return 99 }); err != nil {
		t.Fatal(err)
	}
	if len(n.curses) != 0 || n.hp != 10000 || a.mp != 490 || n.hate[a.actor] != 1 {
		t.Fatal("resisted curse cost, damage or aggro")
	}
}
