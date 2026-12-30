package interlude

import (
	"os"
	"testing"
	"time"
)

func cleanseRank(id int32) skillDefinition {
	d := aidRank(id)
	d.Attack.cure = 3
	if id == 1012 {
		d.Attack.heal = 0
	}
	return d
}

func cleanseDot(id, priority int32, now time.Time) herbEffect {
	w := attackSkill{id: id, rank: 1, cleansable: true, curse: &npcCurse{group: monsterDotSpecs[id].group, priority: priority, life: time.Minute, period: 2 * time.Second, value: 5}}
	return w.dotEffect(now)
}

func TestBartzCleanseDelivery(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_CLEANSE", "1")
	for _, tc := range []struct {
		name                string
		poison, bleed, want int32
	}{
		{"poison", 3, 0, 1012}, {"bleed", 0, 3, 1020}, {"both", 2, 3, 1020}, {"strong bleed", 2, 4, 1012}, {"strong poison", 4, 2, 1020},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h, g := aidPair(t)
			h.learned = []skillDefinition{cleanseRank(1020), cleanseRank(1012)}
			now := time.Now()
			h.regen = now.Add(time.Hour)
			if tc.poison > 0 {
				g.applyModifier(now, cleanseDot(4035, tc.poison, now))
			}
			if tc.bleed > 0 {
				g.applyModifier(now, cleanseDot(4088, tc.bleed, now))
			}
			g.publishPeer()
			before := len(g.boosts)
			used, err := p.bartzCleanse(now)
			if err != nil || !used || len(h.pending) != 1 || h.pending[0].spell.id != tc.want {
				t.Fatal("cast", used, err, h.pending)
			}
			tickShield(t, h, h.ready)
			if len(g.boosts) != before || h.mp != 70 || !g.actor.pendingCure() {
				t.Fatal("wrong payment or guest delivery", len(g.boosts), h.mp)
			}
			if used, err = p.bartzCleanse(now.Add(5 * time.Second)); used || err != nil {
				t.Fatal("repeated cure before delivery", err)
			}
			if err = g.updateLife(h.ready); err != nil {
				t.Fatal(err)
			}
			if (g.boosts[4035].id != 0) != (tc.poison > 3) || (g.boosts[4088].id != 0) != (tc.bleed > 3) || g.actor.pendingCure() {
				t.Fatal("wrong dispel", g.boosts)
			}
		})
	}
}

func TestBartzCleanseLimits(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_CLEANSE", "1")
	for _, mode := range []string{"off", "disabled", "unlearned", "bleeding", "rank", "too strong", "not dispellable", "expired", "expires during cast", "left", "range", "low mp", "reuse", "dead", "self"} {
		t.Run(mode, func(t *testing.T) {
			p, h, g := aidPair(t)
			h.learned = []skillDefinition{cleanseRank(1012)}
			now := time.Now()
			dot := cleanseDot(4036, 2, now)
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_CLEANSE", "0")
			case "disabled":
				h.learned[0].disabled = true
			case "unlearned":
				h.learned = nil
			case "bleeding":
				dot = cleanseDot(4088, 2, now)
			case "rank":
				h.learned[0].DisplayLevel = 2
			case "too strong":
				dot.priority = 4
			case "not dispellable":
				dot.cleansable = false
			case "expired":
				dot.until = now
			case "expires during cast":
				dot.until = now.Add(800 * time.Millisecond)
			case "left":
				g.actor.party.Store(nil)
			case "range":
				g.selected.PosX += 600
			case "low mp":
				h.mp = 19
			case "reuse":
				h.startReuse(1012, 1, now, 1000)
			case "dead":
				g.health = 0
			case "self":
				g = h
			}
			g.applyModifier(now, dot)
			g.publishPeer()
			if used, err := p.bartzCleanse(now); err != nil || used != (mode == "self") {
				t.Fatal("eligibility", used, err)
			}
		})
	}
}

func TestBartzCleanseMonsterPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires CT0 skill pack")
	}
	var pack gamePack
	if err := pack.readMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("L2SOLO_BARTZ_CLEANSE", "1")
	for _, key := range [][2]int32{{4035, 1}, {4088, 3}} {
		p, h, g := aidPair(t)
		d := cleanseRank(1020)
		d.DisplayLevel, d.Attack.rank, d.Attack.cure = 27, 27, 9
		h.learned = []skillDefinition{d}
		now := time.Now()
		w := pack.dots[key]
		if w == nil || !g.applyModifier(now, w.dotEffect(now)) {
			t.Fatal(key)
		}
		g.publishPeer()
		if used, err := p.bartzCleanse(now); err != nil || !used {
			t.Fatal("monster cure", key, err, g.boosts)
		}
	}
}
