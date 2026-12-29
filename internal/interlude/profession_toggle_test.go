package interlude

import (
	"math"
	"testing"
	"time"
)

// Buy the next rank using the normal NPC menu, including a replayed request.
func buyCareerToggle(t *testing.T, s *play, id int32) (int32, int32) {
	t.Helper()
	var rank, paid int32
	for {
		var choice skillLearn
		for _, v := range s.available() {
			if v.ID == id {
				choice = v
				break
			}
		}
		if choice.ID == 0 {
			break
		}
		if choice.Level != rank+1 || choice.Def.stance == nil {
			t.Fatal("skipped toggle", id, choice.Level)
		}
		rank = choice.Level
		before := s.selected.Sp
		for range 2 {
			if err := s.process(s.ctx, packet{0x6c}.ints(id, rank, 0)); err != nil {
				t.Fatal(err)
			}
		}
		if s.selected.Sp != before-choice.Cost {
			t.Fatal("toggle SP", id, rank)
		}
		paid += choice.Cost
	}
	want := int32(1)
	switch id {
	case 312:
		want = 8
	case 288, 424:
		want = 2
	}
	if rank != want {
		t.Fatal("toggle rank", id, rank)
	}
	return rank, paid
}

func checkCareerToggle(t *testing.T, s *play, id, rank int32) {
	t.Helper()
	toggle := func() {
		if err := s.process(s.ctx, packet{0x2f}.ints(id, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	orig, _, _ := s.attributes()
	mp := s.mp
	toggle()
	if len(s.stances) != 1 || s.stances[0].rank != rank {
		t.Fatal("inactive after training", id, rank)
	}
	a := s.stances[0]
	stat, _, _ := s.attributes()
	spell := stat.castDefinition(skillDefinition{MagicKind: "1", Attack: &attackSkill{cost: 100, reuse: 10001, initial: 7}}).Attack
	cost := int32(36)
	switch id {
	case 222:
		cost = 8
		if a.spec.period != 1332*time.Millisecond || stat.pSpeed <= orig.pSpeed {
			t.Fatal("fist fury")
		}
	case 288:
		cost = 10
		if math.Abs(stat.defence-orig.defence-161.1) > 1e-7 {
			t.Fatal("guard stance")
		}
	case 422:
		cost = 11
		if stat.accuracy != orig.accuracy {
			t.Fatal("accuracy without pole")
		}
		v := template{mods: &statMods{}, pole: true, stances: s.stances}
		v.calculate(0, 0)
		if v.accuracy != 3 {
			t.Fatal("polearm accuracy", v.accuracy)
		}
	case 424:
		cost = 13
		view := template{traits: stat.traits}
		for _, trait := range []string{"SHOCK", "SLEEP"} {
			if view.professionResistance(trait) != 2-float64(float32(1.20)) {
				t.Fatal(trait)
			}
		}
	case 1283:
		cost = 8
		if math.Abs(stat.defence-orig.defence-293.3) > 1e-7 {
			t.Fatal("soul guard")
		}
	case 312:
		cost = 9
		if stat.critAdd-orig.critAdd != 196 {
			t.Fatal("critical add", stat.critAdd)
		}
	case 335:
		cost = 35
		for _, trait := range []string{"SHOCK", "PARALYZE"} {
			if stat.professionResistance(trait) != 2-float64(float32(1.3)) {
				t.Fatal(trait)
			}
		}
		if stat.professionResistance("SLEEP") != orig.professionResistance("SLEEP") || !a.next.IsZero() {
			t.Fatal("fortitude scope")
		}
	case 336:
		if orig.pass.magicCost != .95 || spell.cost != 66 || stat.mSpeed >= orig.mSpeed {
			t.Fatal("wisdom")
		}
	case 337:
		if spell.cost != 110 || stat.magic <= orig.magic {
			t.Fatal("power")
		}
	case 338:
		if spell.cost != 110 || spell.reuse != 9000 || stat.mSpeed <= orig.mSpeed {
			t.Fatal("agility")
		}
	case 339:
		if stat.pDef <= orig.pDef || stat.mDef <= orig.mDef || stat.pSpeed >= orig.pSpeed || stat.accuracy != orig.accuracy-4 || stat.run >= orig.run || s.speed() != int(math.Round(float64(stat.run)*stat.mods.dexAt(stat.dex))) {
			t.Fatal("parry")
		}
	}
	if s.mp != mp-cost || spell.initial != 7 {
		t.Fatal("activation", id, mp, s.mp)
	}
	toggle()
	if len(s.stances) != 0 || s.mp != mp-cost {
		t.Fatal("disable", id)
	}
}

func TestArcaneUpkeep(t *testing.T) {
	now := time.Unix(100, 0)
	period := 3330 * time.Millisecond
	v := &stanceSpec{health: true, period: period, drain: 50}
	charge := 50 * float64(float32(3.33))
	for _, delta := range []float64{-1, 0, 1} {
		var s play
		s.health = charge + 1 + delta
		s.mp = 12
		s.stances = []activeStance{{spec: v, next: now, id: 337}, {id: 335, spec: &stanceSpec{}}}
		before := s.health
		s.tickStances(now.Add(-time.Nanosecond), 78)
		if s.health != before {
			t.Fatal("early tick")
		}
		mp, hp := s.tickStances(now, 78)
		if mp != 0 || s.mp != 12 {
			t.Fatal("MP changed")
		}
		if delta <= 0 {
			if hp != 1 || s.health != before || len(s.stances) != 1 || s.stances[0].id != 335 {
				t.Fatal("HP boundary", delta)
			}
		} else if hp != 0 || s.health != 2 || !s.stances[0].next.Equal(now.Add(period)) {
			t.Fatal("paid tick")
		}
	}
}

func TestSoulGuardDrain(t *testing.T) {
	period := 3330 * time.Millisecond
	for _, level := range []int32{44, 78} {
		var s play
		s.mp = 20
		now := time.Unix(100, 0)
		s.stances = []activeStance{{id: 1283, spec: &stanceSpec{period: period, drain: 5}, next: now}}
		mp, hp := s.tickStances(now.Add(period), level)
		if hp != 0 || mp != 1 || len(s.stances) != 0 || math.Abs(float64(s.mp)+s.mpPart-(20-5*float64(float32(3.33)))) > 1e-8 {
			t.Fatal(level, s.mp, s.mpPart)
		}
	}
}

func TestWarFrenzyTraits(t *testing.T) {
	v := template{mods: &statMods{}, traits: professionTraits{wisdom: float64(float32(1.2))}, stances: []activeStance{
		{spec: &stanceSpec{shock: 1.3, paralysis: 1.3}},
		{spec: &stanceSpec{shock: 1.3, sleep: 1.3}},
	}}
	v.calculate(0, 0)
	view := template{traits: v.traits}
	for trait, want := range map[string]float64{"SHOCK": .31, "SLEEP": .44, "PARALYZE": .7, "HOLD": .8, "BLEED": 1} {
		if math.Abs(view.professionResistance(trait)-want) > 1e-6 {
			t.Fatal(trait, view.traits)
		}
	}
}
